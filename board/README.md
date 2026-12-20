# 鲁班猫家庭网盘：局域网文件共享

把鲁班猫 1N 上的 `/srv/nas/share` 以共享名 `share` 共享给家里局域网里的设备（Windows、macOS、手机、电视盒子）。账号是板子上的系统用户 `cat`，密码是一个单独的 Samba 密码（和系统登录密码无关）。设备可以用 `lubancat.local` 这个名字找到板子。

为什么做、方案怎么定的见[计划](../doc/plans/records/20261220_lubancat1n_lan_fileshare.md)；实现过程和验收结果见[实现报告](../doc/plans/records/20261220_lubancat1n_lan_fileshare_plan/implementation.md)。

## 文件

| 文件 | 在哪里运行 | 作用 |
|---|---|---|
| `apply.sh` | 电脑 | 入口：把仓库的当前提交同步到板子，再执行一个板端脚本 |
| `10-samba.sh` | 板子 | 安装并配置 Samba 与 Avahi；可重复执行 |
| `uninstall.sh` | 板子 | 回滚：停用服务、移除共享配置 |
| `files/nas-share.conf` | — | 共享定义的模板 |
| `board.env.example` | 电脑 | 板子地址和密码的样例；真实值放 `board.env`（不进 git） |

## 部署

1. 让电脑能 SSH 到板子。建议先把电脑的公钥装到板子的 `cat` 账号下，之后不用每次输密码：
   `ssh-copy-id cat@192.168.31.98`
2. 准备配置：`cp board/board.env.example board/board.env`，填好板子地址和想用的共享密码。
3. 提交要部署的改动，然后在电脑上执行：

   ```bash
   board/apply.sh samba
   ```

注意：

- **只有已经提交的内容会被部署。** 没提交的改动不会上板。
- 第一次执行会在板子上装 git，并建两份仓库副本：`~/lubancat-nas.git`（裸仓库，接收推送）和 `~/lubancat-nas`（工作副本，脚本从这里运行）。电脑这边会多一个名叫 `board` 的远端，指向板上的裸仓库。它只是局域网内电脑到板子的同步通道，不是项目的远端仓库。
- 可以重复执行。已经是目标状态时，最后会打印“已是目标状态，无需改动”。
- 板子重刷系统后，从第 1 步重来即可。

## 改密码

改 `board/board.env` 里的 `SMB_PASSWORD`，再执行一次 `board/apply.sh samba`。各设备上保存的旧密码会失效，需要重新输入。

## 回滚

```bash
board/apply.sh uninstall
```

停止并取消开机自启 `smbd`、`nmbd`、`avahi-daemon`，移除共享配置和主配置里的 `include`。共享目录里的文件、已安装的软件包、用户组 `nas` 和两份仓库副本都保留。之后执行 `board/apply.sh samba` 可以恢复。

## 验收

下文用 `<密码>` 代表 `board.env` 里的 `SMB_PASSWORD`。标着“cmd”的命令要在 Windows 的命令提示符或 PowerShell 里执行：Git Bash 会把开头的 `\\` 折叠成单个 `\`，导致“系统错误 67”。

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

重启后 S1、S2、S4 仍然通过，说明开机自启正常。

## 各设备怎么连接

Windows 已在真机上验证；其余设备的步骤是标准的 SMB 连接方法，这次没有真机可试，如果连不上先看下面的“排错”。

- **Windows**：资源管理器地址栏输入 `\\lubancat.local\share`（解析不了就用 `\\192.168.31.98\share`），输入账号 `cat` 和共享密码。想每次开机自动出现：cmd 里 `net use Z: \\192.168.31.98\share /user:cat <密码> /persistent:yes`。
- **macOS**：Finder → 菜单“前往” → “连接服务器”（⌘K），输入 `smb://lubancat.local/share`，选“注册用户”，填账号密码。
- **iPhone / iPad**：自带的“文件”App → 右上角“…” → “连接服务器”，输入 `smb://lubancat.local`。
- **安卓**：系统自带文件管理多数不支持 SMB，用一个支持 SMB 的文件管理器（例如 CX 文件管理器、Solid Explorer、X-plore），添加“远程存储 / SMB”，主机填 `192.168.31.98`（安卓不一定认 `.local` 名字）。
- **电视盒子**：在自带播放器或文件管理器里找“SMB / Samba / 局域网共享”，主机 `192.168.31.98`，共享名 `share`。

## 排错

- **`lubancat.local` 解析不到**：改用 IP `192.168.31.98`。板子的 IP 由路由器分配，可能会变；想固定下来，在路由器里给板子做 DHCP 地址保留，并把 `board.env` 的 `BOARD_HOST` 改成固定的 IP。
- **板上服务状态不对**：`ssh cat@192.168.31.98 'systemctl status smbd'`，日志用 `journalctl -u smbd`；共享登录情况用 `sudo smbstatus`。
- **推送被拒绝**（板上的历史和电脑对不上）：在板子上删掉 `~/lubancat-nas.git` 和 `~/lubancat-nas`，重跑 `board/apply.sh samba`。
- **板上的工作副本有未提交的改动**：`apply.sh` 不会覆盖它，会报错停下。到板子的 `~/lubancat-nas` 里处理掉这些改动再重跑。

## 设计说明

- **共享目录**：`/srv/nas/share`，属主 `cat`，属组 `nas`，权限 `2775`。目录里新建的文件自动归属 `nas` 组、同组可写。以后的网页应用让服务账号加入 `nas` 组，就能读写同一个目录。
- **共享定义**：`files/nas-share.conf` 是模板，部署时把 `@@SMB_USER@@` 换成共享账号，写到板上的 `/etc/samba/smb.conf.d/nas-share.conf`。要改共享设置就改模板，再部署一次。
- **主配置**：`/etc/samba/smb.conf` 只在文件末尾加两行（一行标记、一行 `include`），其余保持系统默认。必须放在末尾：被包含的文件里有 `[share]` 段，插在 `[global]` 开头会把原来的全局设置划进这个段，使它们失效。
- **密码怎么送到板子**：`apply.sh` 把账号和密码经 SSH 的标准输入交给 `10-samba.sh`，板上不存文件，命令行和进程列表里也看不到。`10-samba.sh` 先试着用这个密码登录共享，能登录就不动，不能登录才设置。
- **在板子上手工运行**：`sudo -n bash ~/lubancat-nas/board/10-samba.sh`，按提示输入账号密码。
- **卸载时 avahi 要用 `disable --now`**：avahi 被停掉后，系统里的 D-Bus 客户端会马上请求它并把它重新拉起，单独 `stop` 停不住。
