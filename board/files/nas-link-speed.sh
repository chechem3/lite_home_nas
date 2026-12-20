#!/bin/sh
# NetworkManager 的事件脚本：eth0 连上以后，只让它协商到 100Mbps。
# 由 lubancat-nas 的 board/apply.sh net-100m 安装，board/apply.sh net-auto 卸载。
#
# 原因：这块板子的网口协商到千兆时丢包严重（网页下载只有几十 KB/s），
# 多半是网线、水晶头或路由器端口的信号质量不够。只宣告 10/100 以后链路就干净了。
# 不能关闭自协商去强制 100Mbps：路由器那一侧会回落到半双工，速度减半。
# NetworkManager 每次激活连接都可能把宣告的速率恢复成全部，所以要等它连上（up）之后再改。
#
# 参数是 NetworkManager 给的：$1 网卡名，$2 动作。
[ "$1" = eth0 ] && [ "$2" = up ] && /usr/sbin/ethtool -s eth0 autoneg on advertise 0x00F
exit 0
