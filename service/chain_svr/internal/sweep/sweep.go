// Package sweep 定期归集执行器（td_v3 §4.7，扫链+调合约归 chain_svr）
//
// 每轮（Sweep.IntervalMs，进程内单飞）：
//  1. 收集可归集明细：订单 CONFIRMED 且地址 BOUND 的 (地址, 代币) 聚合
//  2. 加油：原生币不足的地址 → operator(wallet:fee=anvil key0) batchFuelNative / 单笔直转
//  3. approve：**逐地址检查 allowance**，额度不足的先做一批 approve（deposit 私钥签，
//     永久 approve max）；sweep_task 细分状态 APPROVING
//  4. 段1 归集：单地址 → deposit 私钥直转（免 approve）；多地址 → operator 签
//     batchSweepToken(batchId, ...) —— batchId=确定性 keccak，合约 executedBatches 防重放，
//     落库 sweep_tx_tab(batch_id 唯一) 作为"是否已上链"的依据
//  5. 状态机细分：PENDING→APPROVING→FUELING→SWEEPING→CONFIRMED
//  6. 完成后发 sweep.batch.confirmed → wallet_svr 消费：地址 SWEEPED + SWEEP_OUT/GAS_COST 记账
package sweep

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/pkg/contract/batchsweep"
	"coin-pay/pkg/contract/token"
	"coin-pay/service/chain_svr/internal/svc"
	"coin-pay/service/sign_svr/sign_client"

	"github.com/ethereum/go-ethereum/common"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// abigen 绑定的已解析 ABI（仅编码 calldata；广播前一律经 sign_svr 签名）
var (
	batchABI, _ = batchsweep.BatchSweepMetaData.GetAbi()
	tokenABI, _ = token.TokenMetaData.GetAbi()
)

// SweepBatchPayload sweep.batch.confirmed 负载（wallet_svr 消费：地址 SWEEPED + 记账）
type SweepBatchPayload struct {
	BatchID string           `json:"batch_id"`
	ChainID int64            `json:"chain_id"`
	Token   string           `json:"token"`
	To      string           `json:"to"`       // 归集出口（sweepTarget）
	TxHash  string           `json:"tx_hash"`  // 归集交易
	GasCost string           `json:"gas_cost"` // 平台承担 gas（18 位 decimal）
	Mode    string           `json:"mode"`     // contract / direct
	Items   []SweepBatchItem `json:"items"`
}

type SweepBatchItem struct {
	AddressID int64  `json:"address_id"`
	Addr      string `json:"addr"`
	PayID     string `json:"pay_id"`
	Amount    string `json:"amount"` // 18 位 decimal
}

type Sweeper struct {
	Svc    *svc.ServiceContext
	query  *query.Query
	repos  *repo.Repos
	signer sign_client.Sign
	broker *mq.Broker
	chain  *chain.Client
	mu     chan struct{}

	sweepTarget common.Address
	operator    common.Address
	cold        common.Address
}

func New(c *svc.ServiceContext, query *query.Query, repos *repo.Repos, signer sign_client.Sign, broker *mq.Broker, chainClient *chain.Client) *Sweeper {
	return &Sweeper{Svc: c, query: query, repos: repos, signer: signer, broker: broker, chain: chainClient, mu: make(chan struct{}, 1)}
}

func (s *Sweeper) Enabled() bool { return s.chain != nil && s.Svc.Config.Chain.RpcURL != "" }

func (s *Sweeper) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.round(ctx); err != nil {
				logx.Errorf("[sweep] %v（下轮重试）", err)
			}
		}
	}
}

// pendingAmount 可归集明细
type pendingAmount struct {
	addressID int64
	taskNo    string
	addr      string
	parent    string
	depIdx    int64
	token     string
	payID     string
	amount    *big.Int
	taskID    int64
}

func (s *Sweeper) round(ctx context.Context) error {
	select {
	case s.mu <- struct{}{}:
	default:
		return nil
	}
	defer func() { <-s.mu }()

	if err := s.loadPlatformAddrs(ctx); err != nil {
		return err
	}
	pendings, err := s.collectPending(ctx)
	if err != nil {
		return err
	}
	if len(pendings) > 0 {
		if err := s.fuelApproveSweep(ctx, pendings); err != nil {
			return err
		}
	}
	return s.vaultRound(ctx)
}

