// Package derive 地址池自动补给（方案 B：派生全部收归 sign_svr）
//
// wallet_svr 永不参与任何密钥运算：
//   1. sign_svr.GenerateParents —— 批量生成父地址（BIP44 m/44'/60'/0'/0/i，助记词在 sign_svr）
//   2. sign_svr.DeriveChildren —— 按父地址批量派生子地址（…/{i}/{k}，确定性，重试安全）
//   wallet 只落库父/子地址并建立映射（addr_parent_tab / address_pool_tab.parent_addr）。
//
// 触发：cron 定时检查 FREE 水位（CheckIntervalMs，本地 1 分钟）；
//       AcquireAddress 池耗尽时同步兜底触发一次。
package derive

import (
	"context"
	"fmt"
	"sync"
	"time"

	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/mq"
	"coin-pay/service/sign_svr/sign_client"
	"coin-pay/service/wallet_svr/internal/config"

	"github.com/zeromicro/go-zero/core/logx"
)

// AddressCreatedPayload wallet.address.created 事件负载（chain_svr 布隆增量消费，P2）
type AddressCreatedPayload struct {
	BatchNo  string                `json:"batch_no"`
	ChainID  int64                 `json:"chain_id"`
	Parents  []AddressCreatedParent `json:"parents"`
	Children []AddressCreatedChild  `json:"children"`
}

type AddressCreatedParent struct {
	Addr string `json:"addr"`
	Seq  int64  `json:"seq"`
}

type AddressCreatedChild struct {
	ParentAddr  string `json:"parent_addr"`
	DeriveIndex int64  `json:"derive_index"`
	Addr        string `json:"addr"`
}

// Deriver 补给引擎
type Deriver struct {
	cfg    config.Config
	q      *query.Query
	signer sign_client.Sign
	broker *mq.Broker

	mu sync.Mutex // 进程内单飞（多实例部署时升级为 cpay:lock:derive:{chain} Redis 锁）
}

func New(cfg config.Config, q *query.Query, s sign_client.Sign, b *mq.Broker) *Deriver {
	return &Deriver{cfg: cfg, q: q, signer: s, broker: b}
}

// Chains 参与补给的链列表（配置为空回落 ChainDev）
func (d *Deriver) Chains() []int64 {
	if len(d.cfg.Derive.Chains) > 0 {
		return d.cfg.Derive.Chains
	}
	return []int64{31337}
}

// EnsureAvailable 水位检查：FREE 数量 > MinAvailable 则跳过，否则生成一批
func (d *Deriver) EnsureAvailable(ctx context.Context, chainID int64) (added int, err error) {
	q := d.q
	free, err := q.AddressPoolTab.WithContext(ctx).
		Where(q.AddressPoolTab.ChainID.Eq(chainID), q.AddressPoolTab.Status.Eq(poolStatusFree)).
		Count()
	if err != nil {
		return 0, fmt.Errorf("count free addresses: %w", err)
	}
	min := int64(d.cfg.Derive.MinAvailable)
	if min <= 0 {
		min = 5
	}
	if free > min {
		return 0, nil
	}
	logx.Infof("[derive] chain=%d free=%d ≤ %d → 补给一批", chainID, free, min)
	return d.GenerateBatch(ctx, chainID)
}

// GenerateBatch 补给一批：sign_svr 生成父地址 + 派生子地址 → wallet 落库映射 → 发事件
func (d *Deriver) GenerateBatch(ctx context.Context, chainID int64) (added int, err error) {
	if !d.mu.TryLock() {
		logx.Info("[derive] 另一轮补给进行中，跳过")
		return 0, nil
	}
	defer d.mu.Unlock()

	batchSize := int(d.cfg.Derive.ParentBatchSize)
	if batchSize <= 0 {
		batchSize = 2
	}
	perParent := int(d.cfg.Derive.ChildrenPerParent)
	if perParent <= 0 {
		perParent = 5
	}

	// 1. sign_svr 批量生成父地址（BIP44 派生，助记词不出 sign_svr）
	resp, err := d.signer.GenerateParents(ctx, &sign_client.GenerateParentsReq{
		ChainId: chainID,
		Count:   int32(batchSize),
	})
	if err != nil {
		return 0, fmt.Errorf("sign_svr GenerateParents: %w", err)
	}

	batchNo := newBatchNo()
	payload := AddressCreatedPayload{BatchNo: batchNo, ChainID: chainID}

	for _, p := range resp.Parents {
		// 2. 父地址落库（只有地址与序号，无任何密钥材料）
		if err := d.q.AddrParentTab.WithContext(ctx).Create(&model.AddrParentTab{
			ChainID:    chainID,
			ParentAddr: p.ParentAddr,
			Seq:        p.Seq,
			BatchNo:    batchNo,
			Status:     1, // ACTIVE
		}); err != nil {
			// uk 冲突（重试重放）→ 该父跳过
			logx.Errorf("[derive] insert parent %s: %v", p.ParentAddr, err)
			continue
		}
		payload.Parents = append(payload.Parents, AddressCreatedParent{Addr: p.ParentAddr, Seq: p.Seq})

		// 3. sign_svr 批量派生子地址（确定性，重复调用同地址）
		children, err := d.signer.DeriveChildren(ctx, &sign_client.DeriveChildrenReq{
			ParentAddr: p.ParentAddr,
			Count:      int32(perParent),
		})
		if err != nil {
			logx.Errorf("[derive] derive children of %s: %v", p.ParentAddr, err)
			continue
		}
		for _, c := range children.Children {
			if err := d.q.AddressPoolTab.WithContext(ctx).Create(&model.AddressPoolTab{
				ChainID:       chainID,
				ParentAddr:    p.ParentAddr,
				DeriveIndex:   c.DeriveIndex,
				Addr:          c.Addr,
				BatchNo:       batchNo,
				Status:        poolStatusFree, // 布隆（P2）落地后此处改 SEEDING 门控
				Balance:       "0",            // numeric→string 映射：零值空串 PG 不认，显式 0
				NativeBalance: "0",
			}); err != nil {
				logx.Errorf("[derive] insert child %s/%d %s: %v", p.ParentAddr, c.DeriveIndex, c.Addr, err)
				continue
			}
			payload.Children = append(payload.Children, AddressCreatedChild{
				ParentAddr: p.ParentAddr, DeriveIndex: c.DeriveIndex, Addr: c.Addr,
			})
			added++
		}
		logx.Infof("[derive] parent %s (seq=%d) → %d children, batch=%s", p.ParentAddr, p.Seq, len(children.Children), batchNo)
	}

	// 4. 发 wallet.address.created（best-effort：Kafka 不可用不阻塞地址入池，
	// 布隆 P2 接入后此事件成为 SEEDING→FREE 门控依据，届时改为强一致）
	if evt, err := mq.NewEvent("wallet.address.created", batchNo, payload); err == nil {
		if err := d.broker.Publish(ctx, mq.TopicWalletAddrCreated, evt); err != nil {
			logx.Errorf("[derive] publish wallet.address.created: %v（布隆 P2 接入前无影响）", err)
		}
	}
	return added, nil
}

// newBatchNo 补给批次号：derive-YYYYMMDDHHMMSS-<纳秒尾数>
func newBatchNo() string {
	return fmt.Sprintf("derive-%s-%d", time.Now().Format("20060102150405"), time.Now().UnixNano()%1e6)
}

// 地址状态常量（address_pool_tab.status，与 td_v3 §8.5 一致）
const (
	poolStatusFree = 1
)
