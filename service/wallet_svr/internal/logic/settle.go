package logic

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/service/wallet_svr/internal/deps"
	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 结算域：RecordSettleOut（SETTLE_OUT 分录 + 三层流转）+ GetMerchantBalance。

type RecordSettleOutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

func NewRecordSettleOutLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *RecordSettleOutLogic {
	return &RecordSettleOutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

// RecordSettleOut 结算出款记账（settle_svr 打款上链确认后调用）：
// 借 商户 Available / 贷 Treasury（SETTLE_OUT 分录，SETTLE:{batch_no} 幂等），
// Available -= amount、Settled += amount（层间单向流转，td_v3 §4.8）
func (l *RecordSettleOutLogic) RecordSettleOut(in *wallet.RecordSettleOutReq) (*wallet.RecordSettleOutResp, error) {
	if in.BatchNo == "" || in.MerchantId <= 0 || in.Amount == "" {
		return nil, status.Errorf(codes.InvalidArgument, "batch_no/merchant_id/amount required")
	}
	amt, err := chain.Decimal18ToWei(in.Amount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "bad amount: %v", err)
	}
	entryNo := consts.EntryNoSettle + in.BatchNo

	err = l.svcCtx.DB.WithContext(l.ctx).Transaction(func(tx *gorm.DB) error {
		// get-or-create（与 ledger.account 同语义）：treasury 等账户可能从未被记账路径创建过
		merchant := &model.LedgerAccountTab{}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("merchant_id = ? AND account_type = ? AND currency = ?", in.MerchantId, consts.AcctMerchant, in.Currency).
			First(merchant).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			merchant = &model.LedgerAccountTab{MerchantID: in.MerchantId, AccountType: consts.AcctMerchant,
				Currency: in.Currency, PendingBalance: "0", AvailableBalance: "0", SettledBalance: "0"}
			if err := tx.Create(merchant).Error; err != nil {
				return err
			}
		}
		treasury := &model.LedgerAccountTab{}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("merchant_id = 0 AND account_type = ? AND currency = ?", consts.AcctTreasury, in.Currency).
			First(treasury).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			treasury = &model.LedgerAccountTab{MerchantID: 0, AccountType: consts.AcctTreasury,
				Currency: in.Currency, PendingBalance: "0", AvailableBalance: "0", SettledBalance: "0"}
			if err := tx.Create(treasury).Error; err != nil {
				return err
			}
		}

		// Available -= amount；Settled += amount
		avail, dErr := chain.Decimal18ToWei(merchant.AvailableBalance)
		if dErr != nil {
			return dErr
		}
		if avail.Cmp(amt) < 0 {
			return status.Errorf(codes.FailedPrecondition, "insufficient available balance")
		}
		newAvail := chain.WeiToDecimal18(bigSub(avail, amt))
		settled, dErr := chain.Decimal18ToWei(merchant.SettledBalance)
		if dErr != nil {
			return dErr
		}
		newSettled := chain.WeiToDecimal18(bigAdd(settled, amt))
		if err := tx.Model(&model.LedgerAccountTab{}).Where("id = ?", merchant.ID).
			Updates(map[string]interface{}{"available_balance": newAvail, "settled_balance": newSettled}).Error; err != nil {
			return err
		}

		// 两腿分录（借 Available / 贷 Treasury；uk (entry_no, direction) 幂等）
		for _, leg := range []struct {
			acct *model.LedgerAccountTab
			dir  int16
			bal  string
		}{{merchant, consts.DirectionDebit, newAvail}, {treasury, consts.DirectionCredit, treasury.PendingBalance}} {
			if err := tx.Create(&model.LedgerEntryTab{
				EntryNo: entryNo, AccountID: leg.acct.ID, MerchantID: in.MerchantId,
				Direction: leg.dir, Amount: in.Amount, BalanceAfter: leg.bal,
				EntryType: consts.EntrySettleOut, RefType: "SETTLEMENT", RefID: in.BatchNo,
				Memo: fmt.Sprintf("to=%s", in.ToAddr), OccurredAt: time.Now(),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if status.Code(err) == codes.FailedPrecondition || status.Code(err) == codes.InvalidArgument {
			return nil, err // 业务错误如实返回
		}
		if strings.Contains(err.Error(), "duplicate key") {
			// 幂等冲突（重复调用）直接返回成功
			logx.Infof("[wallet] settle %s 记账冲突（幂等放行）: %v", in.BatchNo, err)
			return &wallet.RecordSettleOutResp{EntryNo: entryNo}, nil
		}
		return nil, err // 其余错误（查不到账户/DB 故障）如实上抛，不得静默吞掉
	}
	logx.Infof("[wallet] SETTLE_OUT batch=%s merchant=%d amount=%s", in.BatchNo, in.MerchantId, in.Amount)
	return &wallet.RecordSettleOutResp{EntryNo: entryNo}, nil
}

func bigSub(a, b *big.Int) *big.Int { return new(big.Int).Sub(a, b) }
func bigAdd(a, b *big.Int) *big.Int { return new(big.Int).Add(a, b) }

type GetMerchantBalanceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

func NewGetMerchantBalanceLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *GetMerchantBalanceLogic {
	return &GetMerchantBalanceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 商户三层余额查询（结算前风控校验）
func (l *GetMerchantBalanceLogic) GetMerchantBalance(in *wallet.GetMerchantBalanceReq) (*wallet.GetMerchantBalanceResp, error) {
	// todo: add your logic here and delete this line

	resp := &wallet.GetMerchantBalanceResp{Balance: &wallet.MerchantBalance{}}
	q := l.deps.Query
	acct, err := q.LedgerAccountTab.WithContext(l.ctx).
		Where(q.LedgerAccountTab.MerchantID.Eq(in.MerchantId),
			q.LedgerAccountTab.AccountType.Eq(1),
			q.LedgerAccountTab.Currency.Eq(in.Currency)).
		First()
	if err == nil {
		resp.Balance.Pending = acct.PendingBalance
		resp.Balance.Available = acct.AvailableBalance
		resp.Balance.Settled = acct.SettledBalance
	}
	return resp, nil
}
