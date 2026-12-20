import { drizzle } from "drizzle-orm/node-postgres";
import { Pool } from "pg";
import * as schema from "./schema";

// 商户独立库（cpay_merchant_db）；连接串来自 .env.local，缺省给本地 trust 免密
const pool = new Pool({
  connectionString:
    process.env.MERCHANT_DB_DSN ??
    "postgres://postgres@127.0.0.1:5432/cpay_merchant_db",
});

export const db = drizzle(pool, { schema });
