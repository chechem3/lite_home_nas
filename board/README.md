# 鲁班猫家庭网盘：局域网文件共享与 Web 应用

鲁班猫 1N 上的 `/srv/nas/share` 是家里共用的存储目录，有两种用法，读写的是同一批文件：

- **文件共享**：用 Samba 以共享名 `share` 共享给 Windows、macOS、手机、电视盒子，设备可以用 `lubancat.local` 这个名字找到板子。
- **网页应用**：浏览器打开 `https://192.168.31.98`（或 `http://192.168.31.98`），手机优先的界面，能浏览、搜索、上传、下载、预览、整理文件，有回收站，还能添加到手机主屏幕当独立应用用。

两边共用一个账号：账号名是板子上的系统用户 `cat`，密码是一个单独的密码（和系统登录密码无关，下文叫“共享密码”）。网页应用登录用的也是它。

为什么做、方案怎么定的见两份计划：[文件共享](../doc/plans/records/20261220_lubancat1n_lan_fileshare.md)、[Web 应用](../doc/plans/records/20261220_lubancat1n_webapp.md)。实现过程和测试结果见对应的实现报告：[文件共享](../doc/plans/records/20261220_lubancat1n_lan_fileshare_plan/implementation.md)、[Web 应用](../doc/plans/records/20261220_lubancat1n_webapp_plan/implementation.md)。网页应用本身的开发说明在 [webapp/README.md](../webapp/README.md)。

## 文件

| 文件 | 在哪里运行 | 作用 |
|---|---|---|
| `apply.sh` | 电脑 | 入口：把仓库的当前提交同步到板子，再执行一个板端脚本 |
| `10-samba.sh` | 板子 | 安装并配置 Samba 与 Avahi；可重复执行 |
| `30-webapp.sh` | 板子 | 安装并配置网页应用 nasweb（账号、程序、证书、服务）；可重复执行 |
| `20-link.sh` | 板子 | 网口限速到 100Mbps 或恢复；可重复执行 |
| `uninstall.sh` | 板子 | 回滚：停用服务、移除配置（网口限速不受影响） |
| `files/nas-share.conf` | — | 共享定义的模板 |
| `files/nasweb.service`、`files/nasweb-config.json` | — | 网页应用的 systemd 单元和配置模板 |
| `files/nas-link-speed.sh` | — | 网口限速用的 NetworkManager 事件脚本 |
| `board.env.example` | 电脑 | 板子地址和密码的样例；真实值放 `board.env`（不进 git） |

## 部署

1. 让电脑能 SSH 到板子。建议先把电脑的公钥装到板子的 `cat` 账号下，之后不用每次输密码：
   `ssh-copy-id cat@192.168.31.98`
2. 准备配置：`cp board/board.env.example board/board.env`，填好板子地址和想用的共享密码。
3. 提交要部署的改动，然后在电脑上执行：

   ```bash
   board/apply.sh samba      # 文件共享（第一次会在板子上装 git、建好仓库副本）
   webapp/build.sh           # 编译网页应用（电脑上要有 Go 和 Node.js，见 webapp/README.md）
   board/apply.sh webapp     # 网页应用
   board/apply.sh net-100m   # 网口限速到 100Mbps：这块板子的网线用千兆会丢包，不做的网页会慢得没法用
   ```

注意：

- **只有已经提交的内容会被部署。** 没提交的改动不会上板。
- 第一次执行会在板子上装 git，并建两份仓库副本：`~/lubancat-nas.git`（裸仓库，接收推送）和 `~/lubancat-nas`（工作副本，脚本从这里运行）。电脑这边会多一个名叫 `board` 的远端，指向板上的裸仓库。它只是局域网内电脑到板子的同步通道，不是项目的远端仓库。
- 网页应用的可执行文件是编译出来的，不进 git，部署时用 scp 传到板子。
- 每一步都可以重复执行。已经是目标状态时，最后会打印“已是目标状态，无需改动”。
- 必须先部署文件共享，再部署网页应用：网页应用用的是文件共享建的用户组 `nas` 和共享目录。
- 板子重刷系统后，从第 1 步重来即可。

