import { bigint, integer, numeric, pgTable, text, timestamp, varchar } from "drizzle-orm/pg-core";

// 对应 cpay_merchant_db.merchant_order_tab（td_v3 §5.12）
export const merchantOrderTab = pgTable("merchant_order_tab", {
  id: bigint("id", { mode: "number" }).primaryKey().generatedAlwaysAsIdentity(),
  orderNo: varchar("order_no", { length: 64 }).notNull(),
  productId: bigint("product_id", { mode: "number" }).notNull().default(0),
  productTitle: varchar("product_title", { length: 128 }).notNull().default(""),
  amount: numeric("amount", { precision: 36, scale: 18 }).notNull().default("0"),
  payId: varchar("pay_id", { length: 64 }),
  expireAt: timestamp("expire_at", { withTimezone: true }), // 支付单过期时间（网关带回）
  payStatus: varchar("pay_status", { length: 20 }).notNull().default("CREATED"),
  orderStatus: varchar("order_status", { length: 16 }).notNull().default("CREATED"),
  lastCallback: text("last_callback").notNull().default(""),
  createdAt: timestamp("created_at", { withTimezone: true }).notNull().defaultNow(),
  updatedAt: timestamp("updated_at", { withTimezone: true }).notNull().defaultNow(),
});

// 对应 cpay_merchant_db.product_tab（演示商品）
export const productTab = pgTable("product_tab", {
  id: bigint("id", { mode: "number" }).primaryKey().generatedAlwaysAsIdentity(),
  title: varchar("title", { length: 128 }).notNull().default(""),
  price: numeric("price", { precision: 36, scale: 18 }).notNull().default("0"),
  stock: integer("stock").notNull().default(0),
  status: integer("status").notNull().default(1),
  createdAt: timestamp("created_at", { withTimezone: true }).notNull().defaultNow(),
  updatedAt: timestamp("updated_at", { withTimezone: true }).notNull().defaultNow(),
});

export type MerchantOrder = typeof merchantOrderTab.$inferSelect;
export type Product = typeof productTab.$inferSelect;
