---
title: 野火鲁班猫 1N：局域网文件共享（eMMC 起步）
summary: 在现有 Ubuntu 系统上用 Samba 开出局域网文件共享，先放在板载 eMMC 上；部署脚本进仓库，电脑和板子用同一个 Git 项目，可重复执行、可回滚
status: Done            # Idea / Draft / Locked / Done
class: M              # S / M / L（成稿时填）
type:                 # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: [board]
requirements: []
tracker: pending
mr: 无（本地仓库，无远端，无 MR/PR）
---

## Why

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接；句尾有语音输入产生的杂字，引用时省略）：

> 只需要在家里局域网就可以，是轻量的。

> 关于搭服务器，我们先做文件共享，你先用板载的 eMMC 硬盘把它开起来。然后这个家庭云服务器安装好程序之后，还需要设计一个网页，能够从网页上去查看文件等内容

> 第一步：先做服务器还有网页。
> 第二步：再修固态，再修 USB 硬盘的问题。

> 在本地的当前工作目录里，你可以用 Git 去管理。在这台 Windows 电脑上初始化一个 Git，让两边和鲁班猫那边使用相同的 Git 项目去管理。至于后续推送到远端的实现，就推到后面再说吧
> 其他的没有问题，批准

- 目标：把鲁班猫 1N 做成家庭局域网里的文件服务器，家里的人能存取文件。
- 已定：只在局域网内访问；要轻量；先做文件共享；先放在板载 eMMC 上；电脑和板子用同一个 Git 项目管理。
- 本人随后说明网页要自己好好设计、可安装到手机主屏幕，所以网页部分另开计划 `lubancat1n_webapp`；本计划只做文件共享。
- 第二步（固态、USB 硬盘）不在本计划内，另开计划。
- 背景材料：`doc/research/202612201356_鲁班猫1N家庭网盘方案调研.md`（下文记作 [R]）。

## Ideas and options

本人点名的：

- 先做文件共享，用板载 eMMC 把它开起来。
- 电脑和板子用同一个 Git 项目管理；推送到远端仓库以后再说。

调研里与本计划相关的候选（见 [R] 第 2 节）：

- Samba：现有系统直接从软件源安装。
- CasaOS：基于 Docker，野火官方教程路径，较重。
- OpenMediaVault：需要换刷 Debian 镜像。

把仓库放到板子上的做法：

- 电脑经 SSH 直接推到板子上的裸仓库（选用）。
- 每次先打包（`git bundle`）再拷到板子：不依赖任何远端配置，但每次同步要多做几步。

## Decision

已由本人定下的：

1. **只在家庭局域网内访问，方案要轻量。** 不做外网访问，不装 Docker，不换系统。
2. **本计划只做文件共享。** 网页应用另开计划 `lubancat1n_webapp`；固态和 USB 硬盘的问题也另开计划。
3. **电脑和板子用同一个 Git 项目管理。** 这台电脑的工作目录已经是 Git 仓库（2026-12-20 建立）；板子上也放同一个项目。接入远端仓库（GitHub、Gitee 一类）按本人说的以后再做，本计划不做。

以下各项按建议答案成稿，本人已于 2026-12-20 批准：

