// Package deliver 商家配置解析单测（不依赖 DB：stub loader 注入）
package deliver

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// limitsFor 解析口径：DB cb_* 覆盖 yaml 默认；0 = 用默认；负数熔断阈值 = 禁用熔断
func TestLimitsForResolution(t *testing.T) {
	def := MerchantLimits{
		RateLimit: 20, RateBurst: 10, MaxConc: 10, MaxOverflow: 3,
		BrkThreshold: 5, BrkBasePauseSec: 60, BrkMaxPauseSec: 1800,
	}
	raw := map[int64]merchRaw{
		1: {RateLimit: 5, RateBurst: 2, MaxConc: 3, MaxOverflow: 1, BrkThreshold: 2, BrkBasePauseSec: 10, BrkMaxPauseSec: 100}, // 全覆盖
		2: {},                    // 无配置 → 全默认
		3: {BrkThreshold: -1},    // 负数阈值 → 禁用熔断（永不跳闸）
		4: {RateLimit: -5, MaxConc: 0}, // 非阈值负数 → 视为未配置（用默认）
	}
	c := newCfgCache(func(ctx context.Context) (map[int64]merchRaw, error) { return raw, nil }, time.Hour)
	if err := c.refreshNow(context.Background()); err != nil {
		t.Fatalf("refreshNow: %v", err)
	}
	d := &Deliverer{def: def, cfg: c}

	if got := d.limitsFor(1); got != (MerchantLimits{RateLimit: 5, RateBurst: 2, MaxConc: 3, MaxOverflow: 1, BrkThreshold: 2, BrkBasePauseSec: 10, BrkMaxPauseSec: 100}) {
		t.Fatalf("全覆盖商家解析错误: %+v", got)
	}
	if got := d.limitsFor(2); got != def {
		t.Fatalf("无配置商家应用全默认: %+v", got)
	}
	if got := d.limitsFor(3); got.BrkThreshold != 0 {
		t.Fatalf("负数阈值应禁用熔断（BrkThreshold=0）: %+v", got)
	} else if got != def {
		// 其余字段（含已被覆盖为 0 的阈值位）单独比对：除阈值外全部等于默认
		want := def
		want.BrkThreshold = 0
		if got != want {
			t.Fatalf("负数阈值商家其余参数应用默认: %+v", got)
		}
	}
	if got := d.limitsFor(4); got.RateLimit != def.RateLimit || got.MaxConc != def.MaxConc {
		t.Fatalf("非阈值负数/0 应视为未配置: %+v", got)
	}
}

// 刷新失败保留旧配置（确定性部分；后台节流刷新路径不做时序断言）
func TestCfgCacheRefreshKeepsOldOnError(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	loader := func(ctx context.Context) (map[int64]merchRaw, error) {
		if fail.Load() {
			return nil, context.DeadlineExceeded
		}
		return map[int64]merchRaw{9: {MaxConc: 7}}, nil
	}
	c := newCfgCache(loader, time.Hour)
	if err := c.refreshNow(context.Background()); err == nil {
		t.Fatal("首次应失败")
	}
	if got := c.Get(9); got.MaxConc != 0 {
		t.Fatalf("无旧配置且刷新失败应返回零值, got %+v", got)
	}

	// 先放一份旧配置，再同步刷新失败 → 数据保持旧值
	fail.Store(false)
	if err := c.refreshNow(context.Background()); err != nil {
		t.Fatalf("refreshNow: %v", err)
	}
	fail.Store(true)
	if err := c.refreshNow(context.Background()); err == nil {
		t.Fatal("应失败")
	}
	if got := c.Get(9); got.MaxConc != 7 {
		t.Fatalf("刷新失败应保留旧配置, got %+v", got)
	}
}
