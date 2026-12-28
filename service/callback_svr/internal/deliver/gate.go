// Gate 投递准入闸（hook.md 方案：限流 → 商家信号量 → 全局池 → 受控溢出）。
//
// 三层准入，全部非阻塞 Try：
//  1. 令牌桶限流（AllowRate）：商家 req/s + burst，超速直接拒绝（调度退避，不计 attempt）
//  2. 常规通路（TryNormal）：商家并发信号量 + 全局票。信号量是商家并发硬上限
//     （区别于旧票模型的"保底票只定公平性"）；
//  3. 溢出通路（TryOverflow）：商家信号量满时的受控借用，依次检查
//     溢出开关 → 全局水位（inUse/total ≤ HighWater）→ 溢出商家数上限 →
//     单商家溢出上限，全过才占全局票。关闭开关即回到纯隔离模式（商家满直接拒绝）。
//
// 不变式：每张在飞请求恰好持一张全局票（Σ在飞 ≤ DeliverConcurrency）；
// 常规通路不受水位约束（保底额度），只有溢出受水位收紧。
//
// 热更新：配置变更（DB 刷新后 limitsFor 传入新值）重建限流器与信号量；
// 旧信号量的在飞归还走获取时捕获的旧 chan，容量自然排空，不丢票不双计
// （短暂允许"旧上限在飞 + 新上限新建"，与配置下发固有的过渡态一致）。
//
// 全部非阻塞 Try 语义：拿不到立即返回，行留在 DB（PENDING）走调度退避——
// 队列语义只在 DB，内存不存任何"待办"。
package deliver

import (
	"sync"
	"sync/atomic"

	"golang.org/x/time/rate"
)

// MerchantLimits 单商家投递限额（DB cb_* 列覆盖 yaml 默认后的解析结果，可比较可整体替换）
type MerchantLimits struct {
	RateLimit       float64 // 令牌桶速率 req/s；<=0 不限流
	RateBurst       int     // 令牌桶容量
	MaxConc         int     // 商家并发信号量上限
	MaxOverflow     int64   // 商家溢出并发上限（<=0 用全局默认）
	BrkThreshold    int     // 熔断连续失败阈值（0=永不跳闸）
	BrkBasePauseSec int64   // 熔断首次冷却秒
	BrkMaxPauseSec  int64   // 熔断冷却封顶秒
}

// OverflowPolicy 溢出策略（全局，yaml 配置）
type OverflowPolicy struct {
	Enable         bool    // false = 商家满直接拒绝（纯隔离模式）
	HighWater      float64 // 全局占用比例阈值（0~1），超过禁止新溢出
	MaxMerchants   int64   // 同时溢出的商家数上限（资源分给多家）
	DefPerMerchant int64   // 商家未配置溢出上限时的默认额度
}

// merchantSlot 单商家准入状态
type merchantSlot struct {
	lim   atomic.Pointer[rate.Limiter]   // 令牌桶（RateLimit<=0 时为 rate.Inf 不限流）
	sem   atomic.Pointer[chan struct{}]  // 并发信号量（cap = MaxConc）
	lims  atomic.Pointer[MerchantLimits] // 当前生效配置（变更检测）
	ovCur atomic.Int64                   // 当前溢出并发
}

// Gate 全局池 + 按商家槽位（懒创建；商家量级有限，不清理）
type Gate struct {
	global chan struct{} // 全局共享池，cap = DeliverConcurrency
	total  int64         // 池容量（水位分母）
	inUse  atomic.Int64  // 当前全局占用（水位分子 + 监控指标）

	ov OverflowPolicy

	slots      sync.Map     // merchantID → *merchantSlot
	ovMerchants atomic.Int64 // 正在溢出的商家数（0→1 增、归 0 减）
}

func NewGate(global int, ov OverflowPolicy) *Gate {
	if global <= 0 {
		global = 32
	}
	return &Gate{
		global: make(chan struct{}, global),
		total:  int64(global),
		ov:     ov,
	}
}

// AllowRate 令牌桶放行检查（未调用 Try* 也会消费令牌，与 hook.md 一致：限流优先于并发闸）
func (g *Gate) AllowRate(mid int64, lim MerchantLimits) bool {
	s := g.slotFor(mid, lim)
	return s.lim.Load().Allow()
}