// loadPlatformAddrs 平台钱包地址（sign_svr 引导生成后不变）
func (s *Sweeper) loadPlatformAddrs(ctx context.Context) error {
	if s.sweepTarget != (common.Address{}) {
		return nil
	}
	get := func(ref string) (common.Address, error) {
		resp, err := s.signer.GetWalletAddress(ctx,
			&sign_client.GetWalletAddressReq{KeyRef: "wallet:" + ref})
		if err != nil {
			return common.Address{}, fmt.Errorf("GetWalletAddress(%s): %w", ref, err)
		}
		return common.HexToAddress(resp.Addr), nil
	}
	var err error
	if s.sweepTarget, err = get("sweep"); err != nil {
		return err
	}
	if s.operator, err = get("fee"); err != nil { // operator 默认手续费钱包兼任
		return err
	}
	if s.cold, err = get("cold"); err != nil {
		return err
	}
	logx.Infof("[sweep] 平台地址: sweep=%s operator(fee)=%s cold=%s",
		s.sweepTarget.Hex(), s.operator.Hex(), s.cold.Hex())
	return nil
}

// collectPending 订单 CONFIRMED 且地址仍 BOUND 的入账聚合（原生 SQL，只读）
func (s *Sweeper) collectPending(ctx context.Context) ([]pendingAmount, error) {
	var rows []struct {
		AddressID   int64  `gorm:"column:address_id"`
		Addr        string `gorm:"column:addr"`
		ParentAddr  string `gorm:"column:parent_addr"`
		DeriveIndex int64  `gorm:"column:derive_index"`
		TokenAddr   string `gorm:"column:token_addr"`
		PayID       string `gorm:"column:pay_id"`
		Total       string `gorm:"column:total"`
	}
	err := s.repos.Sweep.CollectPending(ctx, s.pqTokens()).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("collect pending sweeps: %w", err)
	}
	q := s.query
	_ = q
	out := make([]pendingAmount, 0, len(rows))
	for _, r := range rows {
		wei, dErr := chain.Decimal18ToWei(r.Total)
		if dErr != nil {
			logx.Errorf("[sweep] parse total %q: %v", r.Total, dErr)
			continue
		}
		taskNo := fmt.Sprintf("sw-%d-%d-%s", s.Svc.Config.Chain.ChainID, r.AddressID, r.PayID)
		// 建任务（task_no 唯一幂等）；已存在且未完成 → 纳入重试（复用原任务）
		if err := q.SweepTaskTab.WithContext(ctx).Create(&model.SweepTaskTab{
			TaskNo: taskNo, ChainID: s.Svc.Config.Chain.ChainID,
			TokenAddr: r.TokenAddr, AddressID: r.AddressID,
			DepositAddr: r.Addr, Amount: r.Total,
			ToAddr: s.sweepTarget.Hex(), Status: consts.TaskPending,
			GasCostNative: "0", // numeric→string 零值空串 PG 不认
		}); err != nil {
			exist, gErr := q.SweepTaskTab.WithContext(ctx).
				Where(q.SweepTaskTab.TaskNo.Eq(taskNo)).First()
			if gErr != nil {
				continue
			}
			if exist.Status == consts.TaskConfirmed || exist.Status == consts.TaskCanceled {
				continue // 已完成，跳过
			}
			wei, dErr := chain.Decimal18ToWei(r.Total)
			if dErr != nil {
				continue
			}
			out = append(out, pendingAmount{
				addressID: r.AddressID, taskNo: taskNo, addr: r.Addr,
				parent: r.ParentAddr, depIdx: r.DeriveIndex,
				token: r.TokenAddr, payID: r.PayID, amount: wei, taskID: exist.ID,
			})
			continue
		}
		task, err := q.SweepTaskTab.WithContext(ctx).
			Where(q.SweepTaskTab.TaskNo.Eq(taskNo)).First()
		if err != nil {
			continue
		}
		out = append(out, pendingAmount{
			addressID: r.AddressID, taskNo: taskNo, addr: r.Addr,
			parent: r.ParentAddr, depIdx: r.DeriveIndex,
			token: r.TokenAddr, payID: r.PayID, amount: wei, taskID: task.ID,
		})
	}
	return out, nil
}

