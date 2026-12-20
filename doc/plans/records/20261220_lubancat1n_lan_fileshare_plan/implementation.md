# 实现报告：野火鲁班猫 1N 局域网文件共享（eMMC 起步）

- 计划：`doc/plans/records/20261220_lubancat1n_lan_fileshare.md`（提交 `fc2dcc4`，现已置 Done）
- 日期：2026-12-20
- 板子：鲁班猫 1N，Ubuntu 20.04.6，IP 192.168.31.98

## 做了什么

**结论：文件共享已经在板子上跑起来，可以从家里的 Windows 电脑按 `\\lubancat.local\share` 读写；部署脚本可重复执行、可回滚；验收检查全部通过（R3 在 18:53 重启板子后补做）。**

功能点与验收检查的对应：

| 验收 ID | 检查内容 | 结果 | 证据（实测输出节选） |
|---|---|---|---|
| S1 | 三个服务在运行 | 通过 | `active` ×3 |
| S2 | 能列出共享 | 通过 | `share  Disk  LubanCat NAS share` |
| S3 | 从 Windows 写入、板上读回、删除 | 通过 | 板上 `cat /srv/nas/share/acceptance-s3.txt` 得到同样内容；`stat` 为 `cat:nas:664`；删除后两边都看不到 |
| S4 | 用 `lubancat.local` 找到板子 | 通过 | `ping` 有回复，来自 `fe80::b274:f2ed:ac0a:bc58`（板上 eth0 的地址）；`net use \\lubancat.local\share` 成功 |
| S5 | 错误密码被拒（预期 FAIL） | 通过 | `session setup failed: NT_STATUS_LOGON_FAILURE`，退出码 1 |
| S6 | 匿名访问被拒（预期 FAIL） | 通过 | `tree connect failed: NT_STATUS_ACCESS_DENIED`，退出码 1，没有列出文件 |
| S7 | 开机自启 | 通过 | `enabled` ×4（smbd、nmbd、avahi-daemon、avahi-daemon.socket） |
| G1 | 板上跑的就是仓库里的提交 | 通过 | 两边 `rev-parse HEAD` 都是 `b1edf66…`（当次部署的提交） |
| R1 | 重复执行无改动 | 通过 | 连续两次都是“已是目标状态，无需改动。” |
| R2 | 回滚再恢复，文件保留 | 通过 | 卸载后 `inactive` ×4、`disabled` ×4、主配置里的标记行 0、共享配置已删；重新部署后 S1、S2、S7 通过，`keep-r2.txt` 还在 |
| R3 | 重启后仍可用 | 通过 | 2026-12-20 18:53 经本人同意重启板子（`uptime -s` 从 14:09:01 变为 18:53:04），约 20 秒后恢复联网；S1 `active` ×3、S7 `enabled` ×4、S2 列出 `share`、S4 `ping lubancat.local` 有回复、G1 两边提交号相同 |

计划之外加做的检查：

| 检查 | 结果 |
|---|---|
| 没提交的改动不会上板：本地给 `10-samba.sh` 加一行注释不提交，执行部署，板上该文件里没有这一行 | 通过 |
| 不带参数、步骤名写错 | 打印用法，退出码 2 |
| 没有 `board.env` | 提示照样例填写，退出码 1，板子没有被改动 |
| `SMB_USER` 填了板上不存在的用户 | “错误：板子上没有系统用户 nosuchuser。”，退出码 1，板子没有被改动 |
| 改密码：改 `board.env` 里的密码再部署 | 新密码能登录，旧密码被拒；改回原密码再部署，原密码恢复可用 |
| 重复卸载 | 第二次不做任何动作，也不报错 |

实施前的对照（同样的检查在部署前跑的结果）：S1 三个 `inactive`；`smbclient`、`git` 都是 `command not found`；`ping lubancat.local` 提示找不到主机。

## 怎么实现的

电脑端只有一条命令：`board/apply.sh samba`。它先把仓库同步到板子，再在板子上执行 `10-samba.sh`。