// TryNormal 常规通路：商家信号量 + 全局票；成功返回归还函数
func (g *Gate) TryNormal(mid int64, lim MerchantLimits) (func(), bool) {
	s := g.slotFor(mid, lim)
	sem := *s.sem.Load()
	select {
	case sem <- struct{}{}:
	default:
		return nil, false // 商家并发满 → 上层转溢出通路
	}
	select {
	case g.global <- struct{}{}:
	default:
		<-sem
		return nil, false
	}
	g.inUse.Add(1)
	return func() {
		<-sem
		<-g.global
		g.inUse.Add(-1)
	}, true
}

// TryOverflow 溢出通路：商家信号量满时的受控借用（水位/额度/商家数三重上限）
func (g *Gate) TryOverflow(mid int64, lim MerchantLimits) (func(), bool) {
	if !g.ov.Enable {
		return nil, false
	}
	// 全局水位：常规通路不受限，溢出在池子吃紧时最先收紧
	if g.total > 0 && float64(g.inUse.Load())/float64(g.total) > g.ov.HighWater {
		return nil, false
	}
	s := g.slotFor(mid, lim)
	cap := lim.MaxOverflow
	if cap <= 0 {
		cap = g.ov.DefPerMerchant
	}
	// CAS 预占溢出额度（并发下不超单商家上限）；0→1 转换即成为"溢出商家"，
	// 计入 ovMerchants 受总数上限约束（已在溢出的商家续借不受影响；
	// 并发竞态下计数可能瞬间略超上限，属软约束——只影响公平性，不破坏单商家上限的硬约束）
	for {
		cur := s.ovCur.Load()
		if cur >= cap {
			return nil, false
		}
		if cur == 0 && g.ovMerchants.Load() >= g.ov.MaxMerchants {
			return nil, false
		}
		if s.ovCur.CompareAndSwap(cur, cur+1) {
			if cur == 0 {
				g.ovMerchants.Add(1)
			}
			break
		}
	}
	select {
	case g.global <- struct{}{}:
	default:
		if s.ovCur.Add(-1) == 0 {
			g.ovMerchants.Add(-1)
		}
		return nil, false
	}
	g.inUse.Add(1)
	return func() {
		<-g.global
		g.inUse.Add(-1)
		if s.ovCur.Add(-1) == 0 {
			g.ovMerchants.Add(-1)
		}
	}, true
}

// GlobalInUse 当前全局在飞占用（监控指标：水位 = GlobalInUse/total）
func (g *Gate) GlobalInUse() int64 { return g.inUse.Load() }

// OverflowMerchants 正在溢出的商家数（监控指标）
func (g *Gate) OverflowMerchants() int64 { return g.ovMerchants.Load() }

// slotFor 取商家槽位（懒创建 + 配置变更检测热更新）
func (g *Gate) slotFor(mid int64, lim MerchantLimits) *merchantSlot {
	if v, ok := g.slots.Load(mid); ok {
		s := v.(*merchantSlot)
		g.applyLimits(s, lim)
		return s
	}
	s := &merchantSlot{}
	s.storeLimits(lim)
	actual, loaded := g.slots.LoadOrStore(mid, s)
	if loaded {
		s = actual.(*merchantSlot)
		g.applyLimits(s, lim)
		return s
	}
	return s
}

// applyLimits 配置变更时重建限流器与信号量（见包注释"热更新"；未变则零开销）
func (g *Gate) applyLimits(s *merchantSlot, lim MerchantLimits) {
	if old := s.lims.Load(); old != nil && *old == lim {
		return
	}
	s.storeLimits(lim)
}

func (s *merchantSlot) storeLimits(lim MerchantLimits) {
	conc := lim.MaxConc
	if conc <= 0 {
		conc = 1
	}
	s.lim.Store(rate.NewLimiter(newRate(lim.RateLimit), lim.RateBurst))
	sem := make(chan struct{}, conc)
	s.sem.Store(&sem)
	s.lims.Store(&lim)
}

// newRate RateLimit<=0 映射为 rate.Inf（不限流，Allow 恒真）
func newRate(r float64) rate.Limit {
	if r <= 0 {
		return rate.Inf
	}
	return rate.Limit(r)
}
