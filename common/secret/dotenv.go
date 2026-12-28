// dotenv 极简 .env 加载（go-zero conf 不读 .env；引入 godotenv 依赖不值得，30 行搞定）。
//
// 约定（td_v3）：私钥/密钥类敏感配置一律不入 git 跟踪的 yaml，走 .env（gitignore）或生产环境变量：
//   - sign_svr：SIGN_WALLET_IMPORT_<REF>（平台钱包导入私钥）、SIGN_SECRET_ENC_KEY（私钥库 KEK）
//   - api_svr / callback_svr：SECRET_ENC_KEY（api_secret KEK，env 覆盖 yaml dev 默认值）
//   - contracts：DEPLOYER_PRIVATE_KEY（forge 自动读 contracts/.env）
//
// 解析规则：KEY=VALUE 逐行；# 注释与空行跳过；值可带单/双引号（成对剥除）；
// 已存在的环境变量不覆盖（真实环境变量优先于文件，KMS 注入安全）。
package secret

import (
	"bufio"
	"os"
	"strings"
)

// LoadDotEnv 依次加载各路径；文件不存在静默跳过（无 .env 的环境直接用进程环境变量）
func LoadDotEnv(paths ...string) {
	for _, p := range paths {
		loadOne(p)
	}
}

func loadOne(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // 无该文件 = 正常（.env 可选）
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if k == "" {
			continue
		}
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}
