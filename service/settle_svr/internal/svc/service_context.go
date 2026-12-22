package svc

// ServiceContext 全局资源：仅 Config / DB。
// Query/Repos 与业务依赖（Signer/Broker/Deriver/Chain 等）经 internal/deps 注入；装配在 internal/di。
import (
	"coin-pay/service/settle_svr/internal/config"

	"gorm.io/gorm"
)

type ServiceContext struct {
	Config config.Config
	DB     *gorm.DB
}

// NewServiceContext 参与 kessoku 注入（internal/di）
func NewServiceContext(c config.Config, db *gorm.DB) (*ServiceContext, error) {
	return &ServiceContext{Config: c, DB: db}, nil
}
