---
title: 野火鲁班猫 1N：局域网文件共享（eMMC 起步）
summary: 在现有 Ubuntu 系统上用 Samba 开出局域网文件共享，先放在板载 eMMC 上；部署脚本进仓库，可重复执行、可回滚
status: Draft         # Idea / Draft / Locked / Done
class: M              # S / M / L（成稿时填）
type:                 # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: [board]
requirements: []
tracker: pending
mr:                   # gsw-ship 开完 MR/PR 后填链接
---

## Why

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接；句尾有语音输入产生的杂字，引用时省略）：

> 只需要在家里局域网就可以，是轻量的。

> 关于搭服务器，我们先做文件共享，你先用板载的 eMMC 硬盘把它开起来。然后这个家庭云服务器安装好程序之后，还需要设计一个网页，能够从网页上去查看文件等内容

> 第一步：先做服务器还有网页。
> 第二步：再修固态，再修 USB 硬盘的问题。

- 目标：把鲁班猫 1N 做成家庭局域网里的文件服务器，家里的人能存取文件。
- 已定：只在局域网内访问；要轻量；先做文件共享；先放在板载 eMMC 上。
- 本人随后说明网页要自己好好设计、可安装到手机主屏幕，所以网页部分另开计划 `lubancat1n_webapp`；本计划只做文件共享。
- 第二步（固态、USB 硬盘）不在本计划内，另开计划。
- 背景材料：`doc/research/202612201356_鲁班猫1N家庭网盘方案调研.md`（下文记作 [R]）。

## Ideas and options

本人点名的：

- 先做文件共享，用板载 eMMC 把它开起来。

调研里与本计划相关的候选（见 [R] 第 2 节）：

- Samba：现有系统直接从软件源安装。
- CasaOS：基于 Docker，野火官方教程路径，较重。
- OpenMediaVault：需要换刷 Debian 镜像。

## Decision

已由本人定下的：

1. **只在家庭局域网内访问，方案要轻量。** 不做外网访问，不装 Docker，不换系统。
2. **本计划只做文件共享。** 网页应用另开计划 `lubancat1n_webapp`；固态和 USB 硬盘的问题也另开计划。

以下按建议答案先写，**均为待确认**：

3. **文件共享用 Samba（SMB 协议）。** 理由：Windows、macOS、安卓手机和大部分电视盒子都原生支持“网上邻居”式的 SMB 共享，不用在每台设备上装软件；Ubuntu 软件源里就有，板子上实测候选版本是 2:4.15.13，模拟安装会新增 32 个包 [P1]。备选 NFS：只对 Linux 和部分播放器方便，家里的 Windows 和手机用起来麻烦。
4. **共享目录 `/srv/nas/share`，共享名 `share`，可读写，不允许匿名访问。** 共享账号复用板子上已有的系统用户 `cat`，另设一个 Samba 密码（Samba 的密码和系统登录密码是两套）。目录固定在这个路径，是为了以后接上硬盘时把硬盘挂载到同一路径即可，客户端不用改。备选“任何人免密码可写”：省事，但局域网里任何设备都能删文件，不建议。
5. **用 Avahi 做主机名广播**，让家里设备可以用 `lubancat.local` 找到板子，而不必记 IP。备选：在路由器上给板子做 DHCP 地址保留。两者可以都做。
6. **部署脚本进仓库，不在板子上手工敲命令。** 板子重刷系统后可以照着脚本重做；脚本可重复执行、可回滚。板子的地址和密码放在不进 git 的本地文件里。
7. **镜像自带的 vsftpd（FTP 服务，21 端口，开机自启）本计划不动。** 它和文件共享无关；要不要停用，实施时请本人决定。

## Detailed design

### Tech stack

| 层面 | 选型 | 版本 | 用途 | 理由 |
|---|---|---|---|---|
| 文件共享服务 | Samba（`smbd` + `nmbd`） | 2:4.15.13（板子软件源实测候选）[P1] | 把 `/srv/nas/share` 以 SMB 共享给局域网设备 | 家里的设备原生支持；Ubuntu 官方源直接装。备选 NFS：Windows 和手机使用不便 |
| 主机名广播 | Avahi（`avahi-daemon`） | 软件源当前版本（实施时取） | 让设备能用 `lubancat.local` 访问板子 | 板子的 IP 由路由器分配，可能会变。备选：路由器 DHCP 地址保留 |
| 自检工具 | `smbclient` | 软件源当前版本 | 在板子上验证共享是否可用 | 不用回到电脑就能跑验收命令 |
| 进程管理 | systemd | 系统自带 | 开机自启、异常退出后自动重启 | 系统自带，不引入新东西 |
| 部署脚本 | 板端 Bash 脚本 + 电脑端 `apply.sh`（Git Bash 里的 SSH/SCP） | — | 把安装和配置固化下来，可重复、可回滚 | 几步安装不值得引入 Ansible 一类编排工具 |
| 配置与密码 | `board/board.env`（不进 git） | — | 存板子地址、Samba 密码 | 密码不能进仓库 |
| 测试 | 不引入测试框架；用“验收检查”里的命令 | — | — | 一次性的运维部署；正确性靠验收命令和重复执行来证明 |

