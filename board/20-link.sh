#!/usr/bin/env bash
# 板端：网口限速或恢复。可重复执行：已是目标状态时不做改动，最后报告“无需改动”。
#
#   limit  只让网口协商到 100Mbps，重启后也保持。这块板子的网线在千兆下丢包严重，所以一直用它。
#   auto   取消限速，恢复千兆自适应（换了好的网线、确认千兆不丢包之后才用）。
#
# 做法：装一个 NetworkManager 的事件脚本，eth0 每次连上后把宣告的速率收窄到 10/100；
# 现在正连着的这一次也马上改过来。不改 NetworkManager 的连接配置。
#
# 用法：由电脑端的 board/apply.sh net-100m / net-auto 调用，
#       或在板子上 sudo -n bash 20-link.sh limit。
set -euo pipefail

iface=eth0
hook_dir=/etc/NetworkManager/dispatcher.d
hook=$hook_dir/50-nas-link-speed
here=$(cd "$(dirname "$0")" && pwd)
action=${1:-}
changed=0

# ethtool 的 advertise 是一个位掩码，每一位代表一种速率，从低位到高位：
# 10 半双工、10 全双工、100 半双工、100 全双工、1000 半双工、1000 全双工
mask_10_100=15   # 0x00F：10 和 100
mask_all=63      # 0x03F：10、100 和 1000

note() { printf '==> %s\n' "$*"; changed=1; }   # 只在确实改了东西时调用
die() { printf '错误：%s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die '请用 sudo 运行。'
command -v ethtool >/dev/null || die '板上没有 ethtool（sudo apt-get install ethtool）。'
[ -d "$hook_dir" ] || die "板上没有 $hook_dir：这块板子的网络不是 NetworkManager 管的，这一步不适用。"
[ -e "/sys/class/net/$iface" ] || die "板上没有网卡 $iface。"
case "$action" in
  limit) want=$mask_10_100 ;;
  auto) want=$mask_all ;;
  *) die '用法：20-link.sh <limit|auto>' ;;
esac

# 网卡现在宣告的速率，换成同样的位掩码，方便和目标比对
advertised() {
  ethtool "$iface" | sed -n '/Advertised link modes:/,/Advertised pause/p' | tr -s ' ' '\n' \
    | awk '$1 == "10baseT/Half" { s += 1 } $1 == "10baseT/Full" { s += 2 }
           $1 == "100baseT/Half" { s += 4 } $1 == "100baseT/Full" { s += 8 }
           $1 == "1000baseT/Half" { s += 16 } $1 == "1000baseT/Full" { s += 32 }
           END { print s + 0 }'
}

speed() { cat "/sys/class/net/$iface/speed" 2>/dev/null || echo '?'; }
duplex() { cat "/sys/class/net/$iface/duplex" 2>/dev/null || echo '?'; }

# ---- 1. 事件脚本 ----
if [ "$action" = limit ]; then
  if ! cmp -s "$here/files/nas-link-speed.sh" "$hook"; then
    note "安装 NetworkManager 事件脚本 $hook"
    install -o root -g root -m 0755 "$here/files/nas-link-speed.sh" "$hook"
  fi
elif [ -f "$hook" ]; then
  note "移除 NetworkManager 事件脚本 $hook"
  rm -f "$hook"
fi

# ---- 2. 正连着的这一次马上生效 ----
if [ "$(advertised)" != "$want" ]; then
  if [ "$action" = limit ]; then
    note "把 $iface 宣告的速率收窄到 10/100"
  else
    note "让 $iface 重新宣告 10/100/1000"
  fi
  # ethtool 把 advertise 的值按十六进制解释（直接写 15 会被当成 0x15），所以先转成十六进制
  ethtool -s "$iface" autoneg on advertise "$(printf '0x%03X' "$want")"
  # 改了宣告的速率，网口会重新协商（一两秒），中间会短暂出现别的速率（比如 10Mbps）：
  # 限速时等它稳定在 100Mbps 全双工，恢复时等速度两秒内不再变
  stable=; stable_n=0
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24; do
    s=$(speed)
    if [ "$action" = limit ]; then
      [ "$s" = 100 ] && [ "$(duplex)" = full ] && break
    elif [ "$s" != '?' ] && [ "$s" = "$stable" ]; then
      stable_n=$((stable_n + 1))
      [ "$stable_n" -ge 4 ] && break
    else
      stable=$s; stable_n=0
    fi
    sleep 0.5
  done
fi

# ---- 3. 自检 ----
s=$(speed)
if [ "$action" = limit ]; then
  [ "$s" = 100 ] || die "自检失败：网口限速后协商到了 ${s}Mb/s（应为 100）。换回千兆：board/apply.sh net-auto。"
  [ "$(duplex)" = full ] || die '自检失败：网口是半双工。换回千兆：board/apply.sh net-auto。'
  [ -x "$hook" ] || die "自检失败：$hook 没有装上。"
  what='网口已限制为最高 100Mbps（全双工），重启后保持。'
else
  [ ! -e "$hook" ] || die "自检失败：$hook 没有移除。"
  what="已取消网口限速，现在是 ${s}Mb/s。"
fi

if [ "$changed" = 0 ]; then
  echo '已是目标状态，无需改动。'
else
  echo "完成：$what"
fi
