#!/usr/bin/env bash
# coin-pay build & start 实现（入口见根目录 Makefile）
# 行为：端口占用先 kill 再启动；日志在 logs/，pid 在 .pids/，二进制在 bin/
# 前置：本机 PostgreSQL(5432)/Redis(6379)/Kafka(9092) 自行保证在跑；本脚本不碰 docker
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
LOG_DIR="$ROOT/logs"
PID_DIR="$ROOT/.pids"
BIN_DIR="$ROOT/bin"
mkdir -p "$LOG_DIR" "$PID_DIR" "$BIN_DIR"

# 服务:端口
GO_SVRS=(api_svr:8081 order_svr:8082 wallet_svr:8083 sign_svr:8084 chain_svr:8085 callback_svr:8086 settle_svr:8087)
FRONTEND_PORT=8088
MERCHANT_PORT=8089
ALL_PORTS=(8081 8082 8083 8084 8085 8086 8087 8088 8089)

port_pid() { ss -tlnp 2>/dev/null | grep ":$1 " | grep -oP 'pid=\K[0-9]+' | sort -u | tr '\n' ' ' || true; }

kill_port() {
  local pids
  pids=$(port_pid "$1")
  if [ -n "$pids" ]; then
    for p in $pids; do kill -9 "$p" 2>/dev/null || true; done
  fi
}

is_up() { ss -tln 2>/dev/null | grep -q ":$1 "; }

wait_up() { # $1=port $2=超时秒
  local i=0
  until is_up "$1"; do
    sleep 1; i=$((i + 1))
    [ "$i" -ge "$2" ] && return 1
  done
  return 0
}

do_build() {
  echo "==> go build 7 个服务 -> bin/"
  for entry in "${GO_SVRS[@]}"; do
    local s="${entry%%:*}"
    go build -o "$BIN_DIR/$s" "./service/$s"
  done
}

start_go() { # $1=name $2=port（配置一律绝对路径，彻底不依赖 cwd）
  local name="$1" port="$2" attempt conf
  conf="$ROOT/service/$name/etc/$name.yaml"
  for attempt in 1 2; do
    kill_port "$port"
    if [ -f "$conf" ]; then
      echo "[spawn] $(date +%H:%M:%S) cwd=$PWD cmd=$BIN_DIR/$name -f $conf" >>"$LOG_DIR/$name.log"
      setsid nohup "$BIN_DIR/$name" -f "$conf" >>"$LOG_DIR/$name.log" 2>&1 &
      echo $! >"$PID_DIR/$name.pid"
    else
      setsid nohup "$BIN_DIR/$name" >>"$LOG_DIR/$name.log" 2>&1 &
      echo $! >"$PID_DIR/$name.pid"
    fi
    if [ -f "$conf" ] && wait_up "$port" 5; then
      return 0
    fi
    # 无配置的 worker（不监听端口）直接返回；有配置的失败重试一次
    if [ ! -f "$conf" ]; then
      return 0
    fi
    echo "    $name :$port 第 $attempt 次启动未就绪，重试..."
    sleep 1
  done
}

cmd_start() {
  # 1. 按服务名清理旧进程（不以宽泛 pattern 误杀），端口占用兜底 kill
  for entry in "${GO_SVRS[@]}"; do
    local name="${entry%%:*}"
    pkill -9 -f "$BIN_DIR/$name" 2>/dev/null || true
  done
  for p in "${ALL_PORTS[@]}"; do kill_port "$p"; done

  # 2. 编译
  do_build

  # 3. Go 服务（逐个启动并等端口就绪，失败自动重试一次）
  for entry in "${GO_SVRS[@]}"; do
    start_go "${entry%%:*}" "${entry##*:}"
  done

  # 4. 前端
  echo "==> frontend_svr (python3 静态托管 :$FRONTEND_PORT)"
  setsid nohup python3 -m http.server "$FRONTEND_PORT" --directory "$ROOT/app/frontend_svr" \
    >>"$LOG_DIR/frontend_svr.log" 2>&1 &
  echo $! >"$PID_DIR/frontend_svr.pid"

  echo "==> merchant_app (next dev :$MERCHANT_PORT)"
  ( cd app/merchant_app && setsid nohup npm run dev >>"$LOG_DIR/merchant_app.log" 2>&1 & echo $! >"$PID_DIR/merchant_app.pid" )

  # 5. 等待端口就绪（chain/callback 是无端口 worker，跳过）
  echo "==> 等待端口就绪..."
  local fail=0
  local wait_ports=(8081 8082 8083 8084 8087 8088 8089)
  for port in "${wait_ports[@]}"; do
    wait_up "$port" 20 || { echo "    ✗ :$port 未就绪（logs/）"; fail=1; }
  done

  echo
  echo "入口: 商城 http://localhost:8089 | 收银台 http://localhost:8088 | 网关 http://localhost:8081"
  echo "日志: logs/<name>.log | 再跑一次 make start 即可安全重启（端口占用自动 kill）"
  [ "$fail" = "0" ] || exit 1
}

cmd_stop() {
  echo "==> 停止全部服务"
  # 1. pid 文件里的进程组（setsid 会话，连带子进程）
  for f in "$PID_DIR"/*.pid; do
    [ -f "$f" ] || continue
    local pid
    pid=$(cat "$f")
    kill -9 "-$pid" 2>/dev/null || kill -9 "$pid" 2>/dev/null || true
  done
  # 2. 兜底：按服务名逐个清理（worker 无端口，必须按名）+ 前端进程
  for entry in "${GO_SVRS[@]}"; do
    local name="${entry%%:*}"
    pkill -9 -f "$BIN_DIR/$name" 2>/dev/null || true
  done
  pkill -9 -f "app/frontend_svr" 2>/dev/null || true
  pkill -9 -f "merchant_app/node_modules" 2>/dev/null || true
  echo "    已停止。日志保留在 logs/"
}

case "${1:-start}" in
  start) cmd_start ;;
  stop) cmd_stop ;;
  build) do_build ;;
  *) echo "用法: $0 [start|stop|build]"; exit 1 ;;
esac
