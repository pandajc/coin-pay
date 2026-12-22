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

	// 平台钱包私钥导入（ref → hex 私钥）：本地演示用 anvil 预置地址
	//（fee/operator=anvil key0，全局 gas 出资方）；未导入的 ref 启动时随机生成。
	// 生产禁止配置私钥，一律走 KMS/随机生成。
	WalletImports map[string]string `json:",optional"`

	// 单种子派生地址上限：父地址索引达阈值自动生成新种子并切换（td_v3 §6.2）
	SeedMaxAddresses int64 `json:",default=1000"`
}
