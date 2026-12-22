package di

// providers：sign_svr 全局资源构造（原 svc providers 迁入）
import (
	"encoding/hex"
	"strings"

	"coin-pay/service/sign_svr/internal/config"
	"coin-pay/service/sign_svr/internal/keystore"
	"coin-pay/service/sign_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

const devSecretEncKey = "dev-only-secret-enc-key-change-me"

func NewKeystore(c config.Config) *keystore.Store {
	secret := c.SecretEncKey
	if secret == "" {
		secret = devSecretEncKey
		logx.Errorf("[sign_svr] SecretEncKey 未配置，使用开发默认值（仅限本地！生产请从 KMS 注入）")
	}
	keys, err := keystore.Open(c.DataDir, secret)
	if err != nil {
		logx.Must(err)
	}
	logx.Infof("[sign_svr] keystore ready: %s", c.DataDir)

	// 平台钱包引导（WalletImports 可注入本地 anvil 预置私钥）
	for _, ref := range []string{"sweep", "fee", "cold"} {
		var imported []byte
		if hx, ok := c.WalletImports[ref]; ok {
			b, dErr := hex.DecodeString(strings.TrimPrefix(hx, "0x"))
			if dErr != nil {
				logx.Must(dErr)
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
