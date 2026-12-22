package svc

// ServiceContext 全局资源：仅 Config / DB / Redis。
// 其余依赖（RPC 客户端、Query/Repos、鉴权中间件、SecretBox）在 internal/deps，由 logic 结构体注入。
import (
	"coin-pay/service/api_svr/internal/config"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config config.Config
	DB     *gorm.DB
	Rds    *redis.Redis // nonce 防重放
}

// NewServiceContext 参与 kessoku 注入（internal/di）
func NewServiceContext(c config.Config, db *gorm.DB, rds *redis.Redis) (*ServiceContext, error) {
	return &ServiceContext{Config: c, DB: db, Rds: rds}, nil
}
