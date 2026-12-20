# coin-pay 构建 / 启动 / 停止 / 测试 / DAO 生成
# 实现：deploy/start.sh；基础设施 pg/redis/kafka 自行保证在跑，本 Makefile 不碰 docker

.PHONY: build start stop gen e2e

build: ## 编译 7 个 Go 服务到 bin/
	bash deploy/start.sh build

start: ## 一键启动（kill 端口占用 → build → 拉起全部；不含 gen）
	bash deploy/start.sh start

stop: ## 一键停止全部服务（Go 服务 + 收银台 + 商城 + worker 孤儿）
	bash deploy/start.sh stop

gen: ## 重新生成 gorm DAO（schema 变更后手动执行；start 不会跑它）
	go run ./deploy/gen

e2e: ## 下单主流程集成测试（需服务已启动，未启动的用例自动跳过）
	go test ./deploy/e2e/ -v -count=1