// fuelApproveSweep 加油 → approve（allowance 预检）→ 归集
func (s *Sweeper) fuelApproveSweep(ctx context.Context, pendings []pendingAmount) error {
	// 按代币分组（加油合并一次做，不分组）
	groups := map[string][]pendingAmount{}
	var all []pendingAmount
	for _, p := range pendings {
		groups[p.token] = append(groups[p.token], p)
		all = append(all, p)
	}

	// 1. 加油（状态 FUELING）
	minNative := big.NewInt(1_000_000_000_000_000)
	if v, err := chain.Decimal18ToWei(s.Svc.Config.Sweep.FuelMinNative); err == nil {
		minNative = v
	}
	var needFuel []pendingAmount
	for _, p := range all {
		bal, err := s.chain.NativeBalance(ctx, common.HexToAddress(p.addr))
		if err != nil {
			return err
		}
		if bal.Cmp(minNative) < 0 {
			needFuel = append(needFuel, p)
		}
	}
	if len(needFuel) > 0 {
		s.setTaskStatus(ctx, needFuel, consts.TaskFueling)
		if err := s.fuel(ctx, needFuel); err != nil {
			return fmt.Errorf("fuel: %w", err)
		}
	}

	// 2. 每代币：allowance 预检 → 批量 approve（APPROVING）→ 归集（SWEEPING）
	for tokenAddr, items := range groups {
		if err := s.sweepTokenGroup(ctx, tokenAddr, items); err != nil {
			logx.Errorf("[sweep] token %s: %v", tokenAddr, err)
		}
	}
	return nil
}

