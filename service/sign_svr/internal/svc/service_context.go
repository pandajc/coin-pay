package svc

// 依赖 providers：注入关系见 wire.go（kessoku 编译期 DI）
import (
	"encoding/hex"
	"strings"

	"coin-pay/service/sign_svr/internal/config"
	"coin-pay/service/sign_svr/internal/keystore"

	"github.com/zeromicro/go-zero/core/logx"
)

func strip0x(s string) string { return strings.TrimPrefix(s, "0x") }

const devSecretEncKey = "dev-only-secret-enc-key-change-me" // 本地演示默认；生产必须显式配置

type ServiceContext struct {
	Config config.Config
	Keys   *keystore.Store // LevelDB 私钥库（.data/sign_svr/，AES-256-GCM）
}

// NewKeystore 私钥库 provider：失败即启动失败（私钥库打不开没有继续运行的意义）
func NewKeystore(c config.Config) *keystore.Store {
	secret := c.SecretEncKey
	if secret == "" {
		secret = devSecretEncKey
		logx.Errorf("[sign_svr] SecretEncKey 未配置，使用开发默认值（仅限本地！生产请从 KMS 注入）")
	}
	keys, err := keystore.Open(c.DataDir, secret)
	if err != nil {
		logx.Must(err) // keystore 打不开直接终止
	}
	logx.Infof("[sign_svr] keystore ready: %s", c.DataDir)

	// 平台钱包引导（sweep=归集钱包 fee=手续费钱包 cold=冷钱包；operator 预留）
	// WalletImports 可注入本地 anvil 预置私钥（fee=key0 全局 gas 出资方）
	for _, ref := range []string{"sweep", "fee", "cold"} {
		var imported []byte
		if hx, ok := c.WalletImports[ref]; ok {
			b, dErr := hex.DecodeString(strip0x(hx))
			if dErr != nil {
				logx.Must(dErr) // 私钥导入格式错误，启动终止
			}
			imported = b
		}
		rec, err := keys.EnsureWallet(ref, imported)
		if err != nil {
			logx.Must(err) // 平台钱包引导失败直接终止
		}
		logx.Infof("[sign_svr] platform wallet:%s = %s", ref, rec.Addr)
	}
	return keys
}

func assembleServiceContext(c config.Config, keys *keystore.Store) *ServiceContext {
	return &ServiceContext{Config: c, Keys: keys}
}
