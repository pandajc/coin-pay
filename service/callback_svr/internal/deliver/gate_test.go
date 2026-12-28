// Package deliver 准入闸并发单测（go test -race 验证共享变量安全）
package deliver

import (
	"sync"
	"sync/atomic"
	"testing"
)

func lim(rate float64, burst, conc int, overflow int64) MerchantLimits {
	return MerchantLimits{RateLimit: rate, RateBurst: burst, MaxConc: conc, MaxOverflow: overflow}
}

func ovPolicy(enable bool, highWater float64, maxMerchants, defPer int64) OverflowPolicy {
	return OverflowPolicy{Enable: enable, HighWater: highWater, MaxMerchants: maxMerchants, DefPerMerchant: defPer}
}

// maxActive 追踪并发在飞峰值（CAS 循环更新，无锁）
func trackMax(active, maxActive *int64) {
	for {
		old := atomic.LoadInt64(maxActive)
		cur := atomic.LoadInt64(active)
		if cur <= old || atomic.CompareAndSwapInt64(maxActive, old, cur) {
			return
		}
	}
}

// 全局池：并发抢还下在飞峰值不得超 cap（商家信号量放大到不构成约束）
func TestGateGlobalCapUnderConcurrency(t *testing.T) {
	const capN = 4
	g := NewGate(capN, ovPolicy(true, 1.0, 100, 0))
	var active, maxActive int64
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				rel, ok := g.TryNormal(int64(seed%5), lim(0, 0, 100, 0)) // 5 商家各 100 并发额度
				if !ok {
					continue
				}
				atomic.AddInt64(&active, 1)
				trackMax(&active, &maxActive)
				atomic.AddInt64(&active, -1)
				rel()
			}
		}(i)
	}
	wg.Wait()
	if maxActive > capN {
		t.Fatalf("全局并发超上限: max=%d cap=%d", maxActive, capN)
	}
	if got := g.GlobalInUse(); got != 0 {
		t.Fatalf("全部归还后 inUse 应为 0, got %d", got)
	}
}

// 商家信号量：同一商家并发抢还下在飞峰值不得超 MaxConc
func TestGateMerchantSemCap(t *testing.T) {
	const concN = 2
	g := NewGate(64, ovPolicy(false, 0, 0, 0))
	var active, maxActive int64
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				rel, ok := g.TryNormal(7, lim(0, 0, concN, 0)) // 全部打同一商家
				if !ok {
					continue
				}
				atomic.AddInt64(&active, 1)
				trackMax(&active, &maxActive)
				atomic.AddInt64(&active, -1)
				rel()
			}
		}()
	}
	wg.Wait()
	if maxActive > concN {
		t.Fatalf("商家并发超信号量上限: max=%d conc=%d", maxActive, concN)
	}
}

// 常规通路占满→拒绝→释放→恢复：票不泄漏不双发
func TestGateTryNormalReleaseRestores(t *testing.T) {
	g := NewGate(1, ovPolicy(false, 0, 0, 0))
	rel, ok := g.TryNormal(1, lim(0, 0, 1, 0))
	if !ok {
		t.Fatal("首次应拿到")
	}
	if _, ok := g.TryNormal(1, lim(0, 0, 1, 0)); ok {
		t.Fatal("商家信号量满后应拿不到")
	}
	if _, ok := g.TryNormal(2, lim(0, 0, 10, 0)); ok {
		t.Fatal("全局池满（被商家 1 占用）其他商家也应拿不到")
	}
	rel()
	if _, ok := g.TryNormal(2, lim(0, 0, 10, 0)); !ok {
		t.Fatal("释放后应能重新拿到")
	}
}