// sweepTokenGroup 单代币组：approve（allowance 不足者）→ 归集 → 完成事件
func (s *Sweeper) sweepTokenGroup(ctx context.Context, tokenAddr string, items []pendingAmount) error {
	tokAddr := common.HexToAddress(tokenAddr)
	batchSweepAddr := s.Svc.Config.Chain.BatchSweepAddr
	useContract := batchSweepAddr != "" && len(items) > 1 && len(items) <= 200

	// 3. allowance 预检：合约路径下任一地址额度不足 → 该地址先 approve max（永久）
	if useContract {
		spender := common.HexToAddress(batchSweepAddr)
		var needApprove []pendingAmount
		for _, p := range items {
			allowance, err := s.tokenAllowance(ctx, tokAddr, common.HexToAddress(p.addr), spender)
			if err != nil {
				return err
			}
			if allowance.Cmp(p.amount) < 0 { // 额度不够本批归集 → 补 approve
				needApprove = append(needApprove, p)
			}
		}
		if len(needApprove) > 0 {
			s.setTaskStatus(ctx, needApprove, consts.TaskApproving)
			for _, p := range needApprove {
				if err := s.approveMax(ctx, p, tokAddr, spender); err != nil {
					return fmt.Errorf("approve %s: %w", p.addr, err)
				}
			}
		}
	}

	// 4. 归集交易（SWEEPING）
	s.setTaskStatus(ctx, items, consts.TaskSweeping)
	batchID := s.buildBatchID(tokenAddr, items)
	var sweepErr error
	var txHash string
	var gasCost *big.Int
	done := items // 合约路径整批一次广播，成功即全部完成
	switch {
	case useContract:
		froms := make([]common.Address, 0, len(items))
		amounts := make([]*big.Int, 0, len(items))
		for _, p := range items {
			froms = append(froms, common.HexToAddress(p.addr))
			amounts = append(amounts, p.amount)
		}
		data, err := batchABI.Pack("batchSweepToken", contractBatchID(batchID), tokAddr, froms, amounts)
		if err != nil {
			sweepErr = err
			break
		}
		if err := s.recordBatchTx(ctx, batchID, tokenAddr, items, big.NewInt(0), consts.SweepTxPending); err != nil {
			sweepErr = err // 已上链过的批次（重复）→ 不再广播
			break
		}
		txHash, rcpt, err := s.signAndSend(ctx, "wallet:fee", s.operator,
			common.HexToAddress(batchSweepAddr), big.NewInt(0), data)
		if err != nil {
			sweepErr = err
			s.markBatchTx(ctx, batchID, "", 0, consts.SweepTxFailed)
			break
		}
		gasCost = new(big.Int).Mul(new(big.Int).SetUint64(rcpt.GasUsed), rcpt.EffectiveGasPrice)
		s.markBatchTx(ctx, batchID, txHash, rcpt.BlockNumber.Int64(), consts.SweepTxSubmitted)
		logx.Infof("[sweep] 合约批量归集 %d 地址 %s tx=%s gas=%s batch=%s",
			len(items), tokenAddr, txHash, chain.WeiToDecimal18(gasCost), batchID)
	default:
		// 单地址直转 / 无合约退化：deposit 私钥直转 sweepTarget（免 approve）
		// 每笔同样落 sweep_tx_tab（batch_id 加序号区分，防重复归集语义一致）
		// D1：直转广播非幂等（合约有 executedBatches 防重放，直转没有），广播前必须查残留
		done = nil // 逐笔判定，只收敛实际完成的明细（被拦截的不进任务终态/事件，防重复记账）
		for i, p := range items {
			directBatch := batchID
			if len(items) > 1 {
				directBatch = fmt.Sprintf("%s-d%d", batchID, i)
			}
			// 残留判定（广播前）：
			//   非 CONFIRMED（PENDING 残留 = 崩溃在广播后/标记前）→ 无法断定链上是否已成功
			//     → 跳过本轮不广播，留任务非终态 + 错误日志，人工核对链上后处理
			//   CONFIRMED → 上轮已转成功、终态未收敛（崩溃窗口）→ 不广播，纳入本轮收敛
			//     （下游 wallet_svr 按 entry_no 幂等，补发事件安全）
			exist, err := s.sweepTxByBatch(ctx, directBatch)
			if err != nil {
				sweepErr = err
				break
			}
			if exist != nil && exist.Status != consts.SweepTxConfirmed {
				logx.Errorf("[sweep] 直转 %s 批 %s 残留状态 %s（疑似已广播未确认），跳过本轮防重放，需人工核对链上",
					p.addr, directBatch, exist.Status)
				continue
			}
			if exist != nil {
				if txHash == "" {
					txHash = exist.TxHash // 全部为收敛批次时事件仍带得上轮交易哈希
				}
				done = append(done, p)
				continue
			}
			data, err := tokenABI.Pack("transfer", s.sweepTarget, p.amount)
			if err != nil {
				sweepErr = err
				break
			}
			keyRef := fmt.Sprintf("child:%s/%d", p.parent, p.depIdx)
			th, rcpt, err := s.signAndSend(ctx, keyRef, common.HexToAddress(p.addr), tokAddr, big.NewInt(0), data)
			if err != nil {
				sweepErr = fmt.Errorf("direct %s: %w", p.addr, err)
				break
			}
			txHash = th
			var directGas *big.Int
			if rcpt != nil {
				directGas = new(big.Int).Mul(new(big.Int).SetUint64(rcpt.GasUsed), rcpt.EffectiveGasPrice)
				gasCost = directGas
			}
			_ = s.recordBatchTx(ctx, directBatch, tokenAddr, []pendingAmount{p}, p.amount, consts.SweepTxPending)
			s.markBatchTx(ctx, directBatch, th, 0, consts.SweepTxConfirmed)
			done = append(done, p)
			logx.Infof("[sweep] 直转 %s %s → sweep tx=%s", p.addr, chain.WeiToDecimal18(p.amount), th)
		}
	}
	if sweepErr != nil {
		return sweepErr // 任务留 SWEEPING 态：合约批下轮 record 冲突拦截；直转残留走上方 D1 跳过
	}
	if len(done) == 0 {
		return nil // 直转全部被防重放拦截：不收敛不事件，等人工核对
	}

	// 5. sweep_tx CONFIRMED + 任务 CONFIRMED + 完成事件（wallet_svr 消费推地址/记账）
	s.markBatchTx(ctx, batchID, txHash, 0, consts.SweepTxConfirmed)
	now := time.Now()
	for _, p := range done {
		_, _ = s.query.SweepTaskTab.WithContext(ctx).
			Where(s.query.SweepTaskTab.ID.Eq(p.taskID)).
			Updates(model.SweepTaskTab{Status: consts.TaskConfirmed, TxHash: txHash, ExecutedAt: &now})
	}
	gasStr := "0"
	if gasCost != nil {
		gasStr = chain.WeiToDecimal18(gasCost)
	}
	if err := s.publishBatchConfirmed(ctx, batchID, tokenAddr, txHash, gasStr, batchItems(done)); err != nil {
		logx.Errorf("[sweep] publish sweep.batch.confirmed: %v", err)
	}
	return nil
}

