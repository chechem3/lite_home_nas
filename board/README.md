# 鲁班猫家庭网盘：局域网文件共享与 Web 应用

鲁班猫 1N 接一块 USB 硬盘，硬盘的根目录 `/srv/nas/disk` 是家里共用的存储，有两种用法，读写的是同一批文件：

- **文件共享**：用 Samba 以共享名 `share` 共享给 Windows、macOS、手机、电视盒子，设备可以用 `lubancat.local` 这个名字找到板子。
- **网页应用**：浏览器打开 `https://192.168.31.98`（或 `http://192.168.31.98`），手机优先的界面，能浏览、搜索、上传、下载、预览、整理文件，还能添加到手机主屏幕当独立应用用。家里用、网页不设密码，所以应用里没有“最近”和“回收站”这两个会把各文件夹里的文件名列在一起的页面；删除就是直接删除（删之前确认一次，删掉找不回来）。

家里用，所以网页应用**不设密码**，打开就能用（只在局域网里，路由器不要把它暴露到外网）。想设密码的话见下面“密码”。文件共享一直要密码：账号是板子上的系统用户 `cat`，密码是一个单独的密码（和系统登录密码无关，下文叫“共享密码”）。

没接硬盘时，存储是板载存储上的 `/srv/nas/share`（只有 7GB，放不了多少东西），其余用法一样。

为什么做、方案怎么定的见这几份计划：[文件共享](../doc/plans/records/20261220_lubancat1n_lan_fileshare.md)、[Web 应用](../doc/plans/records/20261220_lubancat1n_webapp.md)、[硬盘与不设密码](../doc/plans/records/20261220_lubancat1n_disk_passwordless.md)、[去掉最近和回收站](../doc/plans/records/20261221_lubancat1n_webapp_remove_recent_trash.md)。实现过程和测试结果见对应的实现报告（在各自计划同名的 `_plan` 目录下）。网页应用本身的开发说明在 [webapp/README.md](../webapp/README.md)。

## 文件

| 文件 | 在哪里运行 | 作用 |
|---|---|---|
| `apply.sh` | 电脑 | 入口：把仓库的当前提交同步到板子，再执行一个板端脚本 |
| `25-disk.sh` | 板子 | 把 USB 硬盘挂载到 `/srv/nas/disk`；可重复执行 |
| `10-samba.sh` | 板子 | 安装并配置 Samba 与 Avahi；可重复执行 |
| `30-webapp.sh` | 板子 | 安装并配置网页应用 nasweb（账号、程序、证书、服务）；可重复执行 |
| `20-link.sh` | 板子 | 网口限速到 100Mbps 或恢复；可重复执行 |
| `uninstall.sh` | 板子 | 回滚：停用服务、移除配置和硬盘挂载（网口限速不受影响） |
| `files/nas-share.conf` | — | 共享定义的模板 |
| `files/nasweb.service`、`files/nasweb-config.json` | — | 网页应用的 systemd 单元和配置模板 |
| `files/nas-disk-mount-timeout.conf` | — | 硬盘挂载单元的超时设置（这块板子的系统默认只给 10 秒，机械硬盘唤醒不够用） |
| `files/nas-link-speed.sh` | — | 网口限速用的 NetworkManager 事件脚本 |
| `board.env.example` | 电脑 | 板子地址、密码和硬盘 UUID 的样例；真实值放 `board.env`（不进 git） |

## 部署

1. 让电脑能 SSH 到板子。建议先把电脑的公钥装到板子的 `cat` 账号下，之后不用每次输密码：
   `ssh-copy-id cat@192.168.31.98`
2. 插好硬盘。**这块板子上硬盘要插 USB 2.0 口**：插在 USB 3.0 口上会反复掉线。
3. 准备配置：`cp board/board.env.example board/board.env`，填好板子地址、共享密码和硬盘的 UUID（在板子上执行 `lsblk -o NAME,UUID` 能看到）。
4. 提交要部署的改动，然后在电脑上执行：

   ```bash
   board/apply.sh disk        # 挂载硬盘（第一次会装 ntfs-3g，用来读写 Windows 格式的 NTFS 硬盘）
   board/apply.sh samba       # 文件共享（第一次会在板子上装 git、建好仓库副本）
   webapp/build.sh            # 编译网页应用（电脑上要有 Go 和 Node.js，见 webapp/README.md）
   board/apply.sh webapp      # 网页应用
   board/apply.sh net-100m    # 网口限速到 100Mbps：这块板子的网线用千兆会丢包，不做的网页会慢得没法用
   ```

注意：

- **只有已经提交的内容会被部署。** 没提交的改动不会上板。
- 第一次执行会在板子上装 git，并建两份仓库副本：`~/lubancat-nas.git`（裸仓库，接收推送）和 `~/lubancat-nas`（工作副本，脚本从这里运行）。电脑这边会多一个名叫 `board` 的远端，指向板上的裸仓库。它只是局域网内电脑到板子的同步通道，不是项目的远端仓库。
- 网页应用的可执行文件是编译出来的，不进 git，部署时用 scp 传到板子。
- 每一步都可以重复执行。已经是目标状态时，最后会打印“已是目标状态，无需改动”。
- 顺序是 `disk` → `samba` → `webapp`：文件共享和网页应用用的目录在硬盘上，要先挂好；网页应用用的是文件共享建的用户组 `nas`。
- 不用硬盘的话去掉 `disk` 这一步，并且 `board.env` 里不要填 `DISK_UUID`。
- 板子重刷系统后，从第 1 步重来即可。