// 溢出：信号量满可受控借用，单商家溢出上限严格（CAS 硬约束）
func TestGateOverflowPerMerchantCap(t *testing.T) {
	g := NewGate(8, ovPolicy(true, 1.0, 100, 0))
	if _, ok := g.TryNormal(1, lim(0, 0, 1, 0)); !ok {
		t.Fatal("常规通路应拿到（占满信号量）")
	}
	r1, ok := g.TryOverflow(1, lim(0, 0, 1, 2))
	if !ok {
		t.Fatal("信号量满应可溢出")
	}
	r2, ok := g.TryOverflow(1, lim(0, 0, 1, 2))
	if !ok {
		t.Fatal("第 2 笔溢出应可")
	}
	if _, ok := g.TryOverflow(1, lim(0, 0, 1, 2)); ok {
		t.Fatal("超过单商家溢出上限 2 应拒绝")
	}
	if got := g.OverflowMerchants(); got != 1 {
		t.Fatalf("溢出商家数应为 1, got %d", got)
	}
	r1()
	if _, ok := g.TryOverflow(1, lim(0, 0, 1, 2)); !ok {
		t.Fatal("释放一笔后应可续借")
	}
	r2()
}

// 溢出水位：全局占用超阈值禁止新溢出（常规通路不受限）
func TestGateOverflowWatermark(t *testing.T) {
	g := NewGate(2, ovPolicy(true, 0.4, 100, 3))
	rel, ok := g.TryNormal(1, lim(0, 0, 10, 0))
	if !ok {
		t.Fatal("常规应拿到")
	}
	if _, ok := g.TryOverflow(1, lim(0, 0, 10, 0)); ok {
		t.Fatal("水位 1/2=0.5 > 0.4 应拒绝溢出")
	}
	// 常规通路不受水位约束
	rel2, ok := g.TryNormal(2, lim(0, 0, 10, 0))
	if !ok {
		t.Fatal("常规通路不受水位约束，应拿到")
	}
	rel2()
	rel()
	if _, ok := g.TryOverflow(1, lim(0, 0, 10, 0)); !ok {
		t.Fatal("水位回落后应可溢出")
	}
}

// 溢出商家数上限：新溢出商家受限，已在溢出的商家续借不受影响；归零自动出表
func TestGateOverflowMaxMerchants(t *testing.T) {
	g := NewGate(8, ovPolicy(true, 1.0, 1, 3))
	if _, ok := g.TryNormal(1, lim(0, 0, 1, 0)); !ok {
		t.Fatal("常规应拿到（占满信号量）")
	}
	r1, ok := g.TryOverflow(1, lim(0, 0, 1, 0))
	if !ok {
		t.Fatal("商家 1 应可溢出")
	}
	// 商家 1 续借不受 MaxMerchants 影响
	r2, ok := g.TryOverflow(1, lim(0, 0, 1, 0))
	if !ok {
		t.Fatal("已在溢出的商家续借不应受商家数上限影响")
	}
	if _, ok := g.TryOverflow(2, lim(0, 0, 1, 0)); ok {
		t.Fatal("新溢出商家应被商家数上限拦截")
	}
	r1()
	if got := g.OverflowMerchants(); got != 1 {
		t.Fatalf("商家 1 仍有 1 笔溢出，溢出商家数应为 1, got %d", got)
	}
	r2()
	if got := g.OverflowMerchants(); got != 0 {
		t.Fatalf("商家 1 归零应出溢出表, got %d", got)
	}
	if _, ok := g.TryOverflow(2, lim(0, 0, 1, 0)); !ok {
		t.Fatal("名额释放后商家 2 应可溢出")
	}
}

// 关闭溢出开关：商家满直接拒绝（纯隔离模式）
func TestGateOverflowDisabled(t *testing.T) {
	g := NewGate(8, ovPolicy(false, 0.7, 10, 3))
	if _, ok := g.TryNormal(1, lim(0, 0, 1, 0)); !ok {
		t.Fatal("常规应拿到")
	}
	if _, ok := g.TryOverflow(1, lim(0, 0, 1, 0)); ok {
		t.Fatal("溢出关闭应拒绝")
	}
}