// contractBatchID 批次 ID 字符串 → 合约 bytes32（sha256 全串，确定性映射保证链上防重放）
// （原直传 string：abi.Pack 报 "cannot use string as type array"——合约路径首次执行才暴露）
func contractBatchID(id string) [32]byte {
	return sha256.Sum256([]byte(id))
}

// buildBatchID 确定性批次 ID：同批重试同 ID（合约防重放生效），内容变化则新 ID
func (s *Sweeper) buildBatchID(tokenAddr string, items []pendingAmount) string {
	sorted := make([]pendingAmount, len(items))
	copy(sorted, items)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].addressID < sorted[j].addressID })

	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("%d|%s|", s.Svc.Config.Chain.ChainID, tokenAddr)))
	for _, p := range sorted {
		h.Write([]byte(fmt.Sprintf("%d|%s|%s|%s", p.addressID, p.addr, p.payID, p.amount.String())))
	}
	return fmt.Sprintf("swb-%d-%s", s.Svc.Config.Chain.ChainID, hex.EncodeToString(h.Sum(nil)))
}

// batchItems 事件负载明细（只含实际完成归集的明细）
func batchItems(items []pendingAmount) []SweepBatchItem {
	out := make([]SweepBatchItem, 0, len(items))
	for _, p := range items {
		out = append(out, SweepBatchItem{
			AddressID: p.addressID, Addr: p.addr, PayID: p.payID,
			Amount: chain.WeiToDecimal18(p.amount),
		})
	}
	return out
}

// sweepTxByBatch 按批次查 sweep_tx 残留（D1 直转防重放前置检查；无记录返回 nil,nil）
func (s *Sweeper) sweepTxByBatch(ctx context.Context, batchID string) (*model.SweepTxTab, error) {
	row, err := s.query.SweepTxTab.WithContext(ctx).
		Where(s.query.SweepTxTab.BatchID.Eq(batchID)).First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row, nil
}

// recordBatchTx 落 sweep_tx_tab（batch_id 唯一）；已存在说明该批已上链/在途 → 拒绝重复
func (s *Sweeper) recordBatchTx(ctx context.Context, batchID, tokenAddr string, items []pendingAmount, total *big.Int, status string) error {
	fromJSON, _ := json.Marshal(func() []string {
		out := make([]string, 0, len(items))
		for _, p := range items {
			out = append(out, p.addr)
		}
		return out
	}())
	err := s.query.SweepTxTab.WithContext(ctx).Create(&model.SweepTxTab{
		ChainID: s.Svc.Config.Chain.ChainID, BatchID: batchID,
		TokenAddr: tokenAddr, FromAddrs: string(fromJSON),
		ToAddr: s.sweepTarget.Hex(), TotalAmount: chain.WeiToDecimal18(total),
		GasCost: "0", // numeric→string 零值空串 PG 不认
		Status:  status,
	})
	if err != nil {
		logx.Errorf("[sweep] batch %s 已存在（重复归集拦截）", batchID)
		return fmt.Errorf("batch %s already recorded: %w", batchID, err)
	}
	return nil
}

