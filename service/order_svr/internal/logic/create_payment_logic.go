// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"coin-pay/common/dao/model"
	"coin-pay/service/order_svr/internal/svc"
	"coin-pay/service/order_svr/order"
	wallet "coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type CreatePaymentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// 幂等创建支付单（idem_key 冲突返回原单），内部调 wallet_svr AcquireAddress
func NewCreatePaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePaymentLogic {
	return &CreatePaymentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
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
	q := l.svcCtx.Query
	exist, err := q.PaymentsTab.WithContext(l.ctx).
		Where(q.PaymentsTab.IdemKey.Eq(in.IdemKey)).
		First()
	if err == nil {
		return toCreateResp(exist), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// 2. 生成 pay_id，向 wallet-svr 申请地址（CAS 绑定）
	payID := genPayID()
	addr, err := l.svcCtx.Wallet.AcquireAddress(l.ctx, &wallet.AcquireAddressReq{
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
		Status:          "WAITING_PAYMENT",
		ExpireAt:        timePtr(now.Add(time.Duration(window) * time.Minute)),
	}
	if err := q.PaymentsTab.WithContext(l.ctx).Create(row); err != nil {
		// 并发下 idem 唯一冲突：释放刚绑的地址，返回原单
		if strings.Contains(err.Error(), "duplicate key") &&
			strings.Contains(err.Error(), "uk_payments_idem_key") {
			_, _ = l.svcCtx.Wallet.ReleaseAddress(l.ctx, &wallet.ReleaseAddressReq{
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
	return toCreateResp(row), nil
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
