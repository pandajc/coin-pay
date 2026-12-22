package svc

// ServiceContext 全局资源（Config/DB）；Broker/HTTPClient/Query 经 internal/deps 注入 deliver。
import (
	"coin-pay/service/callback_svr/internal/config"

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