func (s *Sweeper) markBatchTx(ctx context.Context, batchID, txHash string, block int64, status string) {
	upd := model.SweepTxTab{Status: status}
	if txHash != "" {
		upd.TxHash = txHash
	}
	if block > 0 {
		upd.BlockNumber = block
	}
	_, _ = s.query.SweepTxTab.WithContext(ctx).
		Where(s.query.SweepTxTab.BatchID.Eq(batchID)).
		Updates(upd)
}

func (s *Sweeper) setTaskStatus(ctx context.Context, items []pendingAmount, status string) {
	for _, p := range items {
		_, _ = s.query.SweepTaskTab.WithContext(ctx).
			Where(s.query.SweepTaskTab.ID.Eq(p.taskID),
				s.query.SweepTaskTab.Status.Neq("CONFIRMED")).
			Updates(model.SweepTaskTab{Status: status})
	}
}

// tokenAllowance 查 allowance(owner, spender)
func (s *Sweeper) tokenAllowance(ctx context.Context, tokAddr, owner, spender common.Address) (*big.Int, error) {
	data, err := tokenABI.Pack("allowance", owner, spender)
	if err != nil {
		return nil, err
	}
	res, err := s.chain.CallContract(ctx, tokAddr, data)
	if err != nil {
		return nil, err
	}
	if len(res) != 32 {
		return nil, fmt.Errorf("allowance ret len %d", len(res))
	}
	return new(big.Int).SetBytes(res), nil
}

// approveMax deposit 私钥 approve(spender, max)：待归集地址一次性永久授权
func (s *Sweeper) approveMax(ctx context.Context, p pendingAmount, tokAddr, spender common.Address) error {
	data, err := tokenABI.Pack("approve", spender, new(big.Int).Sub(
		new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1)))
	if err != nil {
		return err
	}
	keyRef := fmt.Sprintf("child:%s/%d", p.parent, p.depIdx)
	txHash, _, err := s.signAndSend(ctx, keyRef, common.HexToAddress(p.addr), tokAddr, big.NewInt(0), data)
	if err != nil {
		return err
	}
	logx.Infof("[sweep] approve max %s → BatchSweep tx=%s", p.addr, txHash)
	return nil
}

// fuel 给待归集地址补原生币（合约批量 / 单笔直转退化；资金与 gas 都来自 operator=anvil key0）
func (s *Sweeper) fuel(ctx context.Context, needFuel []pendingAmount) error {
	perAddr := big.NewInt(10_000_000_000_000_000)
	if v, err := chain.Decimal18ToWei(s.Svc.Config.Sweep.FuelPerAddr); err == nil {
		perAddr = v
	}
	feeBal, err := s.chain.NativeBalance(ctx, s.operator)
	if err != nil {
		return err
	}
	need := new(big.Int).Mul(perAddr, big.NewInt(int64(len(needFuel))))
	if feeBal.Cmp(need) < 0 {
		logx.Errorf("[sweep] operator %s 原生币不足: %s < 需 %s（anvil key0 应有 10000 ETH，检查配置）",
			s.operator.Hex(), chain.WeiToDecimal18(feeBal), chain.WeiToDecimal18(need))
		return nil // 本轮放弃，等资金
	}

	batchAddr := s.Svc.Config.Chain.BatchSweepAddr
	if batchAddr != "" && len(needFuel) > 1 {
		tos := make([]common.Address, 0, len(needFuel))
		amounts := make([]*big.Int, 0, len(needFuel))
		for _, p := range needFuel {
			tos = append(tos, common.HexToAddress(p.addr))
			amounts = append(amounts, perAddr)
		}
		data, err := batchABI.Pack("batchFuelNative", tos, amounts)
		if err != nil {
			return err
		}
		txHash, _, err := s.signAndSendWithValue(ctx, "wallet:fee", s.operator,
			common.HexToAddress(batchAddr), need, data)
		if err != nil {
			return err
		}
		logx.Infof("[sweep] batchFuelNative %d 地址共 %s wei tx=%s", len(tos), need.String(), txHash)
		return nil
	}
	for _, p := range needFuel {
		txHash, _, err := s.signAndSendWithValue(ctx, "wallet:fee", s.operator,
			common.HexToAddress(p.addr), perAddr, nil)
		if err != nil {
			return err
		}
		logx.Infof("[sweep] fuel %s %s wei tx=%s", p.addr, perAddr.String(), txHash)
	}
	return nil
}