## 密码

- **网页应用**：默认不设密码。`board.env` 里的 `WEB_PASSWORD` 留空（`WEB_PASSWORD=`）就是不设密码；写上一个密码就用它；这一项不写，网页应用的密码和共享密码一样。改了以后执行一次 `board/apply.sh webapp`。
- **文件共享**：改 `board.env` 里的 `SMB_PASSWORD`，再各执行一次 `board/apply.sh samba` 和 `board/apply.sh webapp`。各设备上保存的旧密码会失效，需要重新输入；网页应用里已经登录的也要重新登录。

## 用 USB 硬盘做存储

- **怎么挂**：`board/apply.sh disk` 按分区 UUID 找到硬盘，写进 `/etc/fstab`，开机时由系统自动挂载，重启不用管。盘不在时系统照常启动（`nofail`）。硬盘上的数据不动：不格式化、不改分区。
- **权限**：NTFS 这种 Windows 格式的盘没有 Linux 的属主和权限位，挂载时统一指定：硬盘上的文件都算共享账号 `cat` 的，属组 `nas`，同组可写。所以文件共享和网页应用都能读写整个盘。
- **机械硬盘唤醒慢**：硬盘闲一会儿会停转，下次访问要先唤醒，头几秒没反应是正常的。开机挂载的超时单独放宽到了 120 秒（系统默认只有 10 秒）。
- **开机以后才插上的硬盘**：系统不会自己挂，执行一次 `board/apply.sh disk`。反过来，正在用的时候不要直接拔：先在板子上 `sudo umount /srv/nas/disk`。
- **换了一块盘**：改 `board.env` 里的 `DISK_UUID`，再执行 `board/apply.sh disk`（以及 `samba`、`webapp`）。
- **这块盘上网页应用有两处做不到**（NTFS 的限制，格成 ext4 就没有）：
  - 网页上传的文件不保留原来的修改时间（是上传时的时间）。通过文件共享从 Windows 拷进去的不受影响。
  - 网页里的搜索不是全盘的：盘上文件很多，全走一遍要一分钟以上，所以只搜了几秒钟能搜到的那一部分，页面下面会提示，想搜全就进到具体的文件夹里再搜。

## 在手机上用网页应用

浏览器打开 `https://192.168.31.98`，打开就是文件页（设了密码的话先输密码）。要把它像 App 一样放到主屏幕：

1. **安装板子的证书**（只需要一次）：在应用里进“设置 → 安装到主屏幕 → 查看方法”，按里面的分步指引做；或者直接用浏览器打开 `https://192.168.31.98/ca.crt` 下载证书，再到系统设置里把它装成 CA 证书并信任。安卓和 iPhone 的菜单路径不完全一样，应用里的指引页面写了两种。
2. **添加到主屏幕**：安卓用 Chrome 打开 `https://192.168.31.98`，菜单里选“安装应用”或“添加到主屏幕”；iPhone 用 Safari 的“分享 → 添加到主屏幕”。支持一键安装的浏览器，应用的设置页上会直接出现“安装到主屏幕”按钮。

装好以后是一个全屏的独立应用，断网时也能打开页面外壳。两点要知道：

- 安卓上 Chrome 只在有有效证书的 HTTPS 页面上提供安装，所以第 1 步不能省；不装证书也能用 `http://` 访问，功能齐全，只是不能安装成应用。
- 主屏幕上的应用记住的是安装时的地址。板子的 IP 由路由器分配，可能会变，建议在路由器里给板子做 DHCP 地址保留。

## 回滚

```bash
board/apply.sh uninstall
```

停止并取消开机自启 `nasweb`、`smbd`、`nmbd`、`avahi-daemon`，移除共享配置和主配置里的 `include`，最后卸载硬盘、从 `/etc/fstab` 移除它的那一行（硬盘上的数据不动）。网口限速是板子网络的固定设置，不属于这次回滚，保持不变。硬盘和共享目录里的文件、已安装的软件包、用户组 `nas`、两份仓库副本都保留。网页应用的程序、配置、证书、运行账号和缩略图缓存也都保留。之后按 `disk`、`samba`、`webapp` 的顺序再执行一遍可以恢复。

## 验收

