#!/usr/bin/env bash
# 构建 Web 应用：图标 → 前端 → 测试 → 编译。
#
#   webapp/build.sh               完整构建：前端构建、全部测试、编译电脑本机版和板子的 arm64 版
#   webapp/build.sh --skip-tests  不跑测试（反复部署调试时用）
#   webapp/build.sh --go-only     不重新构建前端（前端没改、internal/web/dist 已是最新时用）
#
# 产物在 webapp/dist/：
#   nasweb-linux-arm64        放到板子上的可执行文件（内嵌前端），board/apply.sh webapp 会用它
#   nasweb-linux-arm64.sha256 它的校验值
#   nasweb-local(.exe)         电脑本机能跑的版本，用来在本机做端到端测试
set -euo pipefail
cd "$(dirname "$0")"

run_tests=1
build_frontend=1
for arg in "$@"; do
  case "$arg" in
    --skip-tests) run_tests=0 ;;
    --go-only) build_frontend=0 ;;
    *) echo "用法：webapp/build.sh [--skip-tests] [--go-only]" >&2; exit 2 ;;
  esac
done

# Go：优先用 PATH 里的；没有就找用户目录下解压的那份（不改系统设置）
if ! command -v go >/dev/null 2>&1; then
  for d in "${LOCALAPPDATA:-}/Programs/Go" "${USERPROFILE:-}/go" "${HOME:-}/go" /c/Go "/c/Program Files/Go"; do
    bin_dir="$(cygpath -u "$d" 2>/dev/null || echo "$d")/bin"
    if [ -n "$d" ] && [ -x "$bin_dir/go.exe" ]; then
      export PATH="$bin_dir:$PATH"
      break
    fi
  done
fi
command -v go >/dev/null 2>&1 || { echo '找不到 go。请先安装 Go，或把它解压到用户目录下的 Programs/Go。' >&2; exit 1; }
command -v npm >/dev/null 2>&1 || { echo '找不到 npm。前端构建需要 Node.js。' >&2; exit 1; }

version="$(git rev-parse --short HEAD 2>/dev/null || echo nogit)"
if [ -n "$(git status --porcelain -- . 2>/dev/null)" ]; then
  version="$version.dirty"
fi
version="$version.$(date +%Y%m%d%H%M)"
mkdir -p dist

echo '==> 生成图标'
go run icons/gen.go -out frontend/public/icons

if [ "$build_frontend" = 1 ]; then
  echo '==> 构建前端'
  (
    cd frontend
    [ -d node_modules ] || npm ci --no-audit --no-fund
    npm run build
  )
  # 构建产物放进 internal/web/dist，编译时嵌进可执行文件。
  # .keep 是进 git 的占位文件（让这个目录在仓库里存在），清旧产物时把它留下
  mkdir -p internal/web/dist
  find internal/web/dist -mindepth 1 -maxdepth 1 ! -name .keep -exec rm -rf {} +
  cp -r frontend/dist/. internal/web/dist/
  grep -q '__NASWEB_BUILD__' internal/web/dist/sw.js && { echo 'sw.js 里的构建版本没有被替换：检查 frontend/scripts/version-sw.mjs。' >&2; exit 1; }
fi
[ -f internal/web/dist/index.html ] || { echo 'internal/web/dist 里没有前端产物：去掉 --go-only 重新构建。' >&2; exit 1; }

if [ "$run_tests" = 1 ]; then
  echo '==> 后端测试（go vet、go test）'
  gofmt -l cmd internal icons | (! grep .) || { echo '有文件没有用 gofmt 格式化。' >&2; exit 1; }
  go vet ./...
  go test ./...
  echo '==> 按板子的系统检查一遍（linux/arm64）'
  GOOS=linux GOARCH=arm64 go vet ./...
  if [ "$build_frontend" = 1 ]; then
    echo '==> 前端测试'
    (cd frontend && npm run test && npm run typecheck)
  fi
fi

echo "==> 编译（版本 $version）"
ldflags="-s -w -X main.version=$version"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$ldflags" -o dist/nasweb-linux-arm64 ./cmd/nasweb
sha256sum dist/nasweb-linux-arm64 | awk '{print $1}' > dist/nasweb-linux-arm64.sha256
ext=
[ "$(go env GOEXE)" = ".exe" ] && ext=.exe
CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags" -o "dist/nasweb-local$ext" ./cmd/nasweb

echo "==> 完成"
ls -la dist | awk 'NR>1 && $9 != "" {printf "    %s  %s 字节\n", $9, $5}'
