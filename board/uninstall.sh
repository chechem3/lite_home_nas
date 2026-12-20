#!/usr/bin/env bash
# 板端：回滚本仓库部署的东西——先停用 Web 应用，再回滚文件共享（停用服务、移除共享配置），
# 最后移除硬盘挂载。硬盘上的数据、共享目录 /srv/nas/share 里的文件、已安装的软件包、
# 用户组 nas 都保留。Web 应用的程序、配置、证书、运行账号和缩略图缓存也都保留，再部署时直接可用。
# 网口限速（board/apply.sh net-100m）是这块板子网络的固定设置，不是网盘的一部分，回滚时不动它。
#
# 用法：由电脑端的 board/apply.sh uninstall 调用，或在板子上 sudo -n bash uninstall.sh。
set -euo pipefail

conf_file=/etc/samba/smb.conf.d/nas-share.conf
main_conf=/etc/samba/smb.conf

die() { printf '错误：%s\n' "$*" >&2; exit 1; }
# rolled 记下刚回滚了什么，最后汇总成一行
rolled_back=
rolled() { rolled_back="${rolled_back:+$rolled_back、}$1"; }

[ "$(id -u)" = 0 ] || { echo '请用 sudo 运行。' >&2; exit 1; }

# Web 应用
if systemctl is-active --quiet nasweb 2>/dev/null || systemctl is-enabled --quiet nasweb 2>/dev/null; then
  echo '==> 停止 nasweb 并取消开机自启'
  systemctl disable --now nasweb >/dev/null 2>&1 || die '停用 nasweb 失败。'
  rolled '网页应用已停止并取消开机自启'
fi

# 文件共享：停用和取消开机自启用 disable --now 一步完成
samba_was=0
for s in smbd nmbd; do
  if systemctl is-active --quiet "$s" 2>/dev/null || systemctl is-enabled --quiet "$s" 2>/dev/null; then
    echo "==> 停止 $s 并取消开机自启"
    systemctl disable --now "$s" >/dev/null 2>&1 || die "停用 $s 失败。"
    samba_was=1
  fi
done

# avahi 必须先取消自启再停：它被停掉后，系统里的 D-Bus 客户端会马上请求它并把它重新拉起，
# 单独 stop 停不住（日志里是 "Activating via systemd: service name='org.freedesktop.Avahi'"）。
# disable 会一并去掉这个激活别名，所以 disable --now 才停得下来；socket 和 service 写在同一条命令里
if systemctl is-active --quiet avahi-daemon 2>/dev/null || systemctl is-enabled --quiet avahi-daemon 2>/dev/null \
   || systemctl is-active --quiet avahi-daemon.socket 2>/dev/null; then
  echo '==> 停止 avahi-daemon 并取消开机自启'
  systemctl disable --now avahi-daemon.socket avahi-daemon.service >/dev/null 2>&1 || die '停用 avahi-daemon 失败。'
  samba_was=1
fi

# 10-samba.sh 加的标记行和它下面那行 include
if [ -f "$main_conf" ] && grep -q '^# Added by lubancat-nas (board/10-samba.sh)' "$main_conf"; then
  echo "==> 从 $main_conf 移除 include"
  sed -i '/^# Added by lubancat-nas (board\/10-samba.sh)/,+1d' "$main_conf"
fi

if [ -f "$conf_file" ]; then
  echo "==> 删除 $conf_file"
  rm -f "$conf_file"
fi
if [ "$samba_was" = 1 ]; then
  rolled '文件共享已停止并取消开机自启，共享配置已移除'
fi

# 硬盘挂载（board/apply.sh disk 装的）：从 /etc/fstab 移除并卸载。放在服务停掉之后，否则卸不掉。
# 硬盘上的数据不动
disk_mount=/srv/nas/disk
if [ -f /etc/fstab ] && grep -q '^# Added by lubancat-nas (board/25-disk.sh)' /etc/fstab; then
  echo '==> 移除硬盘挂载'
  if mountpoint -q "$disk_mount"; then
    umount "$disk_mount" || die "卸载 $disk_mount 失败：还有程序在用它。处理后再执行一次。"
  fi
  sed -i '/^# Added by lubancat-nas (board\/25-disk.sh)/,+1d' /etc/fstab
  # 25-disk.sh 给挂载单元装的超时设置
  dropin_dir="/etc/systemd/system/$(systemd-escape -p --suffix=mount "$disk_mount").d"
  rm -f "$dropin_dir/timeout.conf"
  rmdir "$dropin_dir" 2>/dev/null || true
  systemctl daemon-reload
  chattr -i "$disk_mount" 2>/dev/null || true
  rmdir "$disk_mount" 2>/dev/null || true
  rolled '硬盘挂载已移除（硬盘上的数据保留）'
fi

echo "已回滚：${rolled_back:-没有需要回滚的东西}。"
echo '共享目录 /srv/nas/share 和里面的文件、已安装的软件包都保留。'
if [ -f /etc/NetworkManager/dispatcher.d/50-nas-link-speed ]; then
  echo '网口限速保持不变（要取消：board/apply.sh net-auto）。'
fi