下文用 `<密码>` 代表 `board.env` 里的 `SMB_PASSWORD`，`<共享目录>` 代表 `/srv/nas/disk`（没接硬盘时是 `/srv/nas/share`）。标着“cmd”的命令要在 Windows 的命令提示符或 PowerShell 里执行：Git Bash 会把开头的 `\\` 折叠成单个 `\`，导致“系统错误 67”。

网页应用那一组按“设了密码”的情况写。不设密码时：W2 直接是文件页，W3 是 `200`，W4、W5 不用做。W15–W17、W22、W24–W31 里和触摸、锁屏、通知栏有关的要在真手机上试；电脑上的端到端测试用浏览器的历史后退、真的触摸事件和合成的指针事件覆盖了同样的代码路径。媒体格式那一组（M1–M11）里，“能看 HEIC”的几条只在板子上成立，因为电脑上没有转换工具。

文件共享：

| ID | 检查 | 期望 |
|---|---|---|
| S1 | `ssh cat@192.168.31.98 'systemctl is-active smbd nmbd avahi-daemon'` | 三行 `active` |
| S2 | `ssh cat@192.168.31.98 "smbclient -L localhost -U 'cat%<密码>'"` | 列表里有一行共享名 `share`、类型 `Disk` |
| S3 | cmd：`net use \\192.168.31.98\share /user:cat <密码>`，往里写一个文本文件；板上 `stat -c %U:%G:%a <共享目录>/<文件名>`；最后删除文件，cmd：`net use \\192.168.31.98\share /delete` | 写入成功；板上是 `cat:nas:664`（硬盘上是 `cat:nas:775`）；删除后两边都看不到 |
| S4 | `ping -n 2 lubancat.local` | 有回复（Windows 可能解析到板子的 IPv6 链路本地地址 `fe80::…`，属正常） |
| S5 | `ssh cat@192.168.31.98 "smbclient //localhost/share -U 'cat%wrong-password' -c ls"` | 失败，`NT_STATUS_LOGON_FAILURE` |
| S6 | `ssh cat@192.168.31.98 "smbclient //localhost/share -N -c ls"` | 失败，`NT_STATUS_ACCESS_DENIED` |
| S7 | `ssh cat@192.168.31.98 'systemctl is-enabled smbd nmbd avahi-daemon avahi-daemon.socket'` | 四行 `enabled` |
| G1 | 电脑 `git rev-parse HEAD`；板上 `git -C ~/lubancat-nas rev-parse HEAD` | 两个提交号相同 |
| R1 | 连续两次 `board/apply.sh samba` | 第二次打印“无需改动” |

网页应用（`base` 指 `https://192.168.31.98`）：

| ID | 检查 | 期望 |
|---|---|---|
| W1 | `ssh cat@192.168.31.98 'systemctl is-active nasweb; systemctl is-enabled nasweb; ps -o user= -C nasweb \| sort -u'` | `active`、`enabled`、`nasweb` |
| W2 | `curl -sk $base/api/health`；浏览器打开 `http://192.168.31.98/` | `{"ok":true}`；出现登录页 |
| W3 | 未登录直接请求接口：`curl -sk -o /dev/null -w '%{http_code}' "$base/api/fs/list?path="` | `401` |
| W4（预期 FAIL） | 错误密码：`curl -sk -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"password":"wrong-password"}' $base/api/login` | `401` |
| W5 | 正确密码：`curl -sk -c /tmp/jar -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"password":"<密码>"}' $base/api/login`；再 `curl -sk -b /tmp/jar -o /dev/null -w '%{http_code}' "$base/api/fs/list?path="` | `204`；`200`，正文是含 `entries` 的 JSON |
| W6 | 网页里新建文件夹、上传一个文件、改名；板上 `stat -c %U:%G:%a <共享目录>/<文件名>`；再删除它 | 每一步成功；板载存储上是 `nasweb:nas:664`，硬盘上是 `cat:nas:775`；删除只确认一次（确认框里写明无法恢复），删后两边都没有了 |
| W7 | 两边互通：资源管理器往 `\\192.168.31.98\share` 里放一张图片，网页里能看到并有缩略图；网页上传的文件，资源管理器里能打开 | 两边都能看到并读到对方的文件 |
| W8 | 网页里上传一个较大的文件，中途让它出错（比如暂时断开电脑或手机的网络再连上），等它自动重试或点重试；传完后打开文件 | 接着已经传的部分继续，传完后文件完好 |
| W9 | 网页里点开一个视频，拖动进度条 | 自动开始播放；能跳到中间播放（控制条是网页应用自己的，见 W24） |
| W10（预期 FAIL） | 越界：`curl -sk -b /tmp/jar -o /dev/null -w '%{http_code}' "$base/api/raw?path=../../etc/passwd"` | `400`，不返回文件内容 |
| W11 | 多选几个文件（或一个文件夹）点“下载” | 得到一个 zip，解压出来就是选中的文件 |
| W12 | 网页里的搜索框输入文件名；底部导航 | 搜得到子目录里的文件。盘上文件很多时只搜了一部分，页面上有提示；底部导航只有“文件”“设置”两项，没有“最近”和“回收站” |
| W13 | `ssh cat@192.168.31.98 "sudo openssl x509 -in /etc/nasweb/certs/server.crt -noout -dates -ext subjectAltName"`；`sudo openssl verify -CAfile /etc/nasweb/certs/ca.crt /etc/nasweb/certs/server.crt` | SAN 含 `DNS:lubancat.local` 和板子的 IP；有效期不超过 825 天；`OK` |
| W14 | 手机 Chrome 打开 `$base`，浏览器菜单里出现“安装应用”；`curl -sk -I $base/sw.js` 里有 `Service-Worker-Allowed: /` | 能安装到主屏幕 |
| W15 | 手机上点开一张图片，按系统返回键；再点开“更多”菜单、删除确认框、搜索，各按一次返回 | 只关掉打开的那一层，还停在原来的文件夹；都关了以后再按返回才回到上一层 |
| W16 | 进入一个文件很多的文件夹，滚到中间，进一个子文件夹再返回；滚到中间去“设置”再返回 | 都回到刚才的位置；第一次进入的文件夹在顶部 |
| W17 | 手机上在图片上双击、双指捏合、放大后拖动、单击、下滑 | 双击放大到 2 倍且以点的地方为中心、再双击还原；捏合缩放；拖动时图片边缘不会被拖出屏幕；单击藏起或显示顶栏和文件名；没放大时下滑关闭预览 |
| W18 | 点顶栏的“选择” | 直接进入多选（不用长按），按系统返回退出多选 |
| W19 | 网页里“添加 → 新建文件”，名字写 `笔记.txt`；板上 `stat -c '%U:%G:%a %s' <共享目录>/<文件夹>/笔记.txt` | 直接进入编辑；板上是 `cat:nas:775 0`（一个空文件）。再建一个同名的：提示已经存在，输入框变成 `笔记 (1).txt`，原来那个没被碰 |
| W20 | 在编辑框里写两行、保存；板上 `cat <共享目录>/<文件夹>/笔记.txt`、`stat -c %s` | 预览里是新内容；板上 `cat` 出来一样，大小是内容的字节数。Windows 上建的文件（换行符是 `\r\n`）改完保存，板上 `od -c` 看换行符还是 `\r\n` |
| W21 | 电脑上用记事本（或别的程序）通过共享打开这个文件不关；这时在网页里改它并保存 | 能保存（板上 `cat` 是网页里存的内容）；电脑上那个程序手里还是旧的一份，它如果也保存，会盖掉网页里存的。文件夹里会暂时多出一个 `.fuse_hidden…`，是驱动给旧的那一份起的名字，网页里看不到，电脑关掉文件十几秒后自动消失 |
| W22 | 在编辑框里改了几个字，点“取消”；再改几个字，按系统返回 | 都先问“放弃修改？”；选“继续编辑”回到编辑框、改的还在；选“放弃”才关掉，硬盘上的内容没变 |
| W23 | 单项菜单里点“复制文件名”“复制路径”，到别的应用里粘贴；再重命名一个 `照片.jpg` | 粘贴出来是文件名、`/` 开头的完整路径；重命名的输入框里只选中了“照片”，`.jpg` 没被选中 |
| W24 | 手机上点开一个视频 | 自动开始播放；画面上是自己的控制条（关闭、文件名、下载；上一个、后退 10 秒、播放、前进 10 秒、下一个；进度条、倍速、全屏），不是浏览器那条。点一下画面藏起控制条、再点显示；播放中 3 秒没碰自动藏 |
| W25 | 双击画面右边、左边、中间；在画面上从左往右滑；按住画面一秒再松手 | 右边前进 10 秒、左边后退 10 秒、中间暂停 / 继续；滑动时中间出现“目标时间 / 前进多少秒”，松手才跳过去；按住时出现“倍速播放中 2.0×”，松手恢复 |
| W26 | 点“倍速”选 1.5×；关掉预览，再打开同文件夹的另一个视频 | 按钮显示 1.5×；下一个视频也是 1.5×。关掉网页应用再打开，还是 1.5× |
| W27 | 一个视频看到一半（超过 5 秒）关掉预览，再点开它 | 从上次的位置继续，顶上提示“已从几分几秒继续 · 从头开始”；点“从头开始”回到开头 |
| W28 | 点全屏；再退出。锁屏或拉下通知栏 | 横着的视频自动转成横向、退出后转回来；通知栏里有文件名，上面的暂停、快进和耳机线控都能用（安卓 Chrome）。iPhone 上“全屏”用的是系统播放器的全屏 |
| W29 | 同文件夹里放一个和视频同名的 `.srt` 字幕，点开视频 | 字幕自动显示；控制条上的字幕按钮能关掉、再打开 |
| W30 | 点开一个这台手机放不了的视频（比如有些手机放不了 H.265 的 MOV） | 画面上写明“这个视频的格式或编码，这台设备的浏览器放不了”，有“下载”按钮，不留黑屏 |
| W31 | 播放到结尾 | 停在结束画面，有“重播”和“下一个”，不会自己接着放 |
| W30 补充 | 点开一个这台设备放不了、但认得出编码的视频（H.265 的 MOV 最常见） | 写明是 H.265 编码和哪些设备能放（见 M7），不再只是笼统的一句 |

