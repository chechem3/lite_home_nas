#!/usr/bin/env bash
# 本地 e2e：启动真实后端 nasweb-local.exe（临时目录、独立端口），供 Playwright webServer 使用。
# 环境变量：
#   E2E_PORT      后端监听端口（默认 18080）
#   E2E_PASSWORD  登录密码（默认 e2e-local-password，需要和 playwright.config/helpers 一致）
# 收到 SIGTERM/SIGINT/退出时结束程序并清理临时目录。
set -euo pipefail

PORT="${E2E_PORT:-18080}"
PASSWORD="${E2E_PASSWORD:-e2e-local-password}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # webapp/e2e
WEBAPP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"                   # webapp/
EXE="$WEBAPP_DIR/dist/nasweb-local.exe"

if [ ! -f "$EXE" ]; then
  echo "[serve.sh] 找不到后端程序: $EXE（先运行 webapp/build.sh）" >&2
  exit 1
fi

# 前端是编译时嵌进程序的：前端产物比程序新，说明程序里嵌的还是旧前端
if [ "$WEBAPP_DIR/frontend/dist/index.html" -nt "$EXE" ]; then
  echo "[serve.sh] frontend/dist 比后端程序新，程序里嵌的还是旧前端。" >&2
  echo "           先运行 webapp/build.sh --go-only 重新编译。" >&2
  exit 1
fi

# 临时目录转成 Windows 风格绝对路径传给程序。回收站放在共享目录里面（root/.trash），
# 和板子上的摆法一样（硬盘的根目录是共享目录，回收站是它下面的 .trash）；程序启动时自己把它建出来
TMP="$(mktemp -d -t nasweb-e2e-XXXXXXXX)"
TMPWIN="$(cygpath -m "$TMP")"
mkdir -p "$TMP/root" "$TMP/data"

# E2E_NO_PASSWORD 设了（任意非空值）就是不设密码的运行方式，用来测“打开就能用”
if [ -n "${E2E_NO_PASSWORD:-}" ]; then
  HASH=""
else
  HASH="$(printf '%s\n' "$PASSWORD" | "$EXE" hash | tr -d '\r\n')"
  if [ -z "$HASH" ]; then
    echo "[serve.sh] 计算密码哈希失败" >&2
    exit 1
  fi
fi

CONFIG="$TMP/config.json"
printf '{"root":"%s/root","trash":"%s/root/.trash","data_dir":"%s/data","http_addr":"127.0.0.1:%s","username":"cat","password_hash":"%s"}' \
  "$TMPWIN" "$TMPWIN" "$TMPWIN" "$PORT" "$HASH" > "$CONFIG"

PID=""
cleanup() {
  if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    # 兜底：Windows 进程树强杀
    taskkill //F //T //PID "$PID" >/dev/null 2>&1 || true
  fi
  rm -rf "$TMP" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

echo "[serve.sh] 后端启动中: http://127.0.0.1:$PORT  (数据目录: $TMPWIN)"
"$EXE" -config "$TMPWIN/config.json" > "$TMP/server.log" 2>&1 &
PID=$!

# 等健康检查通过（最长 30 秒）
for i in $(seq 1 60); do
  if curl -sf "http://127.0.0.1:$PORT/api/health" 2>/dev/null | grep -q '"ok":true'; then
    echo "[serve.sh] 健康检查通过 (pid=$PID)"
    break
  fi
  if ! kill -0 "$PID" 2>/dev/null; then
    echo "[serve.sh] 后端进程退出，日志如下:" >&2
    cat "$TMP/server.log" >&2 || true
    exit 1
  fi
  sleep 0.5
  if [ "$i" = "60" ]; then
    echo "[serve.sh] 等待健康检查超时" >&2
    exit 1
  fi
done

# 前台保活，直到 Playwright 发送终止信号
wait "$PID"
