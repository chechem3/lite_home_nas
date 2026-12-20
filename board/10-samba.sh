#!/usr/bin/env bash
# 板端：安装并配置 Samba 与 Avahi，把共享目录以共享名 share 共享给局域网。
# 共享目录默认是板载存储上的 /srv/nas/share；用了硬盘时是 /srv/nas/disk（apply.sh 经标准输入告诉本脚本）。
# 可重复执行：已是目标状态时不做改动，最后报告“无需改动”。
#
# 用法：
#   一般由电脑端的 board/apply.sh 调用，共享账号、密码和共享目录经标准输入送入；
#   也可在板子上手工运行：sudo -n bash 10-samba.sh（按提示输入密码）。
set -euo pipefail

share_name=share
share_dir=/srv/nas/share
share_on_disk=0     # 1 表示共享目录就是挂好的硬盘
share_group=nas
conf_dir=/etc/samba/smb.conf.d
conf_file=$conf_dir/nas-share.conf
main_conf=/etc/samba/smb.conf
marker='# Added by lubancat-nas (board/10-samba.sh); uninstall.sh removes this line and the next one.'
services=(smbd nmbd avahi-daemon)
here=$(cd "$(dirname "$0")" && pwd)
changed=0
conf_changed=0

note() { printf '==> %s\n' "$*"; changed=1; }   # 只在确实改了东西时调用
die() { printf '错误：%s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die '请用 sudo 运行。'

# ---- 共享账号与密码 ----
# 交互运行时按提示输入；否则从标准输入读入“变量=值”各行（apply.sh 送来）
if [ -t 0 ]; then
  read -rp "共享账号（板子上的系统用户）[${SMB_USER:-cat}]: " answer
  SMB_USER=${answer:-${SMB_USER:-cat}}
  read -rsp '共享密码: ' SMB_PASSWORD
  echo
else
  . /dev/stdin
fi
[ -n "${SMB_USER:-}" ] || die '没有提供共享账号（SMB_USER）。'
[ -n "${SMB_PASSWORD:-}" ] || die '没有提供共享密码（SMB_PASSWORD）。'
id "$SMB_USER" >/dev/null 2>&1 || die "板子上没有系统用户 $SMB_USER。"
share_dir=${SHARE_DIR:-$share_dir}
share_on_disk=${SHARE_ON_DISK:-$share_on_disk}

# smbclient 从文件读账号和密码：密码不出现在命令行和进程列表里。临时文件在脚本结束时删除
auth=$(mktemp)
wanted=$(mktemp)
trap 'rm -f "$auth" "$wanted"' EXIT
printf 'username = %s\npassword = %s\n' "$SMB_USER" "$SMB_PASSWORD" > "$auth"

# login_ok：用共享账号登录共享并列出目录，成功返回 0（服务刚起来时多重试几次）
login_ok() {
  local i
  for i in 1 2 3 4 5; do
    smbclient "//localhost/$share_name" -A "$auth" -c ls >/dev/null 2>&1 && return 0
    sleep 1
  done
  return 1
}

# 确认硬盘真的挂上了：先访问一次（没挂的话这一下会触发按需挂载），再看这个路径最上面一层的文件系统。
# 只用 mountpoint 判断不够：按需挂载的空壳（autofs）也算挂载点，盘不在时它照样在
disk_ok() {
  timeout 30 ls "$1" >/dev/null 2>&1 || true
  [ "$(findmnt -n -o FSTYPE "$1" 2>/dev/null | tail -n 1)" = fuseblk ]
}

# ---- 1. 软件包 ----
installed() { dpkg-query -W -f='${Status}' "$1" 2>/dev/null | grep -qx 'install ok installed'; }
missing=()
for pkg in samba smbclient avahi-daemon; do
  installed "$pkg" || missing+=("$pkg")
done
if ((${#missing[@]})); then
  note "安装软件包：${missing[*]}"
  apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "${missing[@]}"
fi

# ---- 2. 用户组与共享目录 ----
# 2775：目录里新建的文件自动归属 nas 组，同组可写。网页应用用 nas 组读写同一个目录
getent group "$share_group" >/dev/null || { note "创建用户组 $share_group"; groupadd --system "$share_group"; }
if [ "$share_on_disk" = 1 ]; then
  # 共享目录就是挂好的硬盘。挂载点由 25-disk.sh 负责；NTFS 上没有属主和权限位可改，所以这里只检查
  disk_ok "$share_dir" || die "硬盘没有挂载到 $share_dir：先执行 board/apply.sh disk。"
else
  if [ ! -d "$share_dir" ] || [ "$(stat -c '%U:%G:%a' "$share_dir")" != "$SMB_USER:$share_group:2775" ]; then
    note "建立共享目录 $share_dir（属主 $SMB_USER，属组 $share_group，权限 2775）"
    install -d -o "$SMB_USER" -g "$share_group" -m 2775 "$share_dir"
  fi
fi

# ---- 3. 共享配置 ----
# 模板里的 @@SMB_USER@@ 和 @@SHARE_DIR@@ 换成实际值后装到板上；和现有内容一样就不动
sed -e "s/@@SMB_USER@@/$SMB_USER/" -e "s|@@SHARE_DIR@@|$share_dir|" "$here/files/nas-share.conf" > "$wanted"
install -d -m 755 "$conf_dir"
if ! cmp -s "$wanted" "$conf_file"; then
  note "写入 $conf_file"
  install -m 644 "$wanted" "$conf_file"
  conf_changed=1
fi

# 主配置只在文件末尾加两行：一行标记、一行 include，其余保持系统默认。
# 必须放在末尾：被包含的文件里有 [share] 段，放在别处会把后面的设置划进这个段，使它们失效
include_line="include = $conf_file"
if [ "$(tail -n 2 "$main_conf" 2>/dev/null)" != "$(printf '%s\n%s' "$marker" "$include_line")" ]; then
  note "在 $main_conf 末尾加入 include"
  grep -q "^$marker" "$main_conf" && sed -i '/^# Added by lubancat-nas (board\/10-samba.sh)/,+1d' "$main_conf"   # 位置不对的旧 include 先移走
  [ -n "$(tail -c 1 "$main_conf")" ] && echo >> "$main_conf"
  printf '%s\n%s\n' "$marker" "$include_line" >> "$main_conf"
  conf_changed=1
fi

# ---- 4. 服务：开机自启并运行 ----
# enabled 算已启用；static、indirect 等由 socket 或别的单元拉起的状态也算
ensure_enabled() {
  local s=$1 state
  state=$(systemctl is-enabled "$s" 2>/dev/null || true)
  case "$state" in enabled|static|indirect|alias|generated) return 0 ;; esac
  note "设置 $s 开机自启"
  systemctl enable "$s" >/dev/null 2>&1 || die "设置 $s 开机自启失败。"
}
for s in "${services[@]}"; do
  ensure_enabled "$s"
  if ! systemctl is-active --quiet "$s"; then
    note "启动 $s"
    systemctl start "$s"
  fi
done
if [ "$conf_changed" = 1 ]; then
  note '重新加载 smbd 配置'
  systemctl reload smbd || die 'smbd 重新加载配置失败。'
fi

# ---- 5. Samba 密码：能登录就不动，不能登录才设置 ----
if ! login_ok; then
  note "设置 $SMB_USER 的 Samba 密码"
  printf '%s\n%s\n' "$SMB_PASSWORD" "$SMB_PASSWORD" | smbpasswd -a -s "$SMB_USER"
  login_ok || die "密码已设置，但用 $SMB_USER 登录共享 $share_name 仍然失败。"
fi

# ---- 6. 自检 ----
for s in "${services[@]}"; do
  state=$(systemctl is-active "$s" 2>/dev/null || true)
  [ "$state" = active ] || die "自检失败：服务 $s 的状态是 $state（用 journalctl -u $s 看原因）。"
done
testparm -s >/dev/null 2>&1 || die '自检失败：testparm 报告 smb.conf 有问题。'
login_ok || die "自检失败：用 $SMB_USER 登录共享 $share_name 失败。"
smbclient -L localhost -A "$auth" 2>/dev/null | grep -Eq "[[:space:]]$share_name[[:space:]]+Disk" \
  || die "自检失败：共享列表里没有 $share_name。"

if [ "$changed" = 0 ]; then
  echo '已是目标状态，无需改动。'
else
  echo "完成：共享 $share_name 已就绪（目录 $share_dir）。"
fi
