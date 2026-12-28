package svc

// ServiceContext 全局资源（kessoku 注入，provider 在 internal/di/providers.go）：
// 仅 Config / Keys；私钥库 KEK 与平台钱包导入私钥见 walletenv.go（.env / 环境变量注入，不入 yaml）
import (
	"coin-pay/service/sign_svr/internal/config"
	"coin-pay/service/sign_svr/internal/keystore"
)

type ServiceContext struct {
	Config config.Config
	Keys   *keystore.Store // LevelDB 私钥库（.data/sign_svr/，AES-256-GCM）
}
