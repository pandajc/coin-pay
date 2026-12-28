// gorm gen 生成器：从本机 PostgreSQL cpay_db 读取表结构，生成 DAO 到 common/dao。
// 运行：go run ./deploy/gen   （依赖本机 pg trust 免密；schema 变更后重跑即可，生成物不手改）
package main

import (
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gen"
	"gorm.io/gorm"
)

func main() {
	// 本机开发库（trust 免密，见 td_v3.md §5；表由 deploy/sql 脚本维护）
	dsn := "host=127.0.0.1 port=5432 user=postgres dbname=cpay_db sslmode=disable TimeZone=Asia/Shanghai"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("connect cpay_db: %v", err)
	}

	g := gen.NewGenerator(gen.Config{
		OutPath:      "common/dao/query", // 生成 query 链式 DAO
		ModelPkgPath: "common/dao/model", // 生成表结构体
		FieldNullable: true,              // 可空列生成指针字段（time.Time/string 零值不可入 PG）
	})

	g.UseDB(db)

	// 金额列 NUMERIC → string（避免 float 精度丢失，与 proto 金额字符串口径一致）
	g.WithDataTypeMap(map[string]func(columnType gorm.ColumnType) (dataType string){
		"numeric": func(columnType gorm.ColumnType) (dataType string) {
			return "string"
		},
	})

	// 显式列出表（不随无关表漂移）
	tables := []string{
		"merchant_tab",
		"payments_tab",
		"addr_parent_tab",
		"address_pool_tab",
		"tx_receipt_tab",
		"callback_log_tab",
		"fuel_task_tab",
		"sweep_task_tab",
		"vault_task_tab",
		"ledger_account_tab",
		"ledger_entry_tab",
		"settlement_batch_tab",
		"payout_task_tab",
		"sweep_tx_tab",
		"chain_checkpoint_tab",
		"token_meta_tab",
		"refund_tab",
		"reconcile_result_tab",
	}
	models := make([]interface{}, 0, len(tables))
	for _, t := range tables {
		models = append(models, g.GenerateModel(t))
	}
	g.ApplyBasic(models...)
	g.Execute()

	log.Println("gorm gen done -> common/dao/{model,query}")
}
