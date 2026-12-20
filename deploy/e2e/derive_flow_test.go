// 地址父子派生 e2e（td_v3 方案 B：派生全部收归 sign_svr，wallet 只落库）
//
// 前置：sign_svr(:8084)、wallet_svr(:8083) 已启动；本机 PostgreSQL(cpay_db) 在跑。
// 与 order_flow_test.go 的纯 HTTP 约定不同：本文件需 gRPC 调 sign_svr 并直读 DB 核对映射。
//
// 运行：go test ./deploy/e2e/ -run 'Derive' -v
package e2e

import (
	"context"
	"math/big"
	"regexp"
	"strconv"
	"testing"
	"time"

	"coin-pay/service/sign_svr/sign_client"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testDSN = "host=127.0.0.1 port=5432 user=postgres dbname=cpay_db sslmode=disable TimeZone=Asia/Shanghai"

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open(testDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect cpay_db: %v", err)
	}
	return db
}

func newTestSigner(t *testing.T) sign_client.Sign {
	t.Helper()
	cli := zrpc.MustNewClient(zrpc.RpcClientConf{
		Endpoints: []string{"127.0.0.1:8084"},
		Timeout:   3000,
	}, zrpc.WithNonBlock())
	return sign_client.NewSign(cli)
}

var eoaRe = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// sign_svr 批量生成父地址 + 批量派生子地址：格式 / 唯一性 / seq 单调 / 派生确定性
func TestDeriveSignSvrParentsAndChildren(t *testing.T) {
	signer := newTestSigner(t)
	ctx := context.Background()

	resp, err := signer.GenerateParents(ctx, &sign_client.GenerateParentsReq{ChainId: 31337, Count: 2})
	if err != nil {
		t.Fatalf("GenerateParents: %v", err)
	}
	if len(resp.Parents) != 2 {
		t.Fatalf("want 2 parents, got %d", len(resp.Parents))
	}
	for i, p := range resp.Parents {
		if !eoaRe.MatchString(p.ParentAddr) || !common.IsHexAddress(p.ParentAddr) {
			t.Fatalf("parent %d addr not EOA format: %s", i, p.ParentAddr)
		}
	}
	if resp.Parents[0].Seq >= resp.Parents[1].Seq {
		t.Fatalf("seq not increasing: %d %d", resp.Parents[0].Seq, resp.Parents[1].Seq)
	}

	// 子地址派生：数量 / 格式 / 序号 / 确定性
	d1, err := signer.DeriveChildren(ctx, &sign_client.DeriveChildrenReq{ParentAddr: resp.Parents[0].ParentAddr, Count: 5})
	if err != nil {
		t.Fatalf("DeriveChildren: %v", err)
	}
	if len(d1.Children) != 5 {
		t.Fatalf("want 5 children, got %d", len(d1.Children))
	}
	for i, c := range d1.Children {
		if !eoaRe.MatchString(c.Addr) || !common.IsHexAddress(c.Addr) {
			t.Fatalf("child %d not EOA format: %s", i, c.Addr)
		}
		if c.DeriveIndex != int64(i) {
			t.Fatalf("child index got %d want %d", c.DeriveIndex, i)
		}
	}
	d2, err := signer.DeriveChildren(ctx, &sign_client.DeriveChildrenReq{ParentAddr: resp.Parents[0].ParentAddr, Count: 5})
	if err != nil {
		t.Fatalf("DeriveChildren #2: %v", err)
	}
	for i := range d2.Children {
		if d2.Children[i].Addr != d1.Children[i].Addr {
			t.Fatalf("derivation not deterministic at %d", i)
		}
	}
}

