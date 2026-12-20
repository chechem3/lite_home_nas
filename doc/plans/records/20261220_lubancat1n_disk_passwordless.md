---
title: 鲁班猫家庭网盘第二步：USB 硬盘作为存储、网页应用免密码
summary: 把 4TB 的 USB 硬盘（NTFS，原有数据保留）挂载到板子上，文件共享和网页应用都切到硬盘的根目录；网页应用暂时不设密码。USB 3.0 口上硬盘反复复位，换到 USB 2.0 口后稳定
status: Done            # Idea / Draft / Locked / Done
class: M                # S / M / L（成稿时填）
type:                   # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: [webapp, board]
requirements: []
tracker: pending
mr: 无（本地合并，无 MR/PR；远端仓库在这一轮收尾时才建立，见 Result）
---

## Why

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接；有语音输入产生的字，引用时保留原样并按意思理解）：

> 再试试有没有识别到 USB 硬盘

> 不用关心之前为什么掉线了，现在不掉线就行

> 啊，不用，我可以插到那个USB 20的口上

> 修改这个密码，暂时就不要密码了，因为现在只考虑在家庭使用，不要搞这么麻烦

> 既然这个硬盘现在假设是文件的话，你就挂载吧。
> 挂载完之后，把外部应用也切到这个硬盘上，以硬盘的根目录作为挂载点就可以了。

> 你先把前面的挂载弄完，密码修改完就算第一步交付

- 目标：网盘的文件放到 4TB 的 USB 硬盘上，而不是板载 eMMC 的 7GB；网页应用打开就能用，不输密码。
- 前置：文件共享（`lubancat1n_lan_fileshare`）和网页应用（`lubancat1n_webapp`）都已上线并通过验收。
- 批准方式：本人直接指示了要做的事，没有逐项确认下面的设计细节；细节按建议答案定。

## Ideas and options

实测到的情况（2026-12-20，只读检查）：

- 硬盘是绿联硬盘盒（祥硕 ASM1153E 桥接芯片，`174c:55aa`），里面是 4TB 的西数盘，一个 NTFS 分区（卷 `1CB258C0B2589FD6`，已用 516GB / 3.7TB，根目录下是本人原有的几个文件夹）。
- 插在 USB 3.0 口上：以 5Gbps 连上，内核日志里每秒都在复位（几分钟内复位 300 多次、断开 10 多次，枚举时报错 -71），读几百 KB 就报 I/O 错误。把存储驱动放开后照样复位，说明不是驱动的问题，是这条 5Gbps 链路本身不稳。关掉端口的高速部分，这个内核没有开关。
- 插在 USB 2.0 口上：480Mbps，一次识别成功；持续一分半、从 5 个位置各读 256MB，35～37MB/s，0 复位、0 断开、0 I/O 错误。
- 板子的 USB 3.0 存储驱动是编译进内核的，“禁用 UAS”的参数只能开机时读，事后加不进去——而且上面已经证明和驱动无关，不走这条路。
- 板上没有 NTFS 的读写驱动（`ntfs-3g`），内核自带的 `ntfs` 只能读。
- 固态硬盘没有被识别：PCIe 总线上只有网卡的设备，SATA 和 USB 上也没有它。本次不处理。

做法上的选择：

| 问题 | 选择 | 理由 |
|---|---|---|
| 硬盘接哪个口 | USB 2.0 口 | USB 3.0 链路不稳，软件绕不开；网口固定在 100Mbps（约 11MB/s），USB 2.0 的 35MB/s 是它的 3 倍，够用 |
| 文件系统 | 保留 NTFS，装 `ntfs-3g` 读写 | 盘里有本人原有的 516GB 数据，格式化会丢；插回 Windows 也能直接读。代价是断电时的健壮性比 ext4 差一些，读写占一点 CPU（这个速度下可以忽略） |
| 怎么挂载 | 写进 `/etc/fstab`，按分区的 UUID，`nofail` 加按需挂载 | 重启后自动可用；盘不在时系统照常启动；按需挂载保证盘没接上时访问那个目录会直接报错，而不是落到板载存储上把系统盘写满 |
| 网盘的根目录 | 就是硬盘分区的根目录 | 本人明确说的 |
| 回收站 | 硬盘上的 `.trash` 文件夹 | 和文件在同一个分区，删除就是改名，不搬数据 |
| 不要密码 | 配置里密码哈希留空就是不设密码：接口不再要求登录，网页打开直接进文件页 | 本人明确说的。以后想加密码，改一行配置重新部署即可 |

## Decision

