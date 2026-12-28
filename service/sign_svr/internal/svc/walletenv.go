package svc

// 平台钱包导入私钥的环境变量口径（.env 已由 main.go 加载）：
// SIGN_WALLET_IMPORT_<REF>（ref ∈ sweep/fee/cold/refund/operator）。
// 私钥不入 git 跟踪的 yaml；生产走 KMS 注入环境变量或留空随机生成（见 .env.example）
import (
	"os"
	"strings"
)

// WalletImportHex 取指定平台钱包的导入私钥（hex，可带 0x 前缀；未配置返回空串）
func WalletImportHex(ref string) string {
	return os.Getenv("SIGN_WALLET_IMPORT_" + strings.ToUpper(ref))
}
