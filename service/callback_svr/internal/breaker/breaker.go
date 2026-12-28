// Package breaker 商家级内存熔断器（连续失败计数 + 指数冷却）。
// 刻意自研而不引 gobreaker / go-zero core/breaker：
//   - 需要 OpenUntil 外露给批量推时间（行睡到 openUntil，离开扫描窗口），现成库不暴露内部状态
//   - 恢复期"一次失败即再跳闸"靠跳闸不清零连续计数实现，与库的 half-open 语义不同
//   - go-zero breaker 是 SRE 自适应限流（概率放行、永不全开），目标是下游过载，不是端点死亡
//   - 恢复期并发探测安全由投递侧 CAS 认领兜底（同一行只有一个 goroutine 在投）
//
// 状态纯内存：merchant_tab 热路径零写入（无行锁争抢/死元组压力）。
// 多实例各自独立跳闸，集群探测上限 = 阈值 × 实例数；重启状态清零，自愈成本 ≤ 阈值次探测。
package breaker

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

// Config 熔断参数（yaml 默认 + DB cb_breaker_* 按商家覆盖；可比较）
type Config struct {
	FailThreshold int // 连续失败次数（超时/5xx/429）→ 跳闸；<=0 = 永不跳闸
	BasePause     time.Duration
	MaxPause      time.Duration
}

// Breaker 单商家熔断状态。参数走 atomic.Pointer 支持运行时热更新
//（DB 刷新 → Registry.Configure 换参数，计数/冷却状态原样保留）
type Breaker struct {
	name      string // merchant_id，仅日志用
	fails     atomic.Int64
	openUntil atomic.Int64 // 跳闸截止 unix 秒；<=0 = 闭合
	pause     atomic.Int64 // 下一次跳闸的冷却秒数（逐次翻倍，封顶）
	cfg       atomic.Pointer[Config]
}

func newBreaker(name string, cfg Config) *Breaker {
	b := &Breaker{name: name}
	b.cfg.Store(&cfg)
	return b
}

// setCfg 参数热更新（未变零开销；不变更 fails/openUntil/pause 状态）
func (b *Breaker) setCfg(cfg Config) {
	if old := b.cfg.Load(); old != nil && *old == cfg {
		return
	}
	b.cfg.Store(&cfg)
}

func (b *Breaker) conf() Config { return *b.cfg.Load() }

// Registry 按商家懒创建（sync.Map；商家量级有限，不清理）
type Registry struct {
	m   sync.Map // merchantID → *Breaker
	def Config   // 默认参数（yaml），DB 未覆盖的商家用
}

func NewRegistry(def Config) *Registry {
	return &Registry{def: def}
}

// Configure 商家熔断参数热更新（DB 配置刷新时调用）：
// 已有实例换参数保状态（跳闸中的商家不因调参被意外放行），新实例直接按新参建。
func (r *Registry) Configure(merchantID int64, cfg Config) {
	v, loaded := r.m.LoadOrStore(merchantID, newBreaker(strconv.FormatInt(merchantID, 10), cfg))
	if loaded {
		v.(*Breaker).setCfg(cfg)
	}
}

func (r *Registry) Get(merchantID int64) *Breaker {
	if v, ok := r.m.Load(merchantID); ok {
		return v.(*Breaker)
	}
	v, _ := r.m.LoadOrStore(merchantID, newBreaker(strconv.FormatInt(merchantID, 10), r.def))
	return v.(*Breaker)
}

// Allow 是否放行投递
func (r *Registry) Allow(merchantID int64) bool {
	return r.Get(merchantID).Allow()
}

// OpenUntil 跳闸截止时刻；闭合返回零值
func (r *Registry) OpenUntil(merchantID int64) time.Time {
	return r.Get(merchantID).OpenUntil()
}

// Success 投递成功：计数清零、冷却归位、闭合
func (r *Registry) Success(merchantID int64) {
	r.Get(merchantID).Success()
}

// Failure 投递可重试失败（超时/5xx/429）计数；4xx(非429) 不应调用
func (r *Registry) Failure(merchantID int64) {
	r.Get(merchantID).Failure()
}

// Allow 闭合或冷却到期（等效半开）才放行
func (b *Breaker) Allow() bool {
	return time.Now().Unix() >= b.openUntil.Load()
}

// OpenUntil 跳闸截止时刻；闭合返回零值
func (b *Breaker) OpenUntil() time.Time {
	u := b.openUntil.Load()
	if u <= 0 {
		return time.Time{}
	}
	return time.Unix(u, 0)
}

// Success 2xx 出口：任何状态一键闭合（并发双写原子且幂等）
func (b *Breaker) Success() {
	if wasOpen := b.openUntil.Swap(0); wasOpen > 0 {
		logx.Infof("breaker CLOSED merchant=%s（投递成功，恢复补投）", b.name)
	}
	b.fails.Store(0)
	b.pause.Store(0)
}

// Failure 可重试失败：计数 +1；连续达阈值跳闸，冷却翻倍封顶。
// 跳闸不清零 fails：恢复期第一次失败即再次跳闸（半开探针语义，无需显式状态）。
func (b *Breaker) Failure() {
	c := b.conf()
	f := b.fails.Add(1)
	if c.FailThreshold <= 0 || f < int64(c.FailThreshold) {
		return
	}
	next := b.pause.Load() * 2
	if next <= 0 {
		next = b.basePauseSec()
	}
	if max := b.maxPauseSec(); max > 0 && next > max {
		next = max
	}
	wasOpen := b.openUntil.Swap(time.Now().Unix() + next)
	b.pause.Store(next)
	if wasOpen <= 0 {
		// 闭合→跳闸只有一条日志；恢复期再跳时 wasOpen>0（冷却中的行不投递，不会刷屏）
		logx.Errorf("breaker OPEN merchant=%s: 连续失败 %d 次，冷却 %ds", b.name, f, next)
	}
}

func (b *Breaker) basePauseSec() int64 {
	if c := b.conf(); c.BasePause > 0 {
		return int64(c.BasePause / time.Second)
	}
	return 60
}

func (b *Breaker) maxPauseSec() int64 {
	if c := b.conf(); c.MaxPause > 0 {
		return int64(c.MaxPause / time.Second)
	}
	return 1800
}