给没接触过的人：**Samba** 是让 Linux 把文件夹共享给 Windows、手机等设备的服务，效果就是“网上邻居”里多一台电脑；**Avahi** 是让设备能用名字（`lubancat.local`）而不是 IP 找到板子；**systemd** 是 Ubuntu 里管理后台服务的组件，负责开机启动和挂了重启。

### Architecture

实线是调用或网络访问，虚线是写文件：

```mermaid
flowchart LR
    subgraph PC["电脑（Windows，Git Bash）"]
        Apply["apply.sh<br/>把脚本送到板子并执行"]
        Env[("board.env<br/>板子地址与密码，不进 git")]
        Env -.-> Apply
    end
    subgraph Board["鲁班猫 1N（Ubuntu 20.04，板载 eMMC）"]
        S1["10-samba.sh<br/>装 Samba 与 Avahi"]
        Smb["smbd / nmbd<br/>Samba，端口 445"]
        Avahi["avahi-daemon<br/>广播 lubancat.local"]
        Share[("/srv/nas/share<br/>共享目录，属组 nas")]
        Conf1[("/etc/samba/smb.conf.d/nas-share.conf")]
    end
    Fam(["家里的人<br/>Windows / macOS / 手机 / 电视盒子"])
    Apply -->|"SSH 上传并执行"| S1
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
    participant S as 板端脚本（sudo）
    participant T as systemd 服务
    U->>A: 执行 apply.sh samba
    A->>S: SCP 上传脚本与配置模板，SSH 执行
    S->>S: 检查现状（是否已装、配置是否一致）
    alt 已是目标状态
        S-->>A: 报告“无需改动”
    else 需要改动
        S->>S: 安装软件包、建目录与用户组、写配置、设密码
        S->>T: 启用并启动服务
        S->>S: 自检（服务状态、共享可列出）
        alt 自检不过
            S-->>A: 非零退出，指出哪一项没过
            A-->>U: 显示失败项；修复后重跑，或执行 uninstall.sh 回滚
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
├── board/                       新增：在鲁班猫上部署文件服务的材料
│   ├── README.md                怎么部署、怎么验收、怎么回滚、各种设备怎么连
│   ├── board.env.example        板子地址与账号的样例；真实值放 board.env（不进 git）
│   ├── apply.sh                 电脑端入口：上传并执行板端脚本
│   ├── 10-samba.sh              板端：安装并配置 Samba 与 Avahi（可重复执行）
│   ├── uninstall.sh             板端：回滚，停用服务并移除本仓库写入的配置
│   └── files/
│       └── nas-share.conf       Samba 共享定义
└── .gitignore                   新增：忽略 board/board.env
```

板子上会新增的东西（不在仓库里，由脚本生成）：`/srv/nas/share`、`/etc/samba/smb.conf.d/nas-share.conf`。卸载脚本会移除配置并停用服务，共享目录里的文件保留。

### Modules and data

| 模块 | 职责 | 对外接口 | 依赖谁 |
|---|---|---|---|
| `apply.sh` | 读 `board.env`；把板端脚本和 `files/` 传到板子的临时目录；按参数执行一个板端脚本并转交退出码 | `apply.sh samba`、`apply.sh uninstall` | SSH/SCP、`board.env` |
| `10-samba.sh` | 安装 `samba`、`smbclient`、`avahi-daemon`；建用户组 `nas` 和共享目录；写共享配置；设 `cat` 的 Samba 密码；启用服务；自检 | 由 `apply.sh` 调用，退出码 0 表示成功 | `files/nas-share.conf`、systemd |
| `uninstall.sh` | 停用服务；移除 `smb.conf` 里本仓库加的 include 行和共享配置文件；保留共享目录里的文件 | 由 `apply.sh` 调用 | systemd |
| `files/nas-share.conf` | Samba 共享定义 | 被 `10-samba.sh` 读取 | — |

关键数据：

