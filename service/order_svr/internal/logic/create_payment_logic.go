// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"coin-pay/common/consts"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"coin-pay/common/dao/model"
	"coin-pay/common/mq"
	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"
	"coin-pay/service/order_svr/order"
	wallet "coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type CreatePaymentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

// 幂等创建支付单（idem_key 冲突返回原单），内部调 wallet_svr AcquireAddress
func NewCreatePaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *CreatePaymentLogic {
	return &CreatePaymentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

func genPayID() string {
	return fmt.Sprintf("P%s%06d", time.Now().Format("20060102150405"), rand.Intn(1000000))
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func timePtr(t time.Time) *time.Time { return &t }

func fmtTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (l *CreatePaymentLogic) CreatePayment(in *order.CreatePaymentReq) (*order.CreatePaymentResp, error) {
	// 1. 幂等：idem_key 命中直接返回原单（td_v3 §5.13 单字段唯一）
	q := l.deps.Query
	exist, err := q.PaymentsTab.WithContext(l.ctx).
		Where(q.PaymentsTab.IdemKey.Eq(in.IdemKey)).
		First()
	if err == nil {
		return toCreateResp(exist), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// 2. token 合法性校验（必须在 token_meta_tab 且 enabled）
	if in.TokenAddr == "" {
		return nil, fmt.Errorf("token_addr required")
	}
	tokCnt, tokErr := l.deps.Query.TokenMetaTab.WithContext(l.ctx).
		Where(l.deps.Query.TokenMetaTab.TokenAddr.Eq(in.TokenAddr),
			l.deps.Query.TokenMetaTab.Enabled.Eq(1)).
		Count()
	if tokErr != nil || tokCnt == 0 {
		return nil, fmt.Errorf("unsupported token %q（GET /api/v1/tokens 查询支持的代币）", in.TokenAddr)
	}

	// 3. 生成 pay_id，向 wallet-svr 申请地址（CAS 绑定）
	payID := genPayID()
	addr, err := Wallet().AcquireAddress(l.ctx, &wallet.AcquireAddressReq{
		ChainId: in.ChainId,
		PayId:   payID,
	})
	if err != nil {
		return nil, fmt.Errorf("acquire address: %w", err)
	}

	window := in.PayWindowMinutes
	if window <= 0 {
		window = l.svcCtx.Config.PayWindowMinutes
	}
	now := time.Now()
	row := &model.PaymentsTab{
		PayID:           payID,
		MerchantID:      in.MerchantId,
		MerchantOrderNo: in.MerchantOrderNo,
		IdemKey:         in.IdemKey,
		ChainID:         in.ChainId,
		TokenAddr:       in.TokenAddr, // TODO: token 符号 → 合约地址映射表（部署配置）
		ExpectedAmount:  in.Amount,
		PaidAmount:      "0",
		DepositAddr:     addr.Addr,
		AddressID:       addr.AddressId,
		Status:          consts.PayStatusWaitingPayment,
		ExpireAt:        timePtr(now.Add(time.Duration(window) * time.Minute)),
	}
	if err := q.PaymentsTab.WithContext(l.ctx).Create(row); err != nil {
		// 并发下 idem 唯一冲突：释放刚绑的地址，返回原单
		if strings.Contains(err.Error(), "duplicate key") &&
			strings.Contains(err.Error(), "uk_payments_idem_key") {
			_, _ = Wallet().ReleaseAddress(l.ctx, &wallet.ReleaseAddressReq{
				AddressId: addr.AddressId,
				PayId:     payID,
			})
			if exist, e2 := q.PaymentsTab.WithContext(l.ctx).
				Where(q.PaymentsTab.IdemKey.Eq(in.IdemKey)).First(); e2 == nil {
				return toCreateResp(exist), nil
			}
		}
		return nil, err
	}

	logx.Infof("payment created: pay_id=%s merchant=%d addr=%s expire=%s",
		row.PayID, row.MerchantID, row.DepositAddr, fmtTimePtr(row.ExpireAt))

	// 开发期 mock：延迟 N 秒假装链上确认（goroutine，不阻塞下单）。
	// 真实实现为 chain_svr 扫链 → UpdatePaymentStatus → 发 payment.confirmed（td_v3 §7.2）
	if l.svcCtx.Config.MockChain {
		go l.mockConfirm(row.PayID, in.Amount, in.ChainId)
	}

	return toCreateResp(row), nil
}

// mockConfirm 延迟模拟链上确认：状态推到 CONFIRMED（fake tx_hash）→ 发 Kafka payment.confirmed。
// 仅内存调度：进程重启会丢失未触发的 mock 确认（开发行为，可接受）
func (l *CreatePaymentLogic) mockConfirm(payID, amount string, chainID int64) {
	delay := time.Duration(l.svcCtx.Config.MockConfirmAfterSeconds) * time.Second
	if delay <= 0 {
		delay = 5 * time.Second
	}
	time.Sleep(delay)

	ctx := context.Background()
	// fake tx hash：sha256(payID) 的 64 位 hex
	sum := sha256.Sum256([]byte("mocktx:" + payID))
	txHash := "0x" + hex.EncodeToString(sum[:])

	ul := NewUpdatePaymentStatusLogic(ctx, l.svcCtx, l.deps)
	if _, err := ul.UpdatePaymentStatus(&order.UpdatePaymentStatusReq{
		PayId:         payID,
		ToStatus:      "CONFIRMED",
		TxHash:        txHash,
		PaidAmount:    amount,
		Confirmations: 6,
	}); err != nil {
		logx.Errorf("mock confirm %s: %v", payID, err)
		return
	}

	evt, err := mq.NewEvent(mq.TopicPaymentConfirmed, payID, map[string]any{
		"pay_id":       payID,
		"tx_hash":      txHash,
		"amount":       amount,
		"chain_id":     chainID,
		"confirmed_at": time.Now().Format(time.RFC3339),
	})
	if err != nil {
		logx.Errorf("mock event %s: %v", payID, err)
		return
	}
	// Kafka 未起时事件会丢（mock 一次性 fire）：3 次重试兜底，仍失败则放弃
	var pubErr error
	for i := 0; i < 3; i++ {
		if pubErr = Broker().Publish(ctx, mq.TopicPaymentConfirmed, evt); pubErr == nil {
			break
		}
		logx.Errorf("mock publish %s (attempt %d): %v", payID, i+1, pubErr)
		time.Sleep(2 * time.Second)
	}
	if pubErr != nil {
		logx.Errorf("mock publish %s 最终失败（事件丢弃）: %v", payID, pubErr)
		return
	}
	logx.Infof("mock confirmed & published: pay_id=%s tx=%s", payID, txHash)
}

func toCreateResp(p *model.PaymentsTab) *order.CreatePaymentResp {
	return &order.CreatePaymentResp{
		PayId:          p.PayID,
		DepositAddr:    p.DepositAddr,
		AddressId:      p.AddressID,
		ExpectedAmount: p.ExpectedAmount,
		ExpireAt:       fmtTimePtr(p.ExpireAt),
		Status:         p.Status,
	}
}
