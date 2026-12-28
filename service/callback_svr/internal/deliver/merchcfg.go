// Package deliver 商家投递配置缓存：merchant_tab cb_* 列（限流/信号量/溢出/熔断参数）
// → 内存 map，节流异步刷新（hot reload）。
//
// 运营在 DB 改商家参数后 ≤ 刷新周期生效，无需重启；读取热路径零 DB 开销
// （atomic.Pointer 整表换入，行内不排队）。刷新失败保留旧配置继续服务。
package deliver

import (
	"context"
	"sync/atomic"
	"time"

	"coin-pay/common/dao/query"

	"github.com/zeromicro/go-zero/core/logx"
)

// merchRaw merchant_tab cb_* 原始覆盖值（0 = 用 yaml 默认；负数阈值 = 禁用熔断）
type merchRaw struct {
	RateLimit       float64
	RateBurst       int32
	MaxConc         int32
	MaxOverflow     int32
	BrkThreshold    int32
	BrkBasePauseSec int32
	BrkMaxPauseSec  int32
}

// cfgCache 商家配置表缓存（整表换入）
type cfgCache struct {
	load func(ctx context.Context) (map[int64]merchRaw, error)
	ttl  time.Duration
	data atomic.Pointer[map[int64]merchRaw] // 当前生效配置
	last atomic.Int64                       // unix nano，上次成功刷新
	busy atomic.Bool                        // 刷新进行中去重（单飞）
}

func newCfgCache(load func(ctx context.Context) (map[int64]merchRaw, error), ttl time.Duration) *cfgCache {
	return &cfgCache{load: load, ttl: ttl}
}

// Get 商家覆盖值（未配置返回零值 = 全默认）；顺带节流触发异步刷新
func (c *cfgCache) Get(mid int64) merchRaw {
	c.maybeRefresh()
	if m := c.data.Load(); m != nil {
		return (*m)[mid]
	}
	return merchRaw{}
}

// snapshotSize 当前配置的商家数（启动日志用）
func (c *cfgCache) snapshotSize() int {
	if m := c.data.Load(); m != nil {
		return len(*m)
	}
	return 0
}

// maybeRefresh 距上次成功刷新超过 TTL 且无并发刷新时，后台拉整表
func (c *cfgCache) maybeRefresh() {
	if time.Since(time.Unix(0, c.last.Load())) < c.ttl {
		return
	}
	if !c.busy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.refreshNow(ctx); err != nil {
			logx.Errorf("merchant cfg refresh: %v（保留旧配置继续服务）", err)
		}
		c.busy.Store(false)
	}()
}

// refreshNow 同步刷新（启动首载 + 后台刷新共用）
func (c *cfgCache) refreshNow(ctx context.Context) error {
	m, err := c.load(ctx)
	if err != nil {
		return err
	}
	c.data.Store(&m)
	c.last.Store(time.Now().UnixNano())
	return nil
}

// loadMerchantCfgLoader 从 merchant_tab 读回调投递配置（整表；商家量级有限）
func loadMerchantCfgLoader(q *query.Query) func(ctx context.Context) (map[int64]merchRaw, error) {
	return func(ctx context.Context) (map[int64]merchRaw, error) {
		f := q.MerchantTab
		rows, err := f.WithContext(ctx).
			Select(f.ID, f.CbRateLimit, f.CbRateBurst, f.CbMaxConcurrency, f.CbMaxOverflow,
				f.CbBreakerThreshold, f.CbBreakerBasePauseSec, f.CbBreakerMaxPauseSec).
			Find()
		if err != nil {
			return nil, err
		}
		m := make(map[int64]merchRaw, len(rows))
		for _, r := range rows {
			m[r.ID] = merchRaw{
				RateLimit:       r.CbRateLimit,
				RateBurst:       r.CbRateBurst,
				MaxConc:         r.CbMaxConcurrency,
				MaxOverflow:     r.CbMaxOverflow,
				BrkThreshold:    r.CbBreakerThreshold,
				BrkBasePauseSec: r.CbBreakerBasePauseSec,
				BrkMaxPauseSec:  r.CbBreakerMaxPauseSec,
			}
		}
		return m, nil
	}
}