// vaultRound 段2 入库：归集钱包余额 ≥ 阈值 → transfer → 冷钱包（wallet: 私钥 + vault_task_tab）
func (s *Sweeper) vaultRound(ctx context.Context) error {
	vaultMin := new(big.Int)
	if v, err := chain.Decimal18ToWei(s.Svc.Config.Sweep.VaultMinAmount); err == nil {
		vaultMin = v
	}
	if vaultMin.Sign() == 0 {
		return nil // 未配置 = 关闭段2
	}
	for _, t := range s.Svc.Config.Chain.TokenAddrs {
		tokAddr := common.HexToAddress(t)
		bal, err := s.chain.TokenBalance(ctx, tokAddr, s.sweepTarget)
		if err != nil {
			return err
		}
		if bal.Cmp(vaultMin) < 0 {
			continue
		}
		vaultNo := fmt.Sprintf("vt-%d-%s-%d", s.Svc.Config.Chain.ChainID, t, time.Now().Unix())
		if err := s.query.VaultTaskTab.WithContext(ctx).Create(&model.VaultTaskTab{
			VaultNo: vaultNo, ChainID: s.Svc.Config.Chain.ChainID,
			FromAddr: s.sweepTarget.Hex(), ToAddr: s.cold.Hex(),
			Amount: chain.WeiToDecimal18(bal), Status: consts.TaskPending,
			GasPrice: "0", // NUMERIC 列空串非法；实签 gas 在签名阶段产生，此处占位
		}); err != nil {
			logx.Errorf("[sweep] create vault task: %v", err)
			continue
		}
		data, err := tokenABI.Pack("transfer", s.cold, bal)
		if err != nil {
			return err
		}
		txHash, _, err := s.signAndSend(ctx, "wallet:sweep", s.sweepTarget, tokAddr, big.NewInt(0), data)
		if err != nil {
			return fmt.Errorf("vault transfer: %w", err)
		}
		now := time.Now()
		_, _ = s.query.VaultTaskTab.WithContext(ctx).
			Where(s.query.VaultTaskTab.VaultNo.Eq(vaultNo)).
			Updates(model.VaultTaskTab{Status: consts.VaultConfirmed, TxHash: txHash, ExecutedAt: &now})
		logx.Infof("[sweep] 段2 入库 %s %s → cold tx=%s", chain.WeiToDecimal18(bal), t, txHash)
	}
	return nil
}

// publishBatchConfirmed 发 sweep.batch.confirmed（wallet_svr：地址 SWEEPED + SWEEP_OUT/GAS_COST 记账）
func (s *Sweeper) publishBatchConfirmed(ctx context.Context, batchID, tokenAddr, txHash, gasCost string, items []SweepBatchItem) error {
	payload := SweepBatchPayload{
		BatchID: batchID, ChainID: s.Svc.Config.Chain.ChainID, Token: tokenAddr,
		To: s.sweepTarget.Hex(), TxHash: txHash, GasCost: gasCost,
		Mode: "contract", Items: items,
	}
	evt, err := mq.NewEvent(consts.EventSweepBatchConfirmed, batchID, payload)
	if err != nil {
		return err
	}
	if err := s.broker.Publish(ctx, mq.TopicName("sweep.batch.confirmed"), evt); err != nil {
		return err
	}
	logx.Infof("[sweep] batch=%s %d 地址归集完成 → sweep.batch.confirmed", batchID, len(items))
	return nil
}

// pqTokens 监听的 token 地址（pg 数组参数）
func (s *Sweeper) pqTokens() []string { return s.Svc.Config.Chain.TokenAddrs }
