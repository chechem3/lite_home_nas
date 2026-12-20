#!/usr/bin/env bash
# 板端：把 USB 硬盘的数据分区挂载到 /srv/nas/disk，作为网盘的存储。可重复执行：
# 已是目标状态时不做改动，最后报告“无需改动”。
#
# 做的事：找到分区、装 ntfs-3g、建挂载点、写 /etc/fstab（开机自动挂载，盘不在时照常启动）、
# 给挂载放宽超时（机械硬盘唤醒慢）、挂上、自检。
# 硬盘上的数据不动：不格式化、不修改分区。
#
# 用法：
#   一般由电脑端的 board/apply.sh disk 调用：硬盘分区的 UUID 和共享账号经标准输入送入
#   （每行一个 变量=值）；也可在板子上手工运行：sudo -n bash 25-disk.sh（按提示输入）。
set -euo pipefail

mount_dir=/srv/nas/disk
fstab=/etc/fstab
marker='# Added by lubancat-nas (board/25-disk.sh); uninstall.sh removes this line and the next one.'
marker_re='^# Added by lubancat-nas (board/25-disk.sh)'
# nofail：盘不在时系统照常启动；x-systemd.device-timeout：盘不在时最多等 15 秒，不拖慢开机；
# uid/gid/umask：NTFS 没有 Linux 的属主和权限位，这里统一指定成“共享账号所有、nas 组、同组可写”，
# Samba 和网页应用都能读写。
# 没用 x-systemd.automount（按需挂载）：这块板子的内核没编译 autofs，用不了
options='nofail,x-systemd.device-timeout=15'
share_group=nas
mount_unit=$(systemd-escape -p --suffix=mount "$mount_dir")
here=$(cd "$(dirname "$0")" && pwd)
changed=0

note() { printf '==> %s\n' "$*"; changed=1; }   # 只在确实改了东西时调用
die() { printf '错误：%s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die '请用 sudo 运行。'

# ---- 硬盘分区的 UUID 和共享账号 ----
# 交互运行时按提示输入；否则从标准输入读入“变量=值”各行（apply.sh 送来）
if [ -t 0 ]; then
  read -rp '硬盘数据分区的 UUID（板子上执行 lsblk -o NAME,UUID 能看到）: ' DISK_UUID
  read -rp "共享账号（板子上的系统用户，硬盘上的文件都算它的）[${SMB_USER:-cat}]: " answer
  SMB_USER=${answer:-${SMB_USER:-cat}}
else
  . /dev/stdin
fi
[ -n "${DISK_UUID:-}" ] || die '没有提供硬盘分区的 UUID（DISK_UUID）。'
case "$DISK_UUID" in
  *[!A-Za-z0-9-]*) die "UUID 里有意料之外的字符：$DISK_UUID" ;;
esac
[ -n "${SMB_USER:-}" ] || die '没有提供共享账号（SMB_USER）。'
id "$SMB_USER" >/dev/null 2>&1 || die "板子上没有系统用户 $SMB_USER。"
# 10-samba.sh 建这个组是为了共享目录；这里先建好，全新板子上才能按“disk → samba → webapp”的顺序部署
getent group "$share_group" >/dev/null || { note "创建用户组 $share_group"; groupadd --system "$share_group"; }

# ---- 1. 找到分区 ----
by_uuid=/dev/disk/by-uuid/$DISK_UUID
[ -e "$by_uuid" ] || die "找不到 UUID 为 $DISK_UUID 的分区。确认硬盘已经插好（电脑上 ssh 到板子执行 blkid 能看到各分区的 UUID）。"

# 这块板子的 USB 3.0 口上硬盘会反复掉线，只能插 USB 2.0 口。
# 从分区的设备路径里找到它所在的 USB 总线，看这条总线是 USB 3.0 还是 2.0
sys_path=$(readlink -f "/sys/class/block/$(basename "$(readlink -f "$by_uuid")")")
bus=$(printf '%s\n' "$sys_path" | grep -oE '/usb[0-9]+/' | tail -1 | tr -d '/' || true)
bus_speed=$(cat "/sys/bus/usb/devices/$bus/speed" 2>/dev/null || echo '?')
case "$bus_speed" in
  5000|10000|20000)
    die "硬盘接在 USB 3.0 口上（$bus，${bus_speed}M）。这块板子上这样会反复掉线：请换到 USB 2.0 口，再执行一次。" ;;
esac

# ---- 2. 软件包 ----
installed() { dpkg-query -W -f='${Status}' "$1" 2>/dev/null | grep -qx 'install ok installed'; }
if ! installed ntfs-3g; then
  note '安装软件包：ntfs-3g（读写 NTFS 格式的硬盘）'
  apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq ntfs-3g
fi

