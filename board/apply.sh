#!/usr/bin/env bash
# 电脑端入口：把仓库的当前提交同步到板子，并在板子上执行一个部署脚本。
#
# 用法（在仓库的任何位置都可以执行）：
#   board/apply.sh samba       部署文件共享（第一次会在板子上装 git、建好仓库副本）
#   board/apply.sh uninstall   回滚文件共享
#
# 板子的地址和密码放在 board/board.env（不进 git），照 board.env.example 填写。
# 只有已经提交的内容会被部署，没提交的改动不会上板。
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
step=${1:-}

case "$step" in
  samba) script_name=10-samba.sh ;;
  uninstall) script_name=uninstall.sh ;;
  *)
    echo '用法：board/apply.sh <samba|uninstall>' >&2
    exit 2
    ;;
esac

env_file=$root/board/board.env
if [ ! -f "$env_file" ]; then
  echo "缺少 $env_file：请照 board/board.env.example 填写。" >&2
  exit 1
fi
# shellcheck source=board.env
. "$env_file"
: "${BOARD_HOST:?board.env 里缺少 BOARD_HOST}" "${BOARD_USER:?board.env 里缺少 BOARD_USER}"
if [ "$step" = samba ]; then
  : "${SMB_USER:?board.env 里缺少 SMB_USER}" "${SMB_PASSWORD:?board.env 里缺少 SMB_PASSWORD}"
fi

# 板子上的两份仓库副本，都在 BOARD_USER 的家目录下
bare=lubancat-nas.git
work=lubancat-nas

board_ssh() { ssh -o ConnectTimeout=10 "$BOARD_USER@$BOARD_HOST" "$@"; }

# 板子上没有 git 和裸仓库时先建好
ensure_repo() {
  board_ssh 'bash -s' <<REMOTE
set -euo pipefail
if ! command -v git >/dev/null 2>&1; then
  echo '==> 在板子上安装 git'
  sudo -n apt-get update -qq
  sudo -n env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq git
fi
if [ ! -d "\$HOME/$bare" ]; then
  echo "==> 在板子上建立裸仓库 ~/$bare"
  git init --bare --quiet "\$HOME/$bare"
fi
REMOTE
}

# 把当前提交推到板子的裸仓库，再让板子的工作副本快进到同一提交
sync_repo() {
  local head url
  head=$(git -C "$root" rev-parse HEAD)
  url="$BOARD_USER@$BOARD_HOST:$bare"

  # 板子的裸仓库登记为远端 board，地址跟着 board.env 走
  if git -C "$root" remote get-url board >/dev/null 2>&1; then
    git -C "$root" remote set-url board "$url"
  else
    git -C "$root" remote add board "$url"
  fi

  # 两边历史对不上时推送会被拒绝，不强行覆盖
  if ! git -C "$root" push --quiet board HEAD:refs/heads/master; then
    echo '推送到板子失败。如果是板子上的仓库副本和电脑的历史对不上（例如板子重刷过，或电脑上改写过历史），' >&2
    echo '可以在板子上删掉 ~/lubancat-nas.git 和 ~/lubancat-nas，然后重跑。' >&2
    exit 1
  fi

  # 板子的工作副本有未提交的改动时快进会失败，不覆盖
  board_ssh "bash -s -- $head" <<REMOTE
set -euo pipefail
cd "\$HOME"
if [ -d $work/.git ]; then
  git -C $work pull --ff-only --quiet origin master
else
  echo "==> 在板子上建立工作副本 ~/$work"
  git clone --quiet ./$bare ./$work
fi
actual=\$(git -C $work rev-parse HEAD)
if [ "\$actual" != "\$1" ]; then
  echo "板子上的工作副本没有更新到预期提交（现在是 \$actual）" >&2
  exit 1
fi
REMOTE
}

run_step() {
  local script="\$HOME/$work/board/$script_name"
  echo "==> 在板子上执行 board/$script_name"
  if [ "$step" = samba ]; then
    # 共享账号和密码经标准输入送进板端脚本：不落到板子的文件里，也不出现在命令行里
    printf 'SMB_USER=%q\nSMB_PASSWORD=%q\n' "$SMB_USER" "$SMB_PASSWORD" \
      | board_ssh "sudo -n bash \"$script\""
  else
    board_ssh "sudo -n bash \"$script\"" < /dev/null
  fi
}

ensure_repo
sync_repo
run_step
echo "==> $step 执行完毕。验收方法见 board/README.md。"