4. **文件共享用 Samba（SMB 协议）。** 理由：Windows、macOS、安卓手机和大部分电视盒子都原生支持“网上邻居”式的 SMB 共享，不用在每台设备上装软件；Ubuntu 软件源里就有，板子上实测候选版本是 2:4.15.13 [P2]。备选 NFS：只对 Linux 和部分播放器方便，家里的 Windows 和手机用起来麻烦。
5. **共享目录 `/srv/nas/share`，共享名 `share`，可读写，不允许匿名访问。** 共享账号复用板子上已有的系统用户 `cat`，另设一个 Samba 密码（Samba 的密码和系统登录密码是两套）。目录固定在这个路径，是为了以后接上硬盘时把硬盘挂载到同一路径即可，客户端不用改。备选“任何人免密码可写”：省事，但局域网里任何设备都能删文件，不建议。
6. **用 Avahi 做主机名广播**，让家里设备可以用 `lubancat.local` 找到板子，而不必记 IP。备选：在路由器上给板子做 DHCP 地址保留。两者可以都做。
7. **部署脚本进仓库，不在板子上手工敲命令；板子上跑的就是仓库里的脚本。** 具体做法（这一条的做法是我按本人“两边用同一个 Git 项目”的要求设计的，本人没有逐项看过，不合适可以改）：
   - 板子上装 git，放两份：`/home/cat/lubancat-nas.git`（裸仓库，只存历史）和 `/home/cat/lubancat-nas`（工作副本，脚本从这里运行）。
   - 电脑端把板子的裸仓库登记为名叫 `board` 的远端。部署时 `git push` 到它，再让板子的工作副本快进到同一提交。板子上跑的脚本和仓库里提交的一模一样，没提交的改动不会被部署。
   - 这只是局域网内从电脑到板子的同步，不等于接入远端仓库；以后接入 `origin` 不受影响。
   - 板子的地址和密码放在不进 git 的本地文件里；Samba 密码在部署时经 SSH 的标准输入送到板端脚本，不在板子上存文件，也不写进命令行。
8. **镜像自带的 vsftpd（FTP 服务，21 端口，开机自启）本计划不动。** 它和文件共享无关；要不要停用，实施时请本人决定。

## Detailed design

### Tech stack

| 层面 | 选型 | 版本 | 用途 | 理由 |
|---|---|---|---|---|
| 文件共享服务 | Samba（`smbd` + `nmbd`） | 2:4.15.13（板子软件源实测候选）[P2] | 把 `/srv/nas/share` 以 SMB 共享给局域网设备 | 家里的设备原生支持；Ubuntu 官方源直接装。备选 NFS：Windows 和手机使用不便 |
| 主机名广播 | Avahi（`avahi-daemon`） | 0.7（板子软件源实测候选）[P2] | 让设备能用 `lubancat.local` 访问板子 | 板子的 IP 由路由器分配，可能会变。备选：路由器 DHCP 地址保留 |
| 自检工具 | `smbclient` | 2:4.15.13（与 Samba 同源）[P2] | 在板子上验证共享是否可用 | 不用回到电脑就能跑验收命令 |
| 版本管理与同步 | Git + SSH | 电脑 2.54；板子 1:2.25.1（板子软件源实测候选）[P2] | 把仓库里的提交同步到板子，板子上跑的脚本与提交一致 | 本人要求两边用同一个 Git 项目；局域网内经 SSH 直接推送，不经过外部服务 |
| 进程管理 | systemd | 系统自带 | 开机自启、异常退出后自动重启 | 系统自带，不引入新东西 |
| 部署脚本 | 电脑端 `apply.sh`（Git Bash 里的 Git 与 SSH）+ 板端 Bash 脚本 | — | 把安装和配置固化下来，可重复、可回滚 | 几步安装不值得引入 Ansible 一类编排工具 |
| 配置与密码 | `board/board.env`（不进 git） | — | 存板子地址、Samba 密码 | 密码不能进仓库 |
| 测试 | 不引入测试框架；用“验收检查”里的命令 | — | — | 一次性的运维部署；正确性靠验收命令和重复执行来证明 |

给没接触过的人：**Samba** 是让 Linux 把文件夹共享给 Windows、手机等设备的服务，效果就是“网上邻居”里多一台电脑；**Avahi** 是让设备能用名字（`lubancat.local`）而不是 IP 找到板子；**systemd** 是 Ubuntu 里管理后台服务的组件，负责开机启动和挂了重启；**裸仓库**是只存历史、没有工作文件的 Git 仓库，这里当作板子上接收推送的落点。

### Architecture

实线是调用或网络访问，虚线是写文件或读取配置：

