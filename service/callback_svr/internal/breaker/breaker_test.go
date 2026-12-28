// Package breaker 并发与状态机单测（go test -race 验证共享变量安全）
package breaker

import (
	"sync"
	"testing"
	"time"
)

func testCfg(base, max time.Duration) Config {
	return Config{FailThreshold: 3, BasePause: base, MaxPause: max}
}

// 连续失败达阈值跳闸；冷却到期放行（半开）；Success 闭合
func TestBreakerTripsRecoversCloses(t *testing.T) {
	b := newBreaker("t1", testCfg(1*time.Second, 2*time.Second))

	b.Failure()
	b.Failure()
	if !b.Allow() {
		t.Fatal("未达阈值不应跳闸")
	}
	b.Failure() // 第 3 次 → 跳闸
	if b.Allow() {
		t.Fatal("达阈值应跳闸")
	}
	if b.OpenUntil().IsZero() {
		t.Fatal("跳闸后应有 openUntil")
	}

	time.Sleep(1100 * time.Millisecond) // 冷却到期 ≈ 半开
	if !b.Allow() {
		t.Fatal("冷却到期应放行")
	}
	b.Success()
	if !b.OpenUntil().IsZero() {
		t.Fatal("Success 应闭合")
	}
	if b.fails.Load() != 0 || b.pause.Load() != 0 {
		t.Fatalf("Success 应清零计数与冷却: fails=%d pause=%d", b.fails.Load(), b.pause.Load())
	}
}

// 恢复期（半开）一次失败立即再跳：fails 不清零 + 冷却翻倍
func TestBreakerHalfOpenOneFailRetrips(t *testing.T) {
	b := newBreaker("t2", testCfg(1*time.Second, 2*time.Second))
	b.Failure()
	b.Failure()
	b.Failure() // 跳闸，pause=1
	if got := b.pause.Load(); got != 1 {
		t.Fatalf("首次跳闸冷却应为 1s, got %d", got)
	}

	time.Sleep(1100 * time.Millisecond)
	b.Failure() // 半开一次失败 → 立即再跳，pause 翻倍
	if b.Allow() {
		t.Fatal("半开一次失败应立即再跳闸")
	}
	if got := b.pause.Load(); got != 2 {
		t.Fatalf("冷却应翻倍到 2s, got %d", got)
	}
}

// 冷却封顶：翻倍链到达 MaxPause 后不再增长（1→2→4→封顶 4）
func TestBreakerPauseCap(t *testing.T) {
	b := newBreaker("t3", Config{FailThreshold: 3, BasePause: time.Second, MaxPause: 4 * time.Second})
	for i := 0; i < 5; i++ { // 5 次失败 = 3 次跳闸链：1→2→4，第 4 次跳闸欲 8 被封顶
		b.Failure()
	}
	if got := b.pause.Load(); got != 4 {
		t.Fatalf("冷却应封顶在 MaxPause=4s, got %d", got)
	}
}

// 同一商家并发 Get 必须返回同一实例（LoadOrStore 语义）
func TestRegistryConcurrentGetSameInstance(t *testing.T) {
	r := NewRegistry(testCfg(time.Second, 2*time.Second))
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, b := r.Get(42), r.Get(42)
			if a != b {
				t.Error("同一商家应返回同一 *Breaker")
			}
		}()
	}
	wg.Wait()
}

// 8 goroutine 混合锤：Success/Failure/Allow/OpenUntil 并发，-race 下无数据竞争，
// 结束后状态值域合法
func TestBreakerConcurrentHammer(t *testing.T) {
	b := newBreaker("t4", testCfg(1*time.Second, 2*time.Second))
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			for j := 0; j < 300; j++ {
				switch (seed + j) % 4 {
				case 0:
					b.Success()
				case 1:
					b.Failure()
				case 2:
					_ = b.Allow()
					_ = b.OpenUntil()
				default:
					b.Failure()
				}
			}
		}(g)
	}
	wg.Wait()

	if f := b.fails.Load(); f < 0 {
		t.Fatalf("fails 不得为负: %d", f)
	}
	if p := b.pause.Load(); p < 0 || p > 2 {
		t.Fatalf("pause 越界 [0,2]: %d", p)
	}
	if u := b.openUntil.Load(); u < 0 {
		t.Fatalf("openUntil 不得为负: %d", u)
	}
}

// Configure 热更新参数：状态保留（已累计的 fails 不清零）、新阈值立即生效
func TestRegistryConfigureKeepsStateAppliesNewCfg(t *testing.T) {
	r := NewRegistry(Config{FailThreshold: 5, BasePause: time.Second, MaxPause: 2 * time.Second})
	b := r.Get(7)
	b.Failure()
	b.Failure() // 默认阈值 5 未跳闸

	// DB 下发阈值 2：换参不换实例，已累计的 2 次失败立即达新阈值
	r.Configure(7, Config{FailThreshold: 2, BasePause: time.Second, MaxPause: 2 * time.Second})
	b2 := r.Get(7)
	if b2 != b {
		t.Fatal("Configure 后应仍是同一实例（状态保留）")
	}
	b2.Failure()
	if b2.Allow() {
		t.Fatal("新阈值 2 应立即生效并跳闸")
	}

	// 换参不重置 openUntil：跳闸中的商家不因调参被意外放行
	if b2.OpenUntil().IsZero() {
		t.Fatal("换参不应清除跳闸状态")
	}
}