```mermaid
sequenceDiagram
    participant U as 本人（电脑）
    participant A as apply.sh
    participant B as 板子（cat 账号）
    participant S as 10-samba.sh（root）
    U->>A: apply.sh samba
    A->>B: 没有 git 就装；没有裸仓库就建
    A->>B: git push 到板上的裸仓库（远端 board）
    B->>B: 工作副本快进到同一提交
    A->>S: sudo 执行工作副本里的 10-samba.sh，账号密码经标准输入送入
    S->>S: 装软件包、建用户组和目录、写配置、设服务、设密码、自检
    S-->>A: 退出码 0，打印“完成”或“无需改动”
    A-->>U: 执行完毕
```

板端脚本 `10-samba.sh` 分六步，每一步先看现状，已经是目标状态就跳过；只有真的改了东西，最后才打印“完成”，否则打印“无需改动”：

1. **软件包**：`samba`、`smbclient`、`avahi-daemon` 缺哪个装哪个。
2. **用户组和共享目录**：用户组 `nas`；`/srv/nas/share` 属主 `cat`、属组 `nas`、权限 `2775`。
3. **共享配置**：把模板里的 `@@SMB_USER@@` 换成共享账号，写到 `/etc/samba/smb.conf.d/nas-share.conf`；再在主配置 `/etc/samba/smb.conf` 末尾加一行标记和一行 `include`。内容和现有的一样就不动。
4. **服务**：`smbd`、`nmbd`、`avahi-daemon` 设为开机自启并启动；配置变过就重新加载 `smbd`。
5. **Samba 密码**：先用给定的账号密码试着登录共享并列目录。能登录就不动；不能登录才用 `smbpasswd` 设置，然后再试一次。
6. **自检**：三个服务都是 `active`、`testparm` 没有报错、能登录共享、共享列表里有 `share`。任何一项不过就带原因退出，退出码非零。

几个关键点：

- **账号密码怎么到板子上**：`apply.sh` 把 `SMB_USER`、`SMB_PASSWORD` 用 `printf %q` 写成两行，经 SSH 的标准输入交给板端脚本，板端脚本用 `. /dev/stdin` 读入。板上不落文件；板端脚本做自检时把账号密码写进 `mktemp` 建的临时文件交给 `smbclient -A`，脚本退出时删除，所以密码不出现在板子的命令行和进程列表里。
- **为什么 include 放在主配置末尾**：被包含的文件里有 `[share]` 段。如果插在 `[global]` 开头，原来的全局设置会被划进 `[share]` 段而失效（实测 Samba 日志出现一串 “Global parameter … found in service section!”）。放在末尾，主配置原有的三段都不受影响。
- **卸载时 avahi 的停法**：单独 `systemctl stop avahi-daemon` 停不住。板上的 D-Bus 客户端会马上请求 `org.freedesktop.Avahi`，systemd 通过激活别名把它重新拉起，反复几次还会触发启动限流。`systemctl disable --now avahi-daemon.socket avahi-daemon.service` 会先去掉这个别名再停，实测稳定。
- **推送被拒绝时不强行覆盖**：板上的历史和电脑对不上时 `git push` 会失败，`apply.sh` 报错并提示怎么处理。板上的工作副本有未提交的改动时，快进会失败，同样不覆盖。

## 落点

新增的文件（都在实施分支上，提交 `b1edf66`、`573c137`、`5632dd4`、`9b4b922` 和 README 那一次）：

| 文件 | 内容 |
|---|---|
| `board/apply.sh` | 电脑端入口。`ensure_repo`（`board/apply.sh:43`）保证板上有 git 和裸仓库；`sync_repo`（`board/apply.sh:59`）登记远端 `board`、推送、快进工作副本并核对提交号；`run_step`（`board/apply.sh:96`）把账号密码经标准输入送给板端脚本 |
| `board/10-samba.sh` | 板端部署。读账号密码（`board/10-samba.sh:27`）、`login_ok`（`board/10-samba.sh:48`）、六步：软件包（`:57`）、用户组和目录（`:69`）、共享配置（`:77`）、服务（`:98`）、密码（`:119`）、自检（`:126`） |
| `board/uninstall.sh` | 板端回滚。停用 smbd、nmbd（`board/uninstall.sh:16`）、avahi（`:23`）、移除 include（`:35`）和共享配置 |
| `board/files/nas-share.conf` | 共享定义模板 |
| `board/board.env.example` | 板子地址和密码的样例 |
| `board/README.md` | 部署、改密码、回滚、验收、各设备连接、排错、设计说明 |
| `.gitignore` | 忽略 `board/board.env` |
| `.gitattributes` | 脚本和配置固定 LF 换行 |

