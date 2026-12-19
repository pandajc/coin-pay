#!/usr/bin/env bash
# admin 冒烟测试：新增商家（调用 api-svr admin 接口，生成商户号/api_key/api_secret）
#
# 用法:
#   ADMIN_API_KEY=your_admin_key BASE=http://127.0.0.1:8081 \
#     ./deploy/test/admin_register_merchant.sh [商家名称] [回调地址] [费率]
#
# 注意: api_secret 明文仅本次响应返回一次，请立即保存。
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8081}"
KEY="${ADMIN_API_KEY:?需要环境变量 ADMIN_API_KEY}"
NAME="${1:-demo-shop}"
CALLBACK_URL="${2:-http://localhost:8089/api/callback}"
FEE_RATE="${3:-0.005000}"

BODY=$(printf '{"name":"%s","callback_url":"%s","fee_rate":"%s","payout_addr":"0x1111111111111111111111111111111111111111","risk_level":1}' \
  "$NAME" "$CALLBACK_URL" "$FEE_RATE")

echo "==> POST $BASE/api/v1/admin/merchants"
RESP=$(curl -sS -X POST "$BASE/api/v1/admin/merchants" \
  -H "X-Admin-Key: $KEY" \
  -H "Content-Type: application/json" \
  -d "$BODY")

echo "$RESP"

# 若本机有 jq，提取关键字段并提示
if command -v jq >/dev/null 2>&1; then
  echo "==> 提取结果"
  echo "$RESP" | jq -r '.data | "merchant_code=\(.merchant_code)\napi_key=\(.api_key)\napi_secret=(仅本次返回，已在上文输出中)"'
  echo "==> 请将 api_key / api_secret 写入 merchant-app 的 .env.local（参考 .env.example）"
fi
