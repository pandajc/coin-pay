package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf

	// LevelDB 私钥库目录（.gitignore；容器化时挂独立卷）
	DataDir string `json:",default=.data/sign_svr"`
	// AES-256-GCM 加密 key 源（任意高熵字符串，SHA256 后做 key）。
	// **不入 yaml**（yaml 随 git 提交=明文入库）：本地走 .env SIGN_SECRET_ENC_KEY，
	// 生产走 KMS/环境变量注入且与历史值一致（换 key 等于打不开旧密钥库）。
	SecretEncKey string `json:",optional"`

	// 单种子派生地址上限：父地址索引达阈值自动生成新种子并切换（td_v3 §6.2）
	SeedMaxAddresses int64 `json:",default=1000"`
}