1. **硬盘插在 USB 2.0 口上用。** 这是本人的操作；部署脚本里加了检查，发现硬盘在 USB 3.0 口上会提示换口。
2. **保留 NTFS，不格式化。** 装 `ntfs-3g`，分区按 UUID 挂载到 `/srv/nas/disk`，属主是共享账号、属组 `nas`，权限让 `nas` 组可写。
3. **文件共享和网页应用的根目录都改成 `/srv/nas/disk`**（也就是硬盘分区的根目录）。回收站是 `/srv/nas/disk/.trash`。
4. **网页应用不设密码。** `board/board.env` 里新增可选的 `WEB_PASSWORD`：不填这一项时沿用共享密码（原来的做法）；填成空就是不要密码。
5. **Samba 的密码保留。** SMB 协议要一个账号，这次只按本人说的去掉网页应用的密码。
6. **硬盘不在时不往板载存储写。** 用按需挂载，再把挂载点目录设成不可改动；盘没接上时网页和共享访问那个目录会报错，而不是把文件写进系统盘。
7. **原来的板载目录 `/srv/nas/share` 和 `/srv/nas/.trash` 保留不动**，不再使用。它们是空的。
8. **部署沿用现有的做法**：新增 `board/apply.sh disk` 步骤（板端 `25-disk.sh`），`samba` 和 `webapp` 步骤跟着 `board.env` 里的 `DISK_UUID` 决定用哪个目录；回滚时一并移除挂载。

## Detailed design

### 板子上有什么

| 东西 | 内容 |
|---|---|
| 软件包 | `ntfs-3g` |
| 挂载点 | `/srv/nas/disk`（属主是共享账号、属组 `nas`，`2775`，并设成不可改动） |
| `/etc/fstab` | `UUID=<分区的 UUID> /srv/nas/disk ntfs-3g nofail,x-systemd.automount,x-systemd.device-timeout=15,uid=<共享账号>,gid=nas,umask=0002 0 0` |
| 回收站 | `/srv/nas/disk/.trash` |
| Samba 共享 | `path` 改成 `/srv/nas/disk`；隐藏 NTFS 的系统文件夹（`$RECYCLE.BIN`、`System Volume Information`） |
| nasweb 配置 | `root` 是 `/srv/nas/disk`，`trash` 是 `/srv/nas/disk/.trash`；不设密码时 `password_hash` 是空串 |

`umask=0002` 让硬盘上的所有文件显示为 `664`、文件夹为 `775`，属主是共享账号、属组 `nas`。NTFS 没有 Linux 这样的权限位，这三个值是挂载时统一指定的；Samba（强制属组 `nas`）和网页应用（服务账号在 `nas` 组）都能读写。

挂载点设成不可改动（`chattr +i`）是第二道保险：即使按需挂载没有生效，也没人能往那个空目录里写东西。

### 电脑端的配置（`board/board.env`）

| 变量 | 说明 |
|---|---|
| `DISK_UUID` | 可选。填了就用硬盘：值是硬盘数据分区的 UUID（`lsblk -o NAME,UUID` 能看到） |
| `WEB_PASSWORD` | 可选。不写这一项：网页应用的密码沿用 `SMB_PASSWORD`；写成空（`WEB_PASSWORD=`）：不要密码 |

### 部署步骤

```bash
board/apply.sh samba      # 文件共享（建立用户组 nas、写共享配置，路径指向硬盘）
board/apply.sh disk       # 新：装 ntfs-3g、写 fstab、挂载、检查
board/apply.sh webapp     # 网页应用（根目录指向硬盘，按 WEB_PASSWORD 决定要不要密码）
```

`disk` 放在 `samba` 之后是因为要用到 `samba` 建的用户组 `nas`；放在 `webapp` 之前是因为网页应用启动时硬盘要已经挂好。

板端 `25-disk.sh` 分五步，可重复执行：

1. **检查硬盘**：按 UUID 找到分区；看它在哪个 USB 总线上，如果在 USB 3.0 那一侧就报错并提示换到 USB 2.0 口。
2. **软件包**：`ntfs-3g` 没有就装。
3. **挂载点和 fstab**：建 `/srv/nas/disk`，设属主、权限和不可改动；`/etc/fstab` 里带标记的那一行和目标不一样就重写。
4. **挂载**：重新加载 systemd，启动按需挂载单元，访问一次挂载点把盘挂上。
5. **自检**：确实挂上了、文件系统是 ntfs-3g、`nas` 组能写（建一个空文件再删掉）。卷被 Windows 留在“快速启动”状态时 `ntfs-3g` 会拒绝挂载，这时带原因退出，提示把盘插回 Windows 安全弹出。

### 网页应用的改动

- **不设密码**：`password_hash` 为空时，所有接口不再要求登录，打开页面直接进文件页，登录接口照样返回成功（方便现有调用方）。`/api/me` 多一项 `password`，告诉前端是不是设了密码；没设时设置页不显示“退出”。
- **隐藏 NTFS 的系统文件夹**：根目录下的 `$RECYCLE.BIN`、`System Volume Information` 和以点开头的名字一样不显示。

### 回滚

`board/apply.sh uninstall` 多做一件事：停掉并移除硬盘的挂载（从 `/etc/fstab` 删掉那一行、卸载、删掉空的挂载点目录）。硬盘上的数据不动。

## Acceptance checks

`<密码>` 指 `board.env` 里的 `SMB_PASSWORD`。在电脑的 Git Bash 里执行。