```mermaid
flowchart LR
    subgraph PC["电脑（Windows，Git Bash）"]
        Repo[("本地仓库<br/>master 分支的提交")]
        Remote["远端 board<br/>指向板子的裸仓库"]
        Apply["apply.sh<br/>推送、更新工作副本、执行板端脚本"]
        Env[("board.env<br/>板子地址与密码，不进 git")]
        Env -.-> Apply
        Repo --> Apply
        Apply -.->|"登记"| Remote
    end
    subgraph Board["鲁班猫 1N（Ubuntu 20.04，板载 eMMC）"]
        Bare[("/home/cat/lubancat-nas.git<br/>裸仓库")]
        Work["/home/cat/lubancat-nas<br/>工作副本"]
        S1["10-samba.sh<br/>装 Samba 与 Avahi"]
        Smb["smbd / nmbd<br/>Samba，端口 445"]
        Avahi["avahi-daemon<br/>广播 lubancat.local"]
        Share[("/srv/nas/share<br/>共享目录，属组 nas")]
        Conf1[("/etc/samba/smb.conf.d/nas-share.conf")]
    end
    Fam(["家里的人<br/>Windows / macOS / 手机 / 电视盒子"])
    Remote -->|"git push（SSH）"| Bare
    Bare -->|"快进更新"| Work
    Work --> S1
    S1 -.-> Conf1
    S1 -.->|"启用服务"| Smb
    S1 -.->|"启用服务"| Avahi
    Smb -.->|"读写"| Share
    Fam -->|"SMB：lubancat.local 的 share"| Smb
```

部署的主流程（出错时的分支也画了）：

```mermaid
sequenceDiagram
    participant U as 本人（电脑）
    participant A as apply.sh
    participant B as 板子（cat 账号）
    participant S as 板端脚本（sudo）
    participant T as systemd 服务
    U->>A: 执行 apply.sh samba
    A->>B: 板上没有 git 就先装；没有裸仓库和工作副本就先建
    A->>B: git push（把当前提交推到裸仓库）
    B->>B: 工作副本快进到同一提交
    A->>S: SSH 执行 10-samba.sh，账号密码经标准输入送入
    S->>S: 检查现状（软件包、目录、配置、服务、能否登录）
    alt 已是目标状态
        S-->>A: 报告“无需改动”
    else 需要改动
        S->>S: 安装软件包、建目录与用户组、写配置、设密码
        S->>T: 启用并启动服务
        S->>S: 自检（服务状态、共享可列出、可登录）
        alt 自检不过
            S-->>A: 非零退出，指出哪一项没过
            A-->>U: 显示失败项；修复后重跑，或执行 apply.sh uninstall 回滚
        else 自检通过
            S-->>A: 成功
        end
    end
    A-->>U: 提示按验收检查逐条验证
```

### Directory structure

新项目，目前仓库里只有 `doc/`。新增的部分：

```
.
├── doc/                         已有：计划与调研
├── board/                       新增：部署文件服务的脚本
│   ├── README.md                怎么部署、怎么验收、怎么回滚、各种设备怎么连
│   ├── board.env.example        板子地址与账号的样例；真实值放 board.env（不进 git）
│   ├── apply.sh                 电脑端入口：把当前提交同步到板子，并执行一个板端脚本
│   ├── 10-samba.sh              板端：安装并配置 Samba 与 Avahi（可重复执行）
│   ├── uninstall.sh             板端：回滚，停用服务并移除本仓库写入的配置
│   └── files/
│       └── nas-share.conf       Samba 共享定义的模板（账号处留占位符）
├── .gitignore                   新增：忽略 board/board.env
└── .gitattributes               新增：脚本和配置固定用 LF 换行，避免 Windows 换行符带到板子上出错
```

板子上会新增的东西（不在仓库里）：`/home/cat/lubancat-nas.git`、`/home/cat/lubancat-nas`（由 `apply.sh` 建）；`/srv/nas/share`、`/etc/samba/smb.conf.d/nas-share.conf`（由 `10-samba.sh` 建）；软件包 `git`、`samba`、`smbclient`、`avahi-daemon`。卸载脚本会移除配置并停用服务；共享目录里的文件、两份仓库副本和软件包都保留。

### Modules and data