## 改密码

改 `board/board.env` 里的 `SMB_PASSWORD`，再各执行一次 `board/apply.sh samba` 和 `board/apply.sh webapp`。各设备上保存的旧密码会失效，需要重新输入；网页应用里已经登录的也要重新登录。

## 在手机上用网页应用

浏览器打开 `https://192.168.31.98`，输入共享密码。要把它像 App 一样放到主屏幕：

1. **安装板子的证书**（只需要一次）：在应用里进“设置 → 安装到主屏幕 → 查看方法”，按里面的分步指引做；或者直接用浏览器打开 `https://192.168.31.98/ca.crt` 下载证书，再到系统设置里把它装成 CA 证书并信任。安卓和 iPhone 的菜单路径不完全一样，应用里的指引页面写了两种。
2. **添加到主屏幕**：安卓用 Chrome 打开 `https://192.168.31.98`，菜单里选“安装应用”或“添加到主屏幕”；iPhone 用 Safari 的“分享 → 添加到主屏幕”。支持一键安装的浏览器，应用的设置页上会直接出现“安装到主屏幕”按钮。

装好以后是一个全屏的独立应用，断网时也能打开页面外壳。两点要知道：

- 安卓上 Chrome 只在有有效证书的 HTTPS 页面上提供安装，所以第 1 步不能省；不装证书也能用 `http://` 访问，功能齐全，只是不能安装成应用。
- 主屏幕上的应用记住的是安装时的地址。板子的 IP 由路由器分配，可能会变，建议在路由器里给板子做 DHCP 地址保留。

## 回滚

```bash
board/apply.sh uninstall
```

停止并取消开机自启 `nasweb`、`smbd`、`nmbd`、`avahi-daemon`，移除共享配置和主配置里的 `include`。网口限速是板子网络的固定设置，不属于这次回滚，保持不变。共享目录里的文件、已安装的软件包、用户组 `nas`、两份仓库副本都保留。网页应用的程序、配置、证书、运行账号和缩略图缓存也都保留。之后依次执行 `board/apply.sh samba`、`board/apply.sh webapp` 可以恢复。

## 验收

