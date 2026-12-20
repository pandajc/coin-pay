package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf

	// LevelDB 私钥库目录（.gitignore；容器化时挂独立卷）
	DataDir string `json:",default=.data/sign_svr"`
	// AES-256-GCM 加密 key 源（任意高熵字符串，SHA256 后做 key）。
	// 本地演示默认值仅用于开发，生产必须从 KMS/环境变量注入且与历史值一致
	//（换 key 等于换不了旧密钥库）。
	SecretEncKey string `json:",optional"`
}
