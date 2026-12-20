#!/usr/bin/env bash
# 电脑端入口：把仓库的当前提交同步到板子，再在板子上执行一个部署步骤。
#
# 用法（在仓库的任何位置都可以执行）：
#   board/apply.sh samba       部署文件共享（第一次会在板子上装 git、建好仓库副本）
#   board/apply.sh disk        把 USB 硬盘挂载到 /srv/nas/disk（board.env 里填了 DISK_UUID 才能用）
#   board/apply.sh webapp      部署 Web 应用（先运行 webapp/build.sh 编译出板子上用的程序）
#   board/apply.sh net-100m    网口限速：让板子的网口只协商到 100Mbps（这块板子用千兆会丢包）
#   board/apply.sh net-auto    取消网口限速，恢复千兆自适应
#   board/apply.sh uninstall   回滚：先停用 Web 应用，再回滚文件共享和硬盘挂载
#
# 板子的地址和密码放在 board/board.env（不进 git），照 board.env.example 填写。
# 只有已经提交的内容会被部署，没提交的改动不会上板。
# Web 应用的可执行文件是编译出来的，不进 git，部署时用 scp 传到板子。
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
step=${1:-}
script_args=

case "$step" in
  samba) script_name=10-samba.sh ;;
  disk) script_name=25-disk.sh ;;
  webapp) script_name=30-webapp.sh ;;
  net-100m) script_name=20-link.sh script_args=limit ;;
  net-auto) script_name=20-link.sh script_args=auto ;;
  uninstall) script_name=uninstall.sh ;;
  *)
    echo '用法：board/apply.sh <samba|disk|webapp|net-100m|net-auto|uninstall>' >&2
    exit 2
    ;;
esac

env_file=$root/board/board.env
if [ ! -f "$env_file" ]; then
  echo "缺少 $env_file：请照 board.env.example 填写。" >&2
  exit 1
fi
# shellcheck source=board.env
. "$env_file"
: "${BOARD_HOST:?board.env 里缺少 BOARD_HOST}" "${BOARD_USER:?board.env 里缺少 BOARD_USER}"
case "$step" in
  samba|webapp)
    : "${SMB_USER:?board.env 里缺少 SMB_USER}" "${SMB_PASSWORD:?board.env 里缺少 SMB_PASSWORD}"
    ;;
  disk)
    : "${SMB_USER:?board.env 里缺少 SMB_USER}"
    : "${DISK_UUID:?board.env 里缺少 DISK_UUID（硬盘数据分区的 UUID，见 board.env.example）。}"
    ;;
esac

# 用不用硬盘：board.env 里填了 DISK_UUID，硬盘就挂在 /srv/nas/disk，文件共享和网页应用都用它的根目录；
# 没填就用板载存储上的 /srv/nas/share
if [ -n "${DISK_UUID:-}" ]; then
  share_dir=/srv/nas/disk
  trash_dir=$share_dir/.trash
  on_disk=1
else
  share_dir=/srv/nas/share
  trash_dir=/srv/nas/.trash
  on_disk=0
fi
# 网页应用的登录密码：board.env 里写了 WEB_PASSWORD 就用它（写成空就是不设密码），
# 没写就沿用共享密码：家里只用记一套
web_password=${WEB_PASSWORD-$SMB_PASSWORD}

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

# webapp 的可执行文件是电脑上交叉编译出来的，不在 git 里：用 scp 传到板子上 cat 的家目录
upload_binary() {
  local artifact="$root/webapp/dist/nasweb-linux-arm64"
  if [ ! -f "$artifact" ] || [ ! -f "$artifact.sha256" ]; then
    echo "缺少 $artifact：请先运行 webapp/build.sh。" >&2
    exit 1
  fi
  echo '==> 上传 webapp/dist/nasweb-linux-arm64 到板子'
  board_ssh 'mkdir -p "$HOME/nasweb-upload"'
  scp -q -o ConnectTimeout=10 "$artifact" "$BOARD_USER@$BOARD_HOST:nasweb-upload/nasweb.new"
}

run_step() {
  local script="\$HOME/$work/board/$script_name"
  echo "==> 在板子上执行 board/$script_name"
  case "$step" in
    samba)
      # 共享账号、密码和共享目录经标准输入送进板端脚本：密码不落到板子的文件里，也不出现在命令行里
      printf 'SMB_USER=%q\nSMB_PASSWORD=%q\nSHARE_DIR=%q\nSHARE_ON_DISK=%q\n' \
        "$SMB_USER" "$SMB_PASSWORD" "$share_dir" "$on_disk" \
        | board_ssh "sudo -n bash \"$script\""
      ;;
    disk)
      # 硬盘分区的 UUID 和共享账号（硬盘上的文件都算它的）经标准输入送入
      printf 'SMB_USER=%q\nDISK_UUID=%q\n' "$SMB_USER" "$DISK_UUID" \
        | board_ssh "sudo -n bash \"$script\""
      ;;
    webapp)
      # 登录密码、程序校验值、根目录和回收站目录同样经标准输入送入；程序文件的路径用参数给出
      printf 'WEB_USER=%q\nWEB_PASSWORD=%q\nNASWEB_SHA256=%q\nSHARE_DIR=%q\nTRASH_DIR=%q\nTRASH_ON_DISK=%q\n' \
        "$SMB_USER" "$web_password" "$(tr -d '\r\n' < "$root/webapp/dist/nasweb-linux-arm64.sha256")" \
        "$share_dir" "$trash_dir" "$on_disk" \
        | board_ssh "sudo -n bash \"$script\" \"\$HOME/nasweb-upload/nasweb.new\""
      ;;
    *)
      board_ssh "sudo -n bash \"$script\" $script_args" < /dev/null
      ;;
  esac
}

ensure_repo
sync_repo
[ "$step" = webapp ] && upload_binary
run_step
echo "==> $step 执行完毕。验收方法见 board/README.md。"