媒体格式（iPhone 拍的照片和视频；`$base` 同上，`<路径>` 是相对共享目录的路径，每一段要做百分号编码）：

| ID | 检查 | 期望 |
|---|---|---|
| M1 | 手机或电脑打开 `$base`，进一个有 HEIC 照片的文件夹 | 格子里是缩略图，不是类型图标；第一次打开陆续出来（一张一两秒），以后再打开直接出来 |
| M2 | 点开一张 HEIC；双击它 | 全屏显示；双击放大到 2 倍、再双击还原，和 JPEG 一样；竖着拍的照片是竖的 |
| M3 | 板上对同一张 HEIC 把 `curl -sk -o /dev/null -w '%{http_code} %{time_total}\n' "$base/api/thumb?path=<路径>&size=256"` 连着执行两次；`ssh cat@192.168.31.98 'sudo ls /var/lib/nasweb/thumbs \| wc -l'` 前后各一次 | 第一次要现转（一两秒）；第二次 `200`、0.3 秒以内；两次之间缓存里的文件数不变 |
| M4 | 板子上对一个全是 HEIC 的文件夹，并行 8 个请求把每一张的缩略图各要两遍（对本人指定的那个文件夹做过，只读；脚本和数字见实现报告） | 两遍全部 `200`；记下第一遍、第二遍各用了多久；前后 `ls -A` 这个文件夹的条目数一样，硬盘上没有多出任何文件 |
| M5（预期 FAIL） | 没有转换工具时（电脑上就是这样）：`curl -sk "$base/api/thumb?path=<某个 .heic>&size=256"`；网页里看列表、点开它 | `503`，`message` 里写明装 `libheif-examples`、重新部署一次；列表里是类型图标；点开写明原因并给“下载”，不崩 |
| M6（预期 FAIL） | 一个内容是乱码、只是扩展名叫 `.heic` 的文件：`curl -sk -o /dev/null -w '%{http_code}' "$base/api/thumb?path=<路径>"`；网页里点开它 | `415`；界面同 M5，提示是笼统的那句“此设备不支持预览该格式” |
| M7 | 手机上点开一个这台手机放不了的视频（H.265 的 MOV 最常见）；`curl -sk "$base/api/fs/videoinfo?path=<某个 .MOV>"` | 画面上写明“这个视频是 H.265 编码，这台设备的浏览器放不了。iPhone 和较新的安卓手机可以直接放。”，有“下载”；接口回 `{"codec":"hvc1","name":"H.265"}`。能放的设备上照常播放，没有这段话 |
| M8（预期 FAIL） | `curl -sk -o /dev/null -w '%{http_code}\n' "$base/api/fs/videoinfo?path=..%2Fx"`（越界）；`…/videoinfo?path=<某个文件夹>`；`…/thumb?path=<某个文件夹>` | 三个都是 `400`。`…/videoinfo?path=<某张图片>` 是 `200` 且 `{"codec":"","name":""}` |
| M9 | `cd webapp && go test ./internal/thumbs/ -run Evict -v` | 通过：缓存到了上限，从最久没看的删起 |
| M10 | 点开一个 `.tif` / `.tiff` | 列表里有缩略图；点开能看大图 |
| M11 | 板子上，本人文件夹里的照片：转出来的缩略图的宽高，和“文件头里存的尺寸加旋转”算出来的逐张比 | 215 张全部对得上（竖着拍的是竖的，横着拍的是横的）。只比尺寸，不把照片调出来看 |

