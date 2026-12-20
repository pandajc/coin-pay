package svc

// 依赖 providers：注入关系见 wire.go（kessoku 编译期 DI）
import (
	"coin-pay/service/sign_svr/internal/config"
	"coin-pay/service/sign_svr/internal/keystore"

	"github.com/zeromicro/go-zero/core/logx"
)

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
	return keys
}

func assembleServiceContext(c config.Config, keys *keystore.Store) *ServiceContext {
	return &ServiceContext{Config: c, Keys: keys}
}