| 模块 | 职责 | 对外接口 | 依赖谁 |
|---|---|---|---|
| `apply.sh` | 读 `board.env`；保证板子上有 git、裸仓库和工作副本；把当前提交推到板子并更新工作副本；把 Samba 账号和密码经标准输入送给板端脚本并执行，转交退出码 | `apply.sh samba`、`apply.sh uninstall` | Git、SSH、`board.env` |
| `10-samba.sh` | 安装 `samba`、`smbclient`、`avahi-daemon`；建用户组 `nas` 和共享目录；写共享配置；设置 `cat` 的 Samba 密码；启用服务；自检 | 由 `apply.sh` 调用，退出码 0 表示成功；也可在板上手工运行（`sudo -n bash 10-samba.sh`，按提示输入密码） | `files/nas-share.conf`、systemd |
| `uninstall.sh` | 停用服务；移除 `smb.conf` 里本仓库加的两行和共享配置文件；保留共享目录里的文件 | 由 `apply.sh` 调用，也可在板上手工运行 | systemd |
| `files/nas-share.conf` | Samba 共享定义的模板，`@@SMB_USER@@` 处在部署时换成 Samba 账号 | 被 `10-samba.sh` 读取 | — |

关键数据：

- **共享目录**：`/srv/nas/share`，属主 `cat`，属组 `nas`，权限 2775（2775 表示目录里新建的文件自动归属 `nas` 组，且同组可写）。路径固定；以后接上硬盘时，把硬盘挂载到这个路径，原有文件先迁过去。用户组 `nas` 是为以后留的：网页应用的服务账号加入这个组，就能和 Samba 读写同一个目录。
- **Samba 共享定义**（`nas-share.conf`）：共享名 `share`；`path = /srv/nas/share`；`valid users = @@SMB_USER@@`；`force group = nas`；`create mask = 0664`；`directory mask = 0775`；`browseable = yes`；`read only = no`。主配置 `smb.conf` 只在 `[global]` 段加两行（一行注释、一行 `include` 指向它），其余保持系统默认。
- **Samba 密码**：属于系统用户 `cat`，由 `smbpasswd` 写入 Samba 自己的密码库，与 `cat` 的登录密码无关。`10-samba.sh` 先试着用它登录共享：能登录就不动，不能登录才重新设置；所以改 `board.env` 里的密码再部署一次即可换密码。
- **`board.env`**：`BOARD_HOST`、`BOARD_USER`、`SMB_USER`、`SMB_PASSWORD`。仓库里只放 `board.env.example`。
- **仓库在板子上的两份副本**：`/home/cat/lubancat-nas.git`（裸仓库）和 `/home/cat/lubancat-nas`（工作副本，其 `master` 跟踪裸仓库的 `master`）。电脑端的远端名固定为 `board`，地址由 `BOARD_USER@BOARD_HOST:lubancat-nas.git` 拼出，每次部署都会校正。
- **标识与失效条件**：共享名 `share` 和主机名 `lubancat` 会出现在家里设备的连接地址里，改了就要在各设备上重连；服务名固定为 `smbd`、`nmbd`、`avahi-daemon`。板子重刷系统后以上全部失效，重跑 `apply.sh samba` 会重建仓库副本并恢复共享；改了 Samba 密码后，各设备保存的旧密码失效。板子上的工作副本若有未提交的改动，快进会失败并报错，不会覆盖。

### 核实记录

- [P1] 2026-12-20 14:55 经 SSH 只读检查板子：系统 Ubuntu 20.04.6；普通用户只有 `cat`（在 sudo 组）；没有启用防火墙（iptables 规则全为 ACCEPT，未装 ufw）；根分区可用 4.8G；已监听的端口只有 21（`vsftpd`，开机自启）和 22（`sshd`）；`getent hosts lubancat` 只解析出一个 IPv6 链路本地地址，按主机名访问不可靠；这台电脑上已有 SSH 密钥 `~/.ssh/id_ed25519.pub`。
- [P2] 2026-12-20 15:22 经 SSH 只读检查板子：`git` 未安装（软件源候选 1:2.25.1-1ubuntu3.14）；`samba`、`smbclient`、`avahi-daemon` 均未安装（候选分别为 2:4.15.13+dfsg-0ubuntu0.20.04.8、2:4.15.13+dfsg-0ubuntu0.20.04.8、0.7-4ubuntu7.3）；`smbd`、`nmbd`、`avahi-daemon` 服务状态为 inactive；`/srv` 下只有 `ftp`；`/home/cat` 下没有 `.ssh`；`cat` 免密 sudo 可用；内存 1964MB、可用 1833MB。电脑端仓库：Git 2.54，`core.autocrlf=true`，没有远端，没有 `.gitignore`、`.gitattributes`。