| ID | 检查 | 期望结果 |
|---|---|---|
| D1 | `ssh cat@192.168.31.98 'findmnt /srv/nas/disk; df -h /srv/nas/disk'` | 文件系统是 `fuseblk`，选项里有 `uid=cat,gid=nas,umask=0002`；容量 3.7T |
| D2 | 浏览器打开 `https://192.168.31.98` | 不用输密码，直接进文件页，看到硬盘根目录下原有的文件夹 |
| D3 | `curl -sk -o /dev/null -w '%{http_code}' "https://192.168.31.98/api/fs/list?path="`（不带登录信息） | `200` |
| D4 | 经网页新建文件夹、上传文件、删除、到回收站恢复；板上 `ls /srv/nas/disk`、`ls /srv/nas/disk/.trash` | 文件在硬盘上；删除的在 `.trash` 里；恢复后回到原处 |
| D5 | Windows 资源管理器打开 `\\192.168.31.98\share`，放一个文件进去；网页里刷新 | 共享里看到的是硬盘根目录的内容，看不到 `$RECYCLE.BIN`；网页里能看到新放的文件 |
| D6 | 连续两次 `board/apply.sh disk`、`samba`、`webapp` | 第二次都是“已是目标状态，无需改动。” |
| D7 | `board/apply.sh uninstall` 后 `findmnt /srv/nas/disk` 没有输出、`grep -c lubancat-nas /etc/fstab` 为 0；再按顺序部署三个步骤 | 挂载移除、硬盘上的文件还在；重新部署后 D1–D4 通过 |
| D8（预期 FAIL） | 把 `DISK_UUID` 改成一个不存在的值，执行 `board/apply.sh disk` | 提示找不到硬盘，退出码非零，板子没有被改动 |
| T1 | `cd webapp && go vet ./... && go test ./...` | 通过（含不设密码的用例） |
| T2 | `cd webapp/frontend && npm run test && npm run typecheck` | 通过 |
| T3 | 端到端测试在本机跑两遍：设了密码的、不设密码的（`E2E_NO_PASSWORD=1`） | 设了密码的全部通过；不设密码的除了“密码错误要提示”这类只对设了密码才有意义的用例（跳过）以外全部通过 |
| T4 | 端到端测试打到板子上（不设密码） | 同 T3 的不设密码那一种 |
| R1 | 重启板子后 D1–D3、文件共享的 S1、网页应用的 W1 | 通过（需要先征得本人同意） |

## Steps

1. 网页应用：支持不设密码（后端、测试、前端的“退出”按钮、端到端测试适配），隐藏 NTFS 的系统文件夹。
2. 部署：`25-disk.sh`、`apply.sh` 的 `disk` 步骤和新的配置项、`10-samba.sh` 和 `30-webapp.sh` 支持硬盘目录、`uninstall.sh` 移除挂载。
3. 构建、本机测试（T1–T3）。
4. 部署到板子，跑 D1–D6、T4；回滚再恢复（D7）；`DISK_UUID` 写错（D8）。
5. README：部署顺序、配置说明、实践报告；实现报告。

## Result

2026-12-21：实现完成，本地快进合并到 `master`（提交 `faca853`，功能分支已删）。合并的时候本地仓库还没有项目的远端，所以和前两轮一样是本地合并、没有 MR/PR。远端仓库 `git@github.com:chechem3/lite_home_nas.git` 是本人在这一轮收尾时才建的空仓库，合并之后把 `master` 推了上去。板子上运行的版本是 `46cc55b.202612202348`。验收检查 D1–D8、T1–T4 全部通过（端到端测试打到板子上：45 个通过、7 个跳过、0 个失败）。

2026-12-21 补做 R1（本人同意后重启板子）：开机 9 秒后硬盘自动挂上（`fuseblk`，读写，3.7T，根目录 `cat:nas 775`，这次没有触发 NTFS 修复）；`smbd`、`nmbd`、`avahi-daemon`、`nasweb` 都是运行中且开机自启，`nasweb` 以 `nasweb` 账号运行；网口限速保持 100Mbps；网页应用健康检查和列目录都是 `200`，不设密码。重启后又跑了一遍“共享写入 → 网页读出 → 网页新建 → 共享里看到 → 网页删除”（11 项通过）和第三轮的接口验收（28 项通过）。这时板上运行的是第三轮的版本 `ead6a70.202612210640`，状态置为 Done。

计划之外，都是在真机上才暴露的：这块板子的内核没有编译 autofs，按需挂载改成了开机直接挂载；板子的系统默认超时只有 10 秒，给硬盘的挂载单独放宽到 120 秒；NTFS 盘上网页应用改不了文件的权限和时间，这两步改成被拒绝也不算错，代价是网页上传的文件不保留原来的修改时间；换上大盘以后“最近”页要一分钟以上，改成 3 秒，没看完时页面提示只是一部分。实现报告：`doc/plans/records/20261220_lubancat1n_disk_passwordless_plan/implementation.md`。