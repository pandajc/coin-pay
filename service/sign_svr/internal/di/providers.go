package di

// providers：sign_svr 全局资源构造（kessoku 装配，见 wire.go）。
// 私钥库 KEK 与平台钱包导入私钥一律走 .env / 环境变量（main.go 已加载），
// 不入 git 跟踪的 yaml——私钥明文进配置文件等于进仓库
import (
	"encoding/hex"
	"fmt"
	"strings"

	"coin-pay/service/sign_svr/internal/config"
	"coin-pay/service/sign_svr/internal/keystore"
	"coin-pay/service/sign_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

func NewKeystore(c config.Config) *keystore.Store {
	if c.SecretEncKey == "" {
		// 无兜底：KEK 缺失=启动失败（本地在 service/sign_svr/.env 设 SIGN_SECRET_ENC_KEY）
		logx.Must(fmt.Errorf("SecretEncKey 未配置：在 .env 设 SIGN_SECRET_ENC_KEY（与首次加密密钥库的值一致，否则打不开旧库）"))
	}
	keys, err := keystore.Open(c.DataDir, c.SecretEncKey)
	if err != nil {
		logx.Must(err)
	}
	logx.Infof("[sign_svr] keystore ready: %s", c.DataDir)

	// 平台钱包引导（SIGN_WALLET_IMPORT_<REF> 注入本地 anvil 预置私钥；未导入随机生成）：
	// sweep=归集 fee=手续费 cold=冷 refund=退款出金（扫链按 from 识别）；operator 预留
	for _, ref := range []string{"sweep", "fee", "cold", "refund"} {
		var imported []byte
		if hx := svc.WalletImportHex(ref); hx != "" {
			b, dErr := hex.DecodeString(strings.TrimPrefix(hx, "0x"))
			if dErr != nil {
				logx.Must(dErr) // 私钥导入格式错误，启动终止
			}
			imported = b
		}
		rec, err := keys.EnsureWallet(ref, imported)
		if err != nil {
			logx.Must(err)
		}
		logx.Infof("[sign_svr] platform wallet:%s = %s", ref, rec.Addr)
	}
	return keys
}

func assembleServiceContext(c config.Config, keys *keystore.Store) *svc.ServiceContext {
	return &svc.ServiceContext{Config: c, Keys: keys}
}