自动化测试（在电脑上执行）：`webapp/build.sh` 会跑 Go 测试和前端单元测试；端到端测试见 [webapp/README.md](../webapp/README.md#测试)。

| ID | 检查 | 期望 |
|---|---|---|
| T3 | 设了密码：`cd webapp/e2e && npm test`；不设密码：`cd webapp/e2e && E2E_NO_PASSWORD=1 npm test` | 全部通过（不设密码时，只有设了密码才有意义的几个用例是跳过的） |
| T4 | `cd webapp/e2e && E2E_BASE_URL=$base E2E_PASSWORD= npm test`（板子上设了密码时写上密码） | 同 T3 里对应的那一种 |
| R1 | 不重新编译，连续两次 `board/apply.sh disk`、`webapp` | 第二次都输出“无需改动” |
| R2 | `board/apply.sh uninstall` 后 `ssh cat@192.168.31.98 'systemctl is-active nasweb'`；再按 `disk`、`samba`、`webapp` 的顺序执行 | `inactive`；三个都恢复，硬盘和共享目录里的文件还在 |

两个服务重启后仍然通过，说明开机自启正常。

隐私（去掉“最近”和“回收站”以后；`$base` 同上）：

| ID | 检查 | 期望 |
|---|---|---|
| P1 | 手机或电脑打开 `$base`，看底部导航；地址栏再打开 `$base/#/recent`、`$base/#/trash` | 只有“文件”“设置”两项；两个老地址都落到文件页 |
| P2 | `for p in /api/fs/recent /api/trash/list /api/trash/restore /api/trash/delete /api/trash/empty; do curl -sk -o /dev/null -w '%{http_code}\n' "$base$p"; done` | 五行都是 `404` |
| P3 | 网页里删一个自己上传的文件、删一个自己建的文件夹 | 各只确认一次，确认框里写着“删除后无法恢复”；删后列表里没有了，板上 `ls` 也没有了 |
| P4（预期 FAIL） | `curl -sk -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"paths":[""]}' $base/api/fs/delete` | `400`；硬盘上原有的文件夹都还在 |
| P5 | `ssh cat@192.168.31.98 'for d in /srv/nas/disk/.trash /srv/nas/.trash; do [ -e "$d" ] && echo "还在 $d" || echo "没有了 $d"; done; sudo -n grep -c trash /etc/nasweb/config.json; sudo -n grep -c .trash /etc/samba/smb.conf.d/nas-share.conf'` | 两个目录都“没有了”；后两个都是 `0`（没清掉的 `.trash` 例外，见上面“旧的回收站目录怎么处理”） |
| P6 | 电脑上通过共享打开一个测试文件夹里的文件不关，马上经网页删除这个文件夹；然后关掉文件，隔一会儿再删 | 开着时约 2 秒后提示“还有程序在打开里面的文件，稍后再试”，文件夹还在（不会提示成功而文件夹还在）；关掉文件后等十几秒再删就成功 |

硬盘（在电脑上执行；`<共享目录>` 同上）：

| ID | 检查 | 期望 |
|---|---|---|
| D1 | `ssh cat@192.168.31.98 'findmnt /srv/nas/disk; df -h /srv/nas/disk; stat -c "%U:%G %a" /srv/nas/disk'` | 文件系统是 `fuseblk`（ntfs-3g），读写；容量是硬盘的大小；根目录是 `cat:nas 775` |
| D2 | 浏览器打开 `$base` | 不用输密码，直接进文件页，看到的是硬盘根目录下原有的文件夹，没有 `$RECYCLE.BIN`、`System Volume Information` |
| D3 | `curl -sk -o /dev/null -w '%{http_code}' "$base/api/fs/list?path="`（不带登录信息） | `200` |
| D4 | 经网页新建文件夹、上传文件、删除；板上 `ls /srv/nas/disk` | 文件在硬盘上；删除后硬盘上也没有了（没有回收站，删除就是直接删除） |
| D5 | 资源管理器打开 `\\192.168.31.98\share`，放一个文件进去；网页里刷新 | 共享里是硬盘根目录的内容，看不到那两个系统文件夹；网页里能看到新放的文件 |
| D6 | 连续两次 `board/apply.sh disk`、`samba`、`webapp` | 第二次都是“已是目标状态，无需改动。” |
| D7 | `board/apply.sh uninstall` 后 `findmnt /srv/nas/disk` 没有输出、`grep -c lubancat-nas /etc/fstab` 为 0；再按顺序部署三个步骤 | 挂载移除、硬盘上的文件还在；重新部署后 D1–D4 通过 |
| D8（预期 FAIL） | 把 `DISK_UUID` 改成一个不存在的值，执行 `board/apply.sh disk` | 提示找不到硬盘，退出码非零，板子没有被改动 |

## 各设备怎么连接文件共享

Windows 已在真机上验证；其余设备的步骤是标准的 SMB 连接方法，这次没有真机可试，如果连不上先看下面的“排错”。

- **Windows**：资源管理器地址栏输入 `\\lubancat.local\share`（解析不了就用 `\\192.168.31.98\share`），输入账号 `cat` 和共享密码。想每次开机自动出现：cmd 里 `net use Z: \\192.168.31.98\share /user:cat <密码> /persistent:yes`。
- **macOS**：Finder → 菜单“前往” → “连接服务器”（⌘K），输入 `smb://lubancat.local/share`，选“注册用户”，填账号密码。
- **iPhone / iPad**：自带的“文件”App → 右上角“…” → “连接服务器”，输入 `smb://lubancat.local`。
- **安卓**：系统自带文件管理多数不支持 SMB，用一个支持 SMB 的文件管理器（例如 CX 文件管理器、Solid Explorer、X-plore），添加“远程存储 / SMB”，主机填 `192.168.31.98`（安卓不一定认 `.local` 名字）。
- **电视盒子**：在自带播放器或文件管理器里找“SMB / Samba / 局域网共享”，主机 `192.168.31.98`，共享名 `share`。

## 排错

- **网页很慢、大文件传到一半就停，或者共享拷贝也很慢**：多半是网口协商到了千兆。这块板子接的网线在千兆下丢包 15%～25%，所以板子的网口固定用 100Mbps（`board/apply.sh net-100m`，下载、上传约 11MB/s，重启后保持）。检查：`ssh cat@192.168.31.98 'cat /sys/class/net/eth0/speed'` 应该是 `100`；是 `1000` 就执行一次 `board/apply.sh net-100m`。换了好的网线、确认千兆不丢包之后，可以用 `board/apply.sh net-auto` 恢复千兆。不要用“关闭自协商、强制 100Mbps”的办法：路由器那一侧会回落到半双工，速度反而减半。
- **手机浏览器提示证书不受信任**：还没装板子的 CA 证书，见上面“在手机上用网页应用”。
- **Chrome 菜单里没有“安装应用”**：要用 `https://` 打开、装过证书，并且在这个页面上停留一会儿。不行就看应用里“安装与证书”页面的指引。
- **网页登录不了**（设了密码的情况）：密码是 `board.env` 里的 `WEB_PASSWORD`，没写这一项就是 `SMB_PASSWORD`；改过的话两个部署步骤都要重跑。连续输错 5 次要等几秒才能再试。
- **想设回密码 / 想取消密码**：改 `board.env` 里的 `WEB_PASSWORD`（写上密码 / 留空），执行 `board/apply.sh webapp`。
- **打开文件页、或点开硬盘上的东西，头几秒没反应**：机械硬盘在唤醒，等一下就好。一直没反应，在板子上 `sudo dmesg | tail` 看硬盘有没有掉线（`usb 1-1: USB disconnect`）；掉了多半是插在了 USB 3.0 口上，换到 USB 2.0 口再执行 `board/apply.sh disk`。
- **硬盘没挂上**（`ssh cat@192.168.31.98 'findmnt /srv/nas/disk'` 没有 `fuseblk` 那一行）：执行 `board/apply.sh disk`，看它报什么。日志用 `journalctl -u srv-nas-disk.mount`。提示“找不到 UUID 为 … 的分区”是 `board.env` 里的 `DISK_UUID` 不对，或者盘没插好。
- **回滚时提示卸载失败**：还有程序在用硬盘，多半是电脑或手机上还开着共享里的文件。关掉以后再执行一次。
- **网页上传的文件时间不对**、**搜索有“只是一部分”的提示**：NTFS 硬盘的限制，见上面“用 USB 硬盘做存储”。
- **删除文件夹时提示“还有程序在打开里面的文件，稍后再试”**：NTFS 上一个文件要等最后一个打开它的程序关掉，名字才真正消失；多半是电脑或手机上还开着这个文件夹里的文件（比如刚在资源管理器里预览过、播放器还在放）。关掉以后再删一次。注意关掉文件以后，Windows 那头还会替你多握着它十几秒，这段时间里删除照样会提示；等一会儿再删就好。
- **在网页里改文本，保存时提示“文件在别处被改过了”**：你开始编辑以后，这个文件在别的地方（电脑上的共享、别的手机）被改过。选“重新加载”丢掉自己改的、看现在的内容；选“仍然保存”以你改的为准。提示“正被别的程序打开，暂时替换不了”时，关掉那个程序再保存（硬盘是 NTFS 时一般碰不到，见 W21）。
- **板子的 IP 变了**：`board.env` 的 `BOARD_HOST` 改成新地址；再执行一次 `board/apply.sh webapp` 会给新地址重新签证书。主屏幕上用旧地址安装的应用要删掉重装。
- **nasweb 起不来**：`ssh cat@192.168.31.98 'systemctl status nasweb; journalctl -u nasweb -n 30'`。常见原因是还没部署文件共享（没有用户组 `nas`）、硬盘没挂上（配置里的根目录在硬盘上），或者 80、443 端口被别的程序占了。
- **HEIC 照片显示不了，点开写着“板子上没有装看 HEIC 照片用的转换工具”**：部署网页应用时会装它（软件包 `libheif-examples`，要板子能联网），没装上只提醒、不耽误别的。检查：`ssh cat@192.168.31.98 'command -v heif-convert'`，没有输出就板子连上网后重新执行 `board/apply.sh webapp`。
- **第一次进一个全是 HEIC 的文件夹，缩略图要好几秒才出齐**：每张都要在板子上转一次（一两秒一张，同时转两张），转过的都缓存起来，以后直接出。缓存最多占 512 MB（在板子的系统盘上，不在硬盘上），超过就删最久没看的。
- **`lubancat.local` 解析不到**：改用 IP `192.168.31.98`。想固定下来，在路由器里给板子做 DHCP 地址保留。
- **板上服务状态不对**：`ssh cat@192.168.31.98 'systemctl status smbd'`，日志用 `journalctl -u smbd`；共享登录情况用 `sudo smbstatus`。
- **推送被拒绝**（板上的历史和电脑对不上）：在板子上删掉 `~/lubancat-nas.git` 和 `~/lubancat-nas`，重跑 `board/apply.sh samba`。
- **板上的工作副本有未提交的改动**：`apply.sh` 不会覆盖它，会报错停下。到板子的 `~/lubancat-nas` 里处理掉这些改动再重跑。

## 设计说明

### 文件共享

- **共享目录**：接了硬盘是 `/srv/nas/disk`，也就是硬盘的根目录（NTFS 盘上没有属主和权限位，挂载时统一成 `cat`:`nas`、同组可写，见下面“硬盘”）；没接硬盘是板载存储上的 `/srv/nas/share`，属主 `cat`，属组 `nas`，权限 `2775`，里面新建的文件自动归属 `nas` 组、同组可写。网页应用的服务账号就在 `nas` 组里，所以读写的是同一个目录。
- **共享定义**：`files/nas-share.conf` 是模板，部署时把 `@@SMB_USER@@` 换成共享账号、`@@SHARE_DIR@@` 换成共享目录，写到板上的 `/etc/samba/smb.conf.d/nas-share.conf`。要改共享设置就改模板，再部署一次。模板里的 `veto files` 挡住了 NTFS 盘上的系统文件夹（`$RECYCLE.BIN`、`System Volume Information`）：共享里既看不到，按名字也进不去。
- **主配置**：`/etc/samba/smb.conf` 只在文件末尾加两行（一行标记、一行 `include`），其余保持系统默认。必须放在末尾：被包含的文件里有 `[share]` 段，插在 `[global]` 开头会把原来的全局设置划进这个段，使它们失效。
- **密码怎么送到板子**：`apply.sh` 把账号和密码经 SSH 的标准输入交给板端脚本，板上不存文件，命令行和进程列表里也看不到。`10-samba.sh` 先试着用这个密码登录共享，能登录就不动，不能登录才设置。
- **在板子上手工运行**：`sudo -n bash ~/lubancat-nas/board/10-samba.sh`，按提示输入账号密码。
- **卸载时 avahi 要用 `disable --now`**：avahi 被停掉后，系统里的 D-Bus 客户端会马上请求它并把它重新拉起，单独 `stop` 停不住。

### 网页应用

- **板上有哪些东西**：程序 `/usr/local/bin/nasweb`；配置 `/etc/nasweb/config.json`（`root:nas`，`0640`，只存密码的哈希，不设密码时这一项是空的）；证书 `/etc/nasweb/certs/`（`ca.crt`、`ca.key`、`server.crt`、`server.key`）；数据目录 `/var/lib/nasweb`（缩略图缓存——最多 512 MB，会话记录）；系统账号 `nasweb`（属组 `nas`，不能用来登录）；服务 `nasweb.service`，监听 80 和 443；软件包 `libheif-examples`（里面的 `heif-convert`，把 iPhone 拍的 HEIC 照片转成 JPEG 给网页看；卸载、回滚都保留它）。没有回收站目录（以前的版本有，在硬盘上的 `.trash` 或板载存储上的 `/srv/nas/.trash`）。
- **和 Samba 保持一致**：服务用 `nasweb` 账号、`nas` 组运行，`UMask=0002`，所以经网页新建的文件是 `0664`、属组 `nas`，和 Samba 建的一样；硬盘上的文件权限由挂载参数统一决定，两边一样。
- **服务收紧了权限**：除了 `/srv/nas`（共享目录在它下面）和数据目录，文件系统对它只读；只给了绑定 80、443 端口所需的那一个能力。
- **证书**：第一次部署时生成一个 CA（10 年）和一张服务器证书。服务器证书有效期 825 天（苹果的规定），名字含主机名、`lubancat.local`、`localhost`，地址含板子当前的 IP。板子的名字或 IP 变了、或者证书剩不到 30 天，再部署一次会重新签；手机上装的 CA 不用重装。CA 只在第一次生成，不要删 `ca.key`。
- **不设密码是怎么回事**：配置里 `password_hash` 留空就是不设密码。这时所有接口都不要求登录，登录接口谁来都成功；`/api/me` 多一项 `password: false`，前端据此不显示“退出登录”。只在家庭局域网里这样用。
- **重复部署不重启服务**：密码没变就沿用配置里原来的哈希，配置文件不重写，服务不重启。部署脚本用 `nasweb verify` 判断密码有没有变。
- **可安装与缓存**：前端是手写的清单和 Service Worker，没有用 workbox。Service Worker 的缓存名带构建版本，更新前端后旧缓存会被清掉。
- **在板子上手工运行**：`sudo -n bash ~/lubancat-nas/board/30-webapp.sh ~/nasweb-upload/nasweb.new`，按提示输入。
- **在网页里改文本是怎么保存的**：先把新内容写进同目录下以点开头、以 `.part` 结尾的临时文件，再改名替换原文件，写到一半出错时原文件不变。保存时带着“开始编辑时文件的修改时间”，和硬盘上的对不上（别处改过了）就不保存。在 NTFS 硬盘上，原文件被电脑上的程序开着时也能替换：驱动把旧的一份挪到 `.fuse_hidden…` 名下，网页里不显示，电脑松手以后自动消失。

### 硬盘

- **挂载**：`25-disk.sh` 按 UUID 找到分区，在 `/etc/fstab` 末尾加两行（一行标记、一行挂载项），开机时由 systemd 挂载。选项是 `nofail`（盘不在时照常启动）、`x-systemd.device-timeout=15`（盘不在时最多等 15 秒，不拖慢开机）、`uid=<共享账号>,gid=nas,umask=0002`（NTFS 没有属主和权限位，统一指定成共享账号所有、`nas` 组、同组可写）。用的驱动是 ntfs-3g，可以读写 Windows 格式的硬盘。
- **没用按需挂载**：计划里本来要用 `x-systemd.automount`，部署时才发现这块板子的内核（4.19.232）没编译 autofs，用不了。改成开机直接挂载。硬盘是常插着的，使用上没有差别。
- **挂载超时放宽到 120 秒**：这块板子的系统在 `/etc/systemd/system.conf` 里把服务的默认超时设成了 10 秒。机械硬盘从待机唤醒、或者盘上次在 Windows 里没有“安全弹出”需要 ntfs-3g 先修复时，挂载要十几秒，10 秒不够用（部署时遇到过一次，挂到一半被终止）。所以给这个挂载单元单独加了一个 drop-in（`files/nas-disk-mount-timeout.conf`）。
- **挂载点设成不可改动**：`/srv/nas/disk` 加了 `chattr +i`。盘没挂上时谁也往这个空目录里写不了，不会把只有 7GB 的板载存储写满。
- **只能插 USB 2.0 口**：硬盘接在这块板子的 USB 3.0 口上会反复掉线。脚本发现硬盘在 USB 3.0 总线上会直接报错，提示换口。
- **旧的回收站目录怎么处理**：网页应用以前有回收站，放在硬盘上的 `.trash`。本人出于隐私要求去掉“最近”和“回收站”以后，`30-webapp.sh` 部署时看到这个目录（还有更早以前板载存储上的 `/srv/nas/.trash`）：是空的就删掉；里面还有以前删掉的文件就不动，只打印一句提醒，确认不要了可以手动 `sudo rm -r` 删掉。没清掉的 `.trash` 在网页里照旧不显示。
- **NTFS 上有两件事做不到**：网页应用改不了文件的权限，也指定不了文件的修改时间（只有文件的主人，也就是共享账号，可以）。所以上传完设权限这一步在硬盘上会被拒绝，程序当成没事；代价是网页上传的文件不保留原来的时间。
- **开机顺序**：`nasweb.service` 里有 `After=srv-nas-disk.mount`，开机时等硬盘挂好再启动；没配硬盘时没有这个单元，这一项不起作用。

### 网口限速

- **做法**：装一个 NetworkManager 的事件脚本（`/etc/NetworkManager/dispatcher.d/50-nas-link-speed`），eth0 每次连上以后把宣告的速率收窄到 10/100。不改 NetworkManager 的连接配置，也不碰别的网卡。
- **为什么不是强制 100Mbps**：关闭自协商去强制速率时，对端（路由器）用并行检测只能认出半双工，两边双工不一致，实测速度减半。保持自协商、只收窄宣告的速率，两边才都是 100Mbps 全双工。
- **为什么用事件脚本**：NetworkManager 没有配置“宣告哪些速率”的选项，而且每次激活连接都会把它恢复成全部速率，只能在连上以后再改一次。
- **这是板子网络的固定设置，不是网盘的一部分**：这块板子接的网线在千兆下丢包严重，本人决定不换线、一直用 100Mbps。所以 `uninstall` 不动它；它是装在板子系统里的，重刷系统后要重新执行 `board/apply.sh net-100m`。