- **共享目录**：`/srv/nas/share`，属组 `nas`，权限 2775（2775 表示目录里新建的文件自动归属 `nas` 组，且同组可写）。路径固定；以后接上硬盘时，把硬盘挂载到这个路径，原有文件先迁过去。用户组 `nas` 是为以后留的：网页应用的服务账号加入这个组，就能和 Samba 读写同一个目录。
- **Samba 共享定义**（`nas-share.conf`）：共享名 `share`；`path = /srv/nas/share`；`valid users = cat`；`force group = nas`；`create mask = 0664`；`directory mask = 0775`；`browseable = yes`；`read only = no`。主配置 `smb.conf` 只增加一行 `include` 指向它，其余保持系统默认。
- **Samba 密码**：属于系统用户 `cat`，由 `smbpasswd` 写入 Samba 自己的密码库，与 `cat` 的登录密码无关。
- **`board.env`**：`BOARD_HOST`、`BOARD_USER`、`SMB_USER`、`SMB_PASSWORD`。仓库里只放 `board.env.example`。
- **标识与失效条件**：共享名 `share` 和主机名 `lubancat` 会出现在家里设备的连接地址里，改了就要在各设备上重连；服务名固定为 `smbd`、`nmbd`、`avahi-daemon`。板子重刷系统后以上全部失效，重跑脚本即可恢复；改了 Samba 密码后，各设备保存的旧密码失效。

### 核实记录

- [P1] 2026-12-20 14:55 经 SSH 只读检查板子：系统 Ubuntu 20.04.6；普通用户只有 `cat`（在 sudo 组）；没有启用防火墙（iptables 规则全为 ACCEPT，未装 ufw）；Samba 未安装，`apt-get -s install samba` 模拟结果“0 upgraded, 32 newly installed”；根分区可用 4.8G；已监听的端口只有 21（`vsftpd`，开机自启）和 22（`sshd`）；`getent hosts lubancat` 只解析出一个 IPv6 链路本地地址，按主机名访问不可靠；这台电脑上已有 SSH 密钥 `~/.ssh/id_ed25519.pub`。

## Acceptance checks

密码从 `board/board.env` 读取，下文写作 `<密码>`。除特别说明外，命令在电脑的 Git Bash 里执行。

| ID | 检查 | 期望结果 |
|---|---|---|
| S1 | `ssh cat@192.168.31.98 'systemctl is-active smbd nmbd avahi-daemon'` | 三行都是 `active` |
| S2 | `ssh cat@192.168.31.98 "smbclient -L localhost -U 'cat%<密码>'"` | 退出码 0，输出里有一行以 `share` 开头、类型为 `Disk` 的共享 |
| S3 | 在电脑上执行 `net use \\192.168.31.98\share /user:cat <密码>`，把一个文本文件写进共享，再执行 `ssh cat@192.168.31.98 'cat /srv/nas/share/<文件名>'`；最后删除该文件并 `net use \\192.168.31.98\share /delete` | `net use` 成功；板子上能读出同样内容；删除后两边都看不到 |
| S4 | `ping -n 2 lubancat.local`（电脑上） | 能收到回复，地址是板子的 IP |
| S5（预期 FAIL） | `ssh cat@192.168.31.98 "smbclient //localhost/share -U 'cat%wrong-password' -c ls"` | 命令失败，输出含 `NT_STATUS_LOGON_FAILURE`，不列出任何文件 |
| S6（预期 FAIL） | `ssh cat@192.168.31.98 "smbclient //localhost/share -N -c ls"`（不带账号） | 命令失败，输出含 `NT_STATUS_` 开头的错误，不列出任何文件 |
| S7 | `ssh cat@192.168.31.98 'systemctl is-enabled smbd nmbd avahi-daemon'` | 三行都是 `enabled` |
| R1 | 连续执行两次 `apply.sh samba` | 第二次报告“无需改动”，之后 S1、S2 仍然通过 |
| R2 | 执行 `apply.sh uninstall` 后 S1 变为 `inactive`，再执行 `apply.sh samba` | S1、S2 重新通过；共享目录里原有的文件还在 |
| R3 | 经本人同意后重启板子一次，再跑 S1、S2、S4 | 全部通过 |

## Steps

1. 准备：把这台电脑的 SSH 公钥装到板子的 `cat` 账号下；按样例填写 `board/board.env`。
2. 写 `apply.sh`、`10-samba.sh`、`files/nas-share.conf`、`uninstall.sh`，执行，按 S1–S7 验收。
3. 重复执行、回滚与重启验证（R1–R3）；重启要先征得本人同意。
4. 写 `board/README.md`：部署与回滚方法；Windows、macOS、安卓手机、电视盒子连接共享的步骤；改密码的方法。
5. 按 gsw-implement 的流程记录实现结果。

## Result