// 令牌桶限流：burst 内放行，超速拒绝；商家桶相互独立；不限流（RateLimit<=0）恒放行
func TestGateRateLimit(t *testing.T) {
	g := NewGate(8, ovPolicy(false, 0, 0, 0))
	limited := lim(1e-9, 3, 100, 0) // 速率≈0：测试窗口内不回填，纯 burst
	for i := 0; i < 3; i++ {
		if !g.AllowRate(1, limited) {
			t.Fatalf("burst 内第 %d 笔应放行", i)
		}
	}
	if g.AllowRate(1, limited) {
		t.Fatal("burst 耗尽应拒绝")
	}
	if !g.AllowRate(2, limited) {
		t.Fatal("其他商家不应被连坐")
	}
	if !g.AllowRate(3, lim(0, 0, 1, 0)) {
		t.Fatal("RateLimit<=0 应不限流")
	}
}

// 热更新：配置变更重建信号量，新上限立即生效；旧票归还走旧 chan 不丢不双计
func TestGateHotUpdate(t *testing.T) {
	g := NewGate(8, ovPolicy(false, 0, 0, 0))
	rel, ok := g.TryNormal(1, lim(0, 0, 1, 0)) // 创建槽位 cap=1 并占满
	if !ok {
		t.Fatal("首次应拿到")
	}
	if _, ok := g.TryNormal(1, lim(0, 0, 1, 0)); ok {
		t.Fatal("旧上限下应拿不到")
	}
	// DB 下发新上限 3：TryNormal 携带新配置触发热更（换新信号量，即时生效）
	rel2, ok := g.TryNormal(1, lim(0, 0, 3, 0))
	if !ok {
		t.Fatal("热更新后新上限应生效")
	}
	rel3, ok := g.TryNormal(1, lim(0, 0, 3, 0))
	if !ok {
		t.Fatal("新上限 3 下应可再拿")
	}
	rel3()
	rel2()
	rel() // 旧票归还旧 chan（容量自然排空），不得影响新 chan 计数
	if got := g.GlobalInUse(); got != 0 {
		t.Fatalf("全部归还后 inUse 应为 0, got %d", got)
	}
}

// 限流配置热更新：新令牌桶立即生效
func TestGateRateHotUpdate(t *testing.T) {
	g := NewGate(8, ovPolicy(false, 0, 0, 0))
	limited := lim(1e-9, 1, 10, 0)
	if !g.AllowRate(5, limited) {
		t.Fatal("首次应放行")
	}
	if g.AllowRate(5, limited) {
		t.Fatal("burst=1 应拒绝")
	}
	if !g.AllowRate(5, lim(1e-9, 10, 10, 0)) { // DB 下发放宽 burst
		t.Fatal("热更新放宽 burst 后应放行")
	}
}

// 多商家混合常规/溢出抢还竞态锤：-race 下无数据竞争、全局占用与溢出商家计数守恒归零
func TestGateOverflowHammer(t *testing.T) {
	g := NewGate(6, ovPolicy(true, 0.75, 2, 2))
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			mid := int64(seed % 3)
			for j := 0; j < 200; j++ {
				limCfg := lim(0, 0, 1+seed%2, 2)
				var rel func()
				var ok bool
				if j%2 == 0 {
					rel, ok = g.TryNormal(mid, limCfg)
				} else {
					rel, ok = g.TryOverflow(mid, limCfg)
				}
				if ok {
					rel()
				}
				_ = g.AllowRate(mid, limCfg)
			}
		}(i)
	}
	wg.Wait()
	if got := g.GlobalInUse(); got != 0 {
		t.Fatalf("锤后 inUse 应为 0, got %d", got)
	}
	if got := g.OverflowMerchants(); got != 0 {
		t.Fatalf("锤后溢出商家数应为 0, got %d", got)
	}
}