## Acceptance checks

密码从 `board/board.env` 读取，下文写作 `<密码>`。除特别说明外，命令在电脑的 Git Bash 里执行。

| ID | 检查 | 期望结果 |
|---|---|---|
| S1 | `ssh cat@192.168.31.98 'systemctl is-active smbd nmbd avahi-daemon'` | 三行都是 `active` |
| S2 | `ssh cat@192.168.31.98 "smbclient -L localhost -U 'cat%<密码>'"` | 退出码 0，输出里有一行以 `share` 开头、类型为 `Disk` 的共享 |
| S3 | 在电脑上执行 `net use \\192.168.31.98\share /user:cat <密码>`，把一个文本文件写进共享，再执行 `ssh cat@192.168.31.98 'cat /srv/nas/share/<文件名>; stat -c %U:%G:%a /srv/nas/share/<文件名>'`；最后删除该文件并 `net use \\192.168.31.98\share /delete` | `net use` 成功；板子上能读出同样内容，文件为 `cat:nas:664`；删除后两边都看不到 |
| S4 | `ping -n 2 lubancat.local`（电脑上） | 能收到回复，地址是板子的 IP |
| S5（预期 FAIL） | `ssh cat@192.168.31.98 "smbclient //localhost/share -U 'cat%wrong-password' -c ls"` | 命令失败，输出含 `NT_STATUS_LOGON_FAILURE`，不列出任何文件 |
| S6（预期 FAIL） | `ssh cat@192.168.31.98 "smbclient //localhost/share -N -c ls"`（不带账号） | 命令失败，输出含 `NT_STATUS_` 开头的错误，不列出任何文件 |
| S7 | `ssh cat@192.168.31.98 'systemctl is-enabled smbd nmbd avahi-daemon avahi-daemon.socket'` | `smbd`、`nmbd` 为 `enabled`；`avahi-daemon` 为 `enabled`，或为 `static` 且 `avahi-daemon.socket` 为 `enabled`（开机由 socket 拉起） |
| G1 | 电脑上 `git rev-parse HEAD`；板上 `ssh cat@192.168.31.98 'git -C ~/lubancat-nas rev-parse HEAD'` | 两个提交号相同 |
| R1 | 连续执行两次 `apply.sh samba` | 第二次输出含“无需改动”，之后 S1、S2、G1 仍然通过 |
| R2 | 执行 `apply.sh uninstall` 后 S1 三项变为 `inactive`，再执行 `apply.sh samba` | S1、S2 重新通过；共享目录里原有的文件还在 |
| R3 | 经本人同意后重启板子一次，再跑 S1、S2、S4、G1 | 全部通过 |

## Steps

1. 准备：把这台电脑的 SSH 公钥装到板子的 `cat` 账号下；生成 Samba 密码并填写 `board/board.env`。
2. 写 `apply.sh`、`10-samba.sh`、`files/nas-share.conf`、`uninstall.sh`、`.gitignore`、`.gitattributes`，提交后执行，按 S1–S7、G1 验收。
3. 重复执行、回滚与重启验证（R1–R3）；重启要先征得本人同意。
4. 写 `board/README.md`：部署与回滚方法；Windows、macOS、安卓手机、电视盒子连接共享的步骤；改密码的方法。
5. 按 gsw-implement 的流程记录实现结果。

## Result

2026-12-20：实现完成，本地快进合并到 `master`（提交 `95ae14b`，功能分支已删；本地仓库无远端仓库，无 MR/PR）。验收检查 S1–S7、G1、R1、R2 全部通过。R3（重启板子后复查）于 2026-12-20 18:53 经本人同意重启板子后补做：约 20 秒后板子恢复联网，S1、S2、S4、S7、G1 通过。实现报告：`doc/plans/records/20261220_lubancat1n_lan_fileshare_plan/implementation.md`。
