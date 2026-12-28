import { listTokens } from "@/lib/gateway";

// GET /api/tokens：网关代币元数据列表代理（公开接口无需 HMAC；下单页选币下拉）。
// 失败返回空列表 + 502——前端下拉缺省为空时走服务端 TOKEN_ADDR 默认值，不阻塞下单。
export async function GET() {
  try {
    const tokens = await listTokens();
    return Response.json({ tokens });
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    return Response.json(
      { error: `gateway unavailable: ${msg}`, tokens: [] },
      { status: 502 },
    );
  }
}
