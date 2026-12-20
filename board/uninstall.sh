#!/usr/bin/env bash
# 板端：回滚 10-samba.sh 做的改动——停用服务、移除共享配置。
# 共享目录 /srv/nas/share 和里面的文件、已安装的软件包、用户组 nas 都保留。
#
# 用法：由电脑端的 board/apply.sh uninstall 调用，或在板子上 sudo -n bash uninstall.sh。
set -euo pipefail

conf_file=/etc/samba/smb.conf.d/nas-share.conf
main_conf=/etc/samba/smb.conf
# 先停 socket：avahi-daemon 是 static 的话，有人连它的 socket 就会把它重新拉起来
units=(avahi-daemon.socket smbd nmbd avahi-daemon)

[ "$(id -u)" = 0 ] || { echo '请用 sudo 运行。' >&2; exit 1; }

for s in "${units[@]}"; do
  if systemctl is-active --quiet "$s" 2>/dev/null; then
    echo "==> 停止 $s"
    systemctl stop "$s"
  fi
  if systemctl is-enabled --quiet "$s" 2>/dev/null; then
    echo "==> 取消 $s 的开机自启"
    systemctl disable "$s" >/dev/null 2>&1 || true
  fi
done

# 10-samba.sh 加的标记行和它下面那行 include
if [ -f "$main_conf" ] && grep -q '^# Added by lubancat-nas (board/10-samba.sh)' "$main_conf"; then
  echo "==> 从 $main_conf 移除 include"
  sed -i '/^# Added by lubancat-nas (board\/10-samba.sh)/,+1d' "$main_conf"
fi

if [ -f "$conf_file" ]; then
  echo "==> 删除 $conf_file"
  rm -f "$conf_file"
fi

echo '已回滚：共享已停止并取消开机自启，共享配置已移除。'
echo '共享目录 /srv/nas/share 和里面的文件、已安装的软件包都保留。'