# ---- 3. 挂载点和 /etc/fstab ----
if [ ! -d "$mount_dir" ]; then
  note "建立挂载点 $mount_dir（属主 $SMB_USER，属组 $share_group，权限 2775）"
  install -d -o "$SMB_USER" -g "$share_group" -m 2775 "$mount_dir"
fi
# 挂载点设成不可改动：这是第二道保险，盘没挂上时谁也往这个空目录里写不了，
# 否则会把板载存储（只有 7GB）写满。
# 盘挂上以后这个路径指到的是硬盘的根目录，这个属性看不到也改不了，所以只在没挂载时处理
if ! mountpoint -q "$mount_dir" && ! lsattr -d "$mount_dir" 2>/dev/null | cut -c1-20 | grep -q i; then
  note '把挂载点设成不可改动'
  chattr +i "$mount_dir"
fi

want_line="UUID=$DISK_UUID $mount_dir ntfs-3g $options,uid=$SMB_USER,gid=$share_group,umask=0002 0 0"
current=
if [ -f "$fstab" ] && grep -q "$marker_re" "$fstab"; then
  current=$(grep -A1 "$marker_re" "$fstab" | tail -1)
fi
if [ "$current" != "$want_line" ]; then
  note "把硬盘写进 $fstab（UUID=$DISK_UUID，挂到 $mount_dir）"
  # 动 fstab 之前留一份原始备份（只留一份）
  [ -f "$fstab.lubancat-nas.orig" ] || cp -a "$fstab" "$fstab.lubancat-nas.orig"
  sed -i '/^# Added by lubancat-nas (board\/25-disk.sh)/,+1d' "$fstab"
  [ -n "$(tail -c 1 "$fstab")" ] && echo >> "$fstab"
  printf '%s\n%s\n' "$marker" "$want_line" >> "$fstab"
fi

# 这块板子的系统把服务的默认超时设成了 10 秒（/etc/systemd/system.conf）。机械硬盘从待机唤醒、
# 或者上次在 Windows 里没有“安全弹出”需要先修复时，挂载要十几秒，10 秒不够用：
# 给硬盘的挂载单元单独放宽到 120 秒（systemd 的 drop-in，覆盖生成的单元里的这一项）
timeout_dir=/etc/systemd/system/$mount_unit.d
if ! cmp -s "$here/files/nas-disk-mount-timeout.conf" "$timeout_dir/timeout.conf" 2>/dev/null; then
  note "设置挂载超时（$timeout_dir/timeout.conf）"
  install -d -m 755 "$timeout_dir"
  install -m 644 "$here/files/nas-disk-mount-timeout.conf" "$timeout_dir/timeout.conf"
fi

# ---- 4. 挂载 ----
# 写进 fstab 以后，systemd 开机会自己挂。这里启动一次是为了不重启也能用；
# 已经挂了但 fstab 那一行改过（换了盘）就重启一次挂载单元，让新的参数生效
systemctl daemon-reload
action=start
if [ "$changed" = 1 ] && systemctl is-active --quiet "$mount_unit" 2>/dev/null; then
  action=restart
fi
systemctl "$action" "$mount_unit" \
  || die "硬盘挂载失败（看 journalctl -u $mount_unit 和 journalctl -b | grep -i ntfs）。如果盘上一次是在 Windows 里没有“安全弹出”就拔的，把它插回 Windows 安全弹出一次再试。"

# ---- 5. 自检 ----
fs_type=$(findmnt -n -o FSTYPE "$mount_dir" 2>/dev/null || true)
[ "$fs_type" = fuseblk ] || die "自检失败：$mount_dir 上现在不是 ntfs-3g（是 ${fs_type:-空的}；看 journalctl -u $mount_unit）。"
mount_opts=$(findmnt -n -o OPTIONS "$mount_dir" 2>/dev/null || true)
printf '%s\n' "$mount_opts" | tr ',' '\n' | grep -qx rw || die "自检失败：硬盘是只读挂载的（$mount_opts）。"
owner=$(stat -c '%U:%G %a' "$mount_dir")
[ "$owner" = "$SMB_USER:$share_group 775" ] || die "自检失败：硬盘根目录是 $owner（应为 $SMB_USER:$share_group 775）。"
if ! sudo -u "$SMB_USER" sh -c 'f=$1/.lubancat-nas-write-test; echo test > "$f" && rm -f "$f"' _ "$mount_dir"; then
  die "自检失败：用 $SMB_USER 往硬盘里写不进东西。"
fi

if [ "$changed" = 0 ]; then
  echo '已是目标状态，无需改动。'
else
  size=$(df -h "$mount_dir" | awk 'NR==2 {print $2}')
  used=$(df -h "$mount_dir" | awk 'NR==2 {print $3}')
  echo "完成：硬盘已挂载到 $mount_dir（ntfs-3g，读写，共 $size，已用 $used）。"
fi