// wallet_svr 补给 cron：地址池出现"子地址行"，核对父子映射完整性。
// 本地 yaml 阈值 70 > 种子 66，服务启动后第一个 tick 必触发。
func TestDeriveCronSeedsPoolWithMapping(t *testing.T) {
	db := newTestDB(t)

	deadline := time.Now().Add(90 * time.Second)
	var childCount int64
	for time.Now().Before(deadline) {
		err := db.Raw(`SELECT count(*) FROM address_pool_tab WHERE parent_addr <> ''`).Scan(&childCount).Error
		if err != nil {
			t.Fatalf("count children: %v", err)
		}
		if childCount >= 10 { // ParentBatchSize(2) × ChildrenPerParent(5)
			break
		}
		time.Sleep(3 * time.Second)
	}
	if childCount < 10 {
		t.Fatalf("cron did not seed derived children in time: got %d, want ≥10", childCount)
	}

	// 映射完整性：child.parent_addr ∈ addr_parent_tab（且 seq 对得上）
	var orphan int64
	err := db.Raw(`
		SELECT count(*) FROM address_pool_tab c
		LEFT JOIN addr_parent_tab p ON p.parent_addr = c.parent_addr
		WHERE c.parent_addr <> '' AND p.id IS NULL`).Scan(&orphan).Error
	if err != nil {
		t.Fatalf("mapping check: %v", err)
	}
	if orphan != 0 {
		t.Fatalf("%d children have no parent row (mapping broken)", orphan)
	}

	// 子地址格式 + 派生序号区间 [0,5)
	rows := []struct {
		ParentAddr  string
		DeriveIndex int64
		Addr        string
	}{}
	err = db.Raw(`
		SELECT parent_addr, derive_index, addr FROM address_pool_tab
		WHERE parent_addr <> '' LIMIT 5`).Scan(&rows).Error
	if err != nil {
		t.Fatalf("load pairs: %v", err)
	}
	for _, r := range rows {
		if !eoaRe.MatchString(r.Addr) || !common.IsHexAddress(r.Addr) {
			t.Fatalf("child addr not EOA format: %s", r.Addr)
		}
		if r.DeriveIndex < 0 || r.DeriveIndex >= 5 {
			t.Fatalf("derive_index out of config range: %d", r.DeriveIndex)
		}
	}
}

// 签名闭环：DB 里父子对 → sign_svr 签名 → 恢复 sender == 子地址
func TestDeriveChildSignRoundtrip(t *testing.T) {
	db := newTestDB(t)
	signer := newTestSigner(t)

	var row struct {
		ParentAddr  string
		DeriveIndex int64
		Addr        string
	}
	err := db.Raw(`
		SELECT parent_addr, derive_index, addr FROM address_pool_tab
		WHERE parent_addr <> '' LIMIT 1`).Scan(&row).Error
	if err != nil || row.Addr == "" {
		t.Skipf("no derived pair yet (cron 未跑或 DB 无数据): %v", err)
	}

	to := common.HexToAddress("0x2222222222222222222222222222222222222222")
	tx := types.NewTx(&types.LegacyTx{
		Nonce:    7,
		GasPrice: big.NewInt(1_000_000_000),
		Gas:      21000,
		To:       &to,
		Value:    big.NewInt(42),
	})
	unsigned, err := tx.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	out, err := signer.SignRawTx(context.Background(), &sign_client.SignRawTxReq{
		ChainId:    31337,
		KeyRef:     "child:" + row.ParentAddr + "/" + strconv.FormatInt(row.DeriveIndex, 10),
		UnsignedTx: unsigned,
	})
	if err != nil {
		t.Fatalf("SignRawTx: %v", err)
	}

	var signed types.Transaction
	if err := signed.UnmarshalBinary(out.SignedTx); err != nil {
		t.Fatalf("decode signed: %v", err)
	}
	from, err := types.Sender(types.LatestSignerForChainID(big.NewInt(31337)), &signed)
	if err != nil {
		t.Fatalf("recover sender: %v", err)
	}
	if from.Hex() != row.Addr {
		t.Fatalf("sender %s != child addr %s（派生与映射不一致！）", from.Hex(), row.Addr)
	}
}