板子上由脚本生成的东西：`/srv/nas/share`、`/etc/samba/smb.conf.d/nas-share.conf`、`/etc/samba/smb.conf` 末尾两行、用户组 `nas`、`/home/cat/lubancat-nas.git`、`/home/cat/lubancat-nas`，软件包 `git`、`samba`、`smbclient`、`avahi-daemon`。

## 与计划的偏差

| 计划写的 | 实际做法 | 原因 |
|---|---|---|
| `smb.conf` 只在 `[global]` 段加两行 | 加在主配置**末尾** | 插在 `[global]` 开头会让原全局设置失效（见上文）。主配置其余内容不动这一点不变 |
| S2 期望“一行以 `share` 开头” | 按“共享名为 `share`、类型 `Disk`”判定 | `smbclient -L` 的输出每行以制表符开头，不是以 `share` 开头；判定的意思相同 |
| S3 的命令“在电脑上执行” | 必须在 cmd 或 PowerShell 里执行 | Git Bash 会把 `\\` 折叠成 `\`，报“系统错误 67”。这是执行环境问题，不是服务问题；README 已注明 |
| S4 期望“地址是板子的 IP” | Windows 把 `lubancat.local` 解析到板子的 IPv6 链路本地地址 | 回复确实来自板子（与板上 eth0 的地址一致）；另外用名字 `\\lubancat.local\share` 连接成功 |
| R2 期望卸载后“S1 变为 inactive” | 另外核对了 `avahi-daemon.socket` 也停止、四个单元都 `disabled`，并等 4 秒确认没有再被拉起 | 卸载中途发现 avahi 会被 D-Bus 拉起，所以多查了这一项 |

计划之外的改动：

- 电脑这边：把这台电脑的 SSH 公钥装进了板子 `/home/cat/.ssh/authorized_keys`（计划的第 1 步）；`~/.ssh/known_hosts` 里记下了板子的主机密钥；仓库多了一个远端 `board`。
- 板子这边：`apt-get update` 刷新了软件源列表。

## 怎么验证

1. 部署：`board/apply.sh samba`。第一次会打印“在板子上安装 git”“安装软件包：samba smbclient avahi-daemon”“创建用户组 nas”“建立共享目录 …”“写入 /etc/samba/smb.conf.d/nas-share.conf”“在 /etc/samba/smb.conf 末尾加入 include”“设置 cat 的 Samba 密码”，最后是“完成：共享 share 已就绪。”。再执行一次只打印“已是目标状态，无需改动。”。
2. 验收检查的命令和期望结果见 `board/README.md` 的“验收”一节，与计划的 S1–S7、G1、R1、R2 一致。
3. 回滚：`board/apply.sh uninstall` 后 `systemctl is-active smbd nmbd avahi-daemon` 三行 `inactive`；`grep -c lubancat-nas /etc/samba/smb.conf` 为 0；`testparm -s` 显示 `Loaded services file OK.`，只剩系统原有的 `[global]`、`[printers]`、`[print$]` 三段。
4. G1 要在部署之后比对。板上的工作副本停在上一次部署的提交，电脑上后来的提交要到下一次 `board/apply.sh` 才会上板，所以电脑提交了新内容、还没部署时两边会不一致，这是正常的。

## 遗留

- **只有 Windows 做了真机验证**：macOS、iPhone、安卓、电视盒子的连接步骤写进了 README，是标准的 SMB 连接方法，但没有真机试过。
- **镜像自带的 FTP 服务（vsftpd，21 端口）还在运行**：计划里定了本计划不动它，要停用请另行决定。
- **SMB 协议版本保持系统默认**，没有收紧到 SMB2 以上。家里如果有很老的设备需要 SMB1 不受影响；想收紧可以在 `files/nas-share.conf` 之外改主配置，需要先改计划。
- **板子的 IP 由路由器分配**，目前是 192.168.31.98。IP 变了要改 `board/board.env`，各设备也建议用 `lubancat.local` 连接；想彻底固定下来，在路由器里做 DHCP 地址保留。
- **板上的仓库副本靠电脑推送更新**。以后接入真正的远端仓库（GitHub、Gitee 等）时，远端 `board` 可以保留，互不影响。