下文用 `<密码>` 代表 `board.env` 里的 `SMB_PASSWORD`。标着“cmd”的命令要在 Windows 的命令提示符或 PowerShell 里执行：Git Bash 会把开头的 `\\` 折叠成单个 `\`，导致“系统错误 67”。

文件共享：

| ID | 检查 | 期望 |
|---|---|---|
| S1 | `ssh cat@192.168.31.98 'systemctl is-active smbd nmbd avahi-daemon'` | 三行 `active` |
| S2 | `ssh cat@192.168.31.98 "smbclient -L localhost -U 'cat%<密码>'"` | 列表里有一行共享名 `share`、类型 `Disk` |
| S3 | cmd：`net use \\192.168.31.98\share /user:cat <密码>`，往里写一个文本文件；板上 `stat -c %U:%G:%a /srv/nas/share/<文件名>`；最后删除文件，cmd：`net use \\192.168.31.98\share /delete` | 写入成功；板上是 `cat:nas:664`；删除后两边都看不到 |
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
| W6 | 网页里新建文件夹、上传一个文件、改名；板上 `stat -c %U:%G:%a /srv/nas/share/<文件名>`；删除后到回收站里恢复 | 每一步成功；文件是 `nasweb:nas:664`；恢复后回到原处 |
| W7 | 两边互通：资源管理器往 `\\192.168.31.98\share` 里放一张图片，网页里能看到并有缩略图；网页上传的文件，资源管理器里能打开 | 两边都能看到并读到对方的文件 |
| W8 | 网页里上传一个较大的文件，中途让它出错（比如暂时断开电脑或手机的网络再连上），等它自动重试或点重试；传完后打开文件 | 接着已经传的部分继续，传完后文件完好 |
| W9 | 网页里点开一个视频拖动进度条 | 能跳到中间播放 |
| W10（预期 FAIL） | 越界：`curl -sk -b /tmp/jar -o /dev/null -w '%{http_code}' "$base/api/raw?path=../../etc/passwd"` | `400`，不返回文件内容 |
| W11 | 多选几个文件（或一个文件夹）点“下载” | 得到一个 zip，解压出来就是选中的文件 |
| W12 | 网页里的搜索框输入文件名；“最近”页面 | 搜得到子目录里的文件；最近按修改时间从新到旧 |
| W13 | `ssh cat@192.168.31.98 "sudo openssl x509 -in /etc/nasweb/certs/server.crt -noout -dates -ext subjectAltName"`；`sudo openssl verify -CAfile /etc/nasweb/certs/ca.crt /etc/nasweb/certs/server.crt` | SAN 含 `DNS:lubancat.local` 和板子的 IP；有效期不超过 825 天；`OK` |
| W14 | 手机 Chrome 打开 `$base`，浏览器菜单里出现“安装应用”；`curl -sk -I $base/sw.js` 里有 `Service-Worker-Allowed: /` | 能安装到主屏幕 |

自动化测试（在电脑上执行）：`webapp/build.sh` 会跑 Go 测试和前端单元测试；端到端测试见 [webapp/README.md](../webapp/README.md#测试)。

| ID | 检查 | 期望 |
|---|---|---|
| T3 | `cd webapp/frontend && npm run test:e2e` | 全部通过 |
| T4 | `cd webapp/e2e && E2E_BASE_URL=$base E2E_PASSWORD='<密码>' npm test` | 全部通过 |
| R1 | 不重新编译，连续两次 `board/apply.sh webapp` | 第二次输出“无需改动” |
| R2 | `board/apply.sh uninstall` 后 `ssh cat@192.168.31.98 'systemctl is-active nasweb'`；再 `board/apply.sh samba`、`board/apply.sh webapp` | `inactive`；文件共享和网页应用都恢复，共享目录里的文件还在 |

两个服务重启后仍然通过，说明开机自启正常。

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
- **网页登录不了**：密码就是 `board.env` 里的 `SMB_PASSWORD`；改过的话两个部署步骤都要重跑。连续输错 5 次要等几秒才能再试。
- **板子的 IP 变了**：`board.env` 的 `BOARD_HOST` 改成新地址；再执行一次 `board/apply.sh webapp` 会给新地址重新签证书。主屏幕上用旧地址安装的应用要删掉重装。
- **nasweb 起不来**：`ssh cat@192.168.31.98 'systemctl status nasweb; journalctl -u nasweb -n 30'`。常见原因是还没部署文件共享（没有用户组 `nas`），或者 80、443 端口被别的程序占了。
- **`lubancat.local` 解析不到**：改用 IP `192.168.31.98`。想固定下来，在路由器里给板子做 DHCP 地址保留。
- **板上服务状态不对**：`ssh cat@192.168.31.98 'systemctl status smbd'`，日志用 `journalctl -u smbd`；共享登录情况用 `sudo smbstatus`。
- **推送被拒绝**（板上的历史和电脑对不上）：在板子上删掉 `~/lubancat-nas.git` 和 `~/lubancat-nas`，重跑 `board/apply.sh samba`。
- **板上的工作副本有未提交的改动**：`apply.sh` 不会覆盖它，会报错停下。到板子的 `~/lubancat-nas` 里处理掉这些改动再重跑。

## 设计说明

### 文件共享

- **共享目录**：`/srv/nas/share`，属主 `cat`，属组 `nas`，权限 `2775`。目录里新建的文件自动归属 `nas` 组、同组可写。网页应用的服务账号就在 `nas` 组里，所以读写的是同一个目录。
- **共享定义**：`files/nas-share.conf` 是模板，部署时把 `@@SMB_USER@@` 换成共享账号，写到板上的 `/etc/samba/smb.conf.d/nas-share.conf`。要改共享设置就改模板，再部署一次。
- **主配置**：`/etc/samba/smb.conf` 只在文件末尾加两行（一行标记、一行 `include`），其余保持系统默认。必须放在末尾：被包含的文件里有 `[share]` 段，插在 `[global]` 开头会把原来的全局设置划进这个段，使它们失效。
- **密码怎么送到板子**：`apply.sh` 把账号和密码经 SSH 的标准输入交给板端脚本，板上不存文件，命令行和进程列表里也看不到。`10-samba.sh` 先试着用这个密码登录共享，能登录就不动，不能登录才设置。
- **在板子上手工运行**：`sudo -n bash ~/lubancat-nas/board/10-samba.sh`，按提示输入账号密码。
- **卸载时 avahi 要用 `disable --now`**：avahi 被停掉后，系统里的 D-Bus 客户端会马上请求它并把它重新拉起，单独 `stop` 停不住。

### 网页应用

- **板上有哪些东西**：程序 `/usr/local/bin/nasweb`；配置 `/etc/nasweb/config.json`（`root:nas`，`0640`，只存密码的哈希）；证书 `/etc/nasweb/certs/`（`ca.crt`、`ca.key`、`server.crt`、`server.key`）；数据目录 `/var/lib/nasweb`（缩略图缓存、会话记录）；回收站 `/srv/nas/.trash`；系统账号 `nasweb`（属组 `nas`，不能用来登录）；服务 `nasweb.service`，监听 80 和 443。
- **和 Samba 保持一致**：服务用 `nasweb` 账号、`nas` 组运行，`UMask=0002`，所以经网页新建的文件是 `0664`、属组 `nas`，和 Samba 建的一样。回收站放在共享目录外面，Samba 那边看不到；删除就是改名，不搬数据。
- **服务收紧了权限**：除了共享目录、回收站和数据目录，文件系统对它只读；只给了绑定 80、443 端口所需的那一个能力。
- **证书**：第一次部署时生成一个 CA（10 年）和一张服务器证书。服务器证书有效期 825 天（苹果的规定），名字含主机名、`lubancat.local`、`localhost`，地址含板子当前的 IP。板子的名字或 IP 变了、或者证书剩不到 30 天，再部署一次会重新签；手机上装的 CA 不用重装。CA 只在第一次生成，不要删 `ca.key`。
- **重复部署不重启服务**：密码没变就沿用配置里原来的哈希，配置文件不重写，服务不重启。部署脚本用 `nasweb verify` 判断密码有没有变。
- **可安装与缓存**：前端是手写的清单和 Service Worker，没有用 workbox。Service Worker 的缓存名带构建版本，更新前端后旧缓存会被清掉。
- **在板子上手工运行**：`sudo -n bash ~/lubancat-nas/board/30-webapp.sh ~/nasweb-upload/nasweb.new`，按提示输入。

### 网口限速

- **做法**：装一个 NetworkManager 的事件脚本（`/etc/NetworkManager/dispatcher.d/50-nas-link-speed`），eth0 每次连上以后把宣告的速率收窄到 10/100。不改 NetworkManager 的连接配置，也不碰别的网卡。
- **为什么不是强制 100Mbps**：关闭自协商去强制速率时，对端（路由器）用并行检测只能认出半双工，两边双工不一致，实测速度减半。保持自协商、只收窄宣告的速率，两边才都是 100Mbps 全双工。
- **为什么用事件脚本**：NetworkManager 没有配置“宣告哪些速率”的选项，而且每次激活连接都会把它恢复成全部速率，只能在连上以后再改一次。
- **这是板子网络的固定设置，不是网盘的一部分**：这块板子接的网线在千兆下丢包严重，本人决定不换线、一直用 100Mbps。所以 `uninstall` 不动它；它是装在板子系统里的，重刷系统后要重新执行 `board/apply.sh net-100m`。
