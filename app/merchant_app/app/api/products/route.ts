import { asc, eq } from "drizzle-orm";
import { db } from "@/lib/db";
import { productTab } from "@/lib/schema";

// GET /api/products 商品列表
export async function GET() {
  const rows = await db
    .select()
    .from(productTab)
    .where(eq(productTab.status, 1))
    .orderBy(asc(productTab.id));
  return Response.json(rows);
}
