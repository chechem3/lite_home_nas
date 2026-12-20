# 实现报告：鲁班猫家庭网盘 Web 应用

- 计划：`doc/plans/records/20261220_lubancat1n_webapp.md`（提交 `2a0b726`，现已置 Done）
- 日期：2026-12-20
- 板子：鲁班猫 1N，Ubuntu 20.04.6，IP 192.168.31.98
- 部署在板子上的版本：`cfd83d1.202612201802`（2026-12-20 18:04 部署）

## 做了什么

**结论：网页应用已经在板子上跑起来，`https://192.168.31.98` 和 `http://192.168.31.98` 都能打开，和 Samba 文件共享读写同一个目录；部署可重复执行、可回滚；计划里的验收检查全部通过（R3 在 18:53 重启板子后补做），包括打到板子上的端到端测试。**

规模：后端 Go 约 3000 行（另有约 2000 行测试），前端 Vue 约 5500 行，端到端测试 25 个用例。板子上只有一个 8MB 的可执行文件，没有别的依赖。

功能点与验收检查的对应：

| 验收 ID | 检查内容 | 结果 | 证据（实测输出节选） |
|---|---|---|---|
| W1 | 服务在运行、开机自启、用专门账号 | 通过 | `active`、`enabled`、`nasweb` |
| W2 | HTTPS 健康检查；HTTP 首页 | 通过 | `{"ok":true}`；`200` |
| W3（预期 FAIL） | 未登录访问接口 | 通过 | `401` |
| W4（预期 FAIL） | 错误密码 | 通过 | `401` |
| W5 | 正确密码登录、列目录 | 通过 | `204`；`200`，正文含 `entries` |
| W6 | 新建、上传、改名、删除到回收站、恢复 | 通过 | 板上 `stat` 为 `nasweb:nas:664`；删除后 `404`、回收站里能找到；恢复后 `200` |
| W7 | 和文件共享互通 | 通过 | 板上 `smbclient` 取回网页上传的文件，退出码 0；Windows 用 `Copy-Item` 往共享里放一张 PNG，接口列目录看得到，`/api/thumb` 返回 `image/jpeg`，正文以 `ffd8ff` 开头 |
| W8 | 断点续传 | 通过 | 20MB 文件分两半上传；从错误位置续传返回 `409`，从正确位置续传返回 `200`；下载回来 sha256 与原文件相同 |
| W9 | 分段读取 | 通过 | `206 10` |
| W10（预期 FAIL） | 越界路径 | 通过 | 5 种写法 × 5 个接口共 25 个请求全部 `400`；没有返回文件内容 |
| W11 | 打包下载 | 通过 | `200`；压缩包里是 `zipdir/z1.txt`、`zipdir/z2.txt` |
| W12 | 搜索、最近 | 通过 | 搜 `Z1` 找到 `zipdir/z1.txt`；最近列表第一个是刚上传的 `z2.txt` |
| W13 | 证书 | 通过 | SAN 含 `DNS:localhost`、`DNS:lubancat`、`DNS:lubancat.local`、`IPAddress:127.0.0.1`、`IPAddress:192.168.31.98`；剩余 824 天（不超过 825）；`openssl verify` 为 `OK`；`/ca.crt` 能下载 |
| W14 | 清单、Service Worker、图标 | 通过 | 清单含名字、`display: standalone`、192 和 512 的图标，类型 `text/manifest+json`；`sw.js` 带 `Service-Worker-Allowed: /`；四个图标都是 PNG |
| T1 | Go 测试 | 通过 | `go vet ./...`、`go test ./...` 全部 `ok`（7 个包，29 个测试函数）；按 linux/arm64 再 `go vet` 一遍也通过 |
| T2 | 前端单元测试和类型检查 | 通过 | 11 个文件 74 个测试通过；`vue-tsc --noEmit` 无报错 |
| T3 | 端到端（本机构建版） | 通过 | 49 个通过，1 个跳过（只在手机视口执行的用例在桌面项目里跳过）；`http://127.0.0.1` 上 Service Worker 注册成功 |
| T4 | 端到端（板子） | 通过 | 49 个通过，1 个跳过，0 个失败，用时 1.1 分钟 |
| R1 | 重复执行无改动 | 通过 | 不重新编译，连续两次 `board/apply.sh webapp`，第二次“已是目标状态，无需改动。” |
| R2 | 回滚再恢复，文件保留 | 通过 | 卸载后 `nasweb`、`smbd`、`nmbd`、`avahi-daemon` 都是 `inactive`、`disabled`，网页打不开（`000`）；按 README 的顺序重新部署后四个服务都是 `active`、`enabled`，事先放进去的 `_r2-check/keep.txt` 还在（`nasweb:nas:664`，758 字节，能下载）；W1–W14 重跑仍然 51 项全过 |
| R3 | 重启后仍可用 | 通过 | 2026-12-20 18:53 经本人同意重启板子（`uptime -s` 从 14:09:01 变为 18:53:04），约 20 秒后恢复联网；W1 `active`、`enabled`、`nasweb`，W2 `{"ok":true}`、`200`，W5 `204`、`200`；W1–W14 重跑 51 项全过；网口在真正的重启后协商到 100Mbps 全双工；服务重启后原来的登录还有效 |

W1–W14 用一个脚本一次跑完，共 51 项检查；部署在板子上的那个版本（`cfd83d1`）上跑了三遍（部署后、R2 之后、重启后），都是“通过 51，失败 0”；每次都只在 `_acceptance-web` 文件夹里写东西，结束时清理干净（共享目录和回收站都是空的）。

测试抓到并修掉的问题（都是真缺陷，不是测试写错）：

| 在哪里抓到 | 问题 | 修法 |
|---|---|---|
| Go 单元测试 | 竖拍照片旋转 90° 时循环边界写反，数组越界 panic | 交换循环的宽高 |
| Go 单元测试 | EXIF 的字节序标记写成字符串 `"II"`、`"MM"`，按整数比较永远不相等 | 改成字节 `0x49`、`0x4D` |
| Go 单元测试 | 重名时“自动改名”只返回了文件名，没带目录；在 Windows 上改名会报“不在同一个磁盘” | 返回完整路径 |
| Go 单元测试 | 把文件夹移动到它自己的子文件夹里没有被拒绝 | 目标等于源或在源里面时返回冲突 |
| 接口测试 | HTTPS 监听没把配置里的证书传进去（`ListenAndServeTLS("", "")`）；板子上第一次部署后服务起不来 | 传入 `cert_file`、`key_file` |
| 板上部署 | 配置文件、数据目录的属组写成了不存在的 `nasweb` 组 | 服务账号的属组是 `nas`，目录也归属 `nas` |
| 板上部署 | `openssl` 把地址印成 `IP Address:`，比对时误判证书变了，每次都重签 | 比对前统一成 `IP:` |
| 板上部署 | 每次部署都重算密码哈希（带随机盐），配置每次都被重写、服务每次都重启 | 加 `nasweb verify`，密码没变就沿用旧哈希 |
| 板上验收 | 从 Windows 往共享里拷文件的检查用 `cmd copy`，受 Git Bash 转义影响失败 | 改用 PowerShell 的 `New-SmbMapping` + `Copy-Item` |
| 端到端（板子） | Service Worker 注册失败：测试浏览器不信任自签证书，Playwright 的 `ignoreHTTPSErrors` 管不到这类请求 | 测试配置里按公钥信任板子的证书 |
| 回滚验证 | 网口限速脚本把掩码按十进制传给 `ethtool`，被当成十六进制（`15` → `0x15`，三种速率的半双工），网口协商成半双工 | 转成十六进制再传；自检等到 100Mbps 全双工 |

计划之外加做的检查：

| 检查 | 结果 |
|---|---|
| 20MB 文件经 HTTPS 下载的速度 | 1.8 秒，约 10.9 MB/s（100Mbps 的线速，见下文“网口”） |
| 端到端测试结束后板子上没有残留 | 共享目录和回收站都是空的 |
| 同一个版本（`cfd83d1`）的端到端测试在本机和板子上各跑一遍 | 结果一致：都是 49 个通过、1 个跳过 |
| 网口限速：限速 → 恢复 → 再限速 → 重复限速 | 宣告的速率、协商结果和报告的速度每一步都正确；重复执行“无需改动” |
| 模拟开机（让 NetworkManager 重新激活连接）后网口限速仍然生效 | 通过；真正的重启见 R3 |
| 重复部署时服务不重启 | 第二次部署只打印“无需改动” |
| `build.sh` 之后工作区是干净的 | 通过（以前占位文件 `.keep` 会被清空，版本号带 `.dirty`） |

## 网口：计划之外发现并解决的问题

第一次在板子上验收时，W8e（下载 20MB 回来比对 sha256）失败，下载只有几十 KB/s。逐段排查后确定：**板子的网口协商到千兆时丢包严重**，和网页应用无关。三种状态下的实测：

| 测量 | 千兆（原状） | 强制 100Mbps（关闭自协商） | 自协商，只宣告 10/100（采用） |
|---|---|---|---|
| 板子 → 路由器 ping（30 个） | 丢 15%～25% | 丢 0% | 丢 0% |
| 电脑经 HTTPS 下载 20MB | 约 12 KB/s | 约 4 秒（约 5 MB/s） | 1.8 秒（约 11 MB/s） |
| 电脑经 HTTP 下载 80MB | 没有测 | 17.6 秒（4.8 MB/s） | 7.2 秒（11.6 MB/s） |
| 电脑上传 20MB | 没有测 | 7.1 秒（2.7 MB/s） | 1.7 秒（11.7 MB/s） |
| 板子的 TCP 重传 | 大量超时重传，拥塞窗口掉到 1 | 约 8% | 连续下载 240MB，重传 0 |

原因多半是物理的：网线、水晶头或路由器端口的信号质量在千兆下不够。中间排除了一种做法：关闭自协商、强制 100Mbps 全双工，这时路由器那一侧会用并行检测回落到半双工，两边不一致，速度减半。所以采用的是“自协商保持开启，只把宣告的速率收窄到 10/100”。

处理：新增部署步骤 `board/apply.sh net-100m`（板端 `board/20-link.sh`），装一个 NetworkManager 事件脚本，eth0 每次连上后收窄宣告的速率；`net-auto` 取消。写进了 `board/README.md` 的部署、排错和设计说明。**本人随后决定不换网线，这块板子一直用 100Mbps：所以它是板子网络的固定设置，README 里是正式的部署步骤，`uninstall` 不取消它（改动在提交 `dc05798`，重新验证过卸载再部署）。**

## 怎么实现的

一个 Go 程序 `nasweb`，前端编译成静态文件嵌在里面。电脑上 `webapp/build.sh` 一条命令完成：生成图标 → 构建前端 → 全部测试 → 交叉编译出板子的 arm64 版和电脑本机版。部署沿用文件共享的做法：`board/apply.sh webapp` 把仓库同步到板子、scp 上传可执行文件，再在板子上执行 `board/30-webapp.sh`。

板端脚本 `30-webapp.sh` 分六步，每一步先看现状，已经是目标状态就跳过：

1. **账号和目录**：系统账号 `nasweb`（属组 `nas`，不能登录）；数据目录 `/var/lib/nasweb`（`nasweb:nas`，`700`）；配置目录 `/etc/nasweb`；证书目录 `/etc/nasweb/certs`（`root:nas`，`750`）；回收站 `/srv/nas/.trash`（`nasweb:nas`，`2775`）。
2. **程序**：校验 sha256，和现有的不一样才安装并重启。
3. **证书**：没有 CA 才生成（10 年）。服务器证书有效期为 825 天；板子的名字、IP 变了或剩余不到 30 天就重签，否则不动。
4. **配置**：从模板生成，只存密码的哈希；密码没变就沿用旧哈希，配置不变就不重写。
5. **服务**：systemd 单元 `nasweb.service`，开机自启；程序、证书或配置变了才重启。
6. **自检**：HTTPS 健康检查、HTTP 首页、证书能通过 CA 验证。任何一项不过就带原因退出。

后端几个关键点：

- **路径安全**（`internal/fsx`）：所有操作先把路径规范化，拒绝 `..`、空段、斜杠和空字节，解析后必须落在共享目录或回收站之内；每一级都检查符号链接，指向外面的也不行。越界一律 `400`。
- **登录和会话**（`internal/auth`）：密码用 PBKDF2-HMAC-SHA256（21 万次）核对。会话是随机 32 字节，哈希后存在 `data_dir/sessions.json`，30 天过期，服务重启后还在。同一地址连续失败 5 次后，每次要等 1–5 秒。
- **上传**（`fsx.Upload`）：每次上传带一个 `uid`，内容写进 `.名字.uid.part`；`offset` 和服务端已有的长度不一致返回 `409`，前端据此重新查询进度；传完改名成正式文件，重名时自动改名或按 `overwrite=1` 覆盖；保留浏览器带来的修改时间。
- **回收站**（`internal/fsx/trash.go`）：删除是把条目改名移进 `/srv/nas/.trash/<id>`，旁边写一个 `meta.json` 记原路径；恢复时原名被占用就自动改名。
- **缩略图**（`internal/thumbs`）：按“路径、修改时间、尺寸”算缓存键存成 JPEG；读 EXIF 方向把照片转正；同时最多生成 2 张；不是图片返回 `415`。
- **大文件**：下载用 `http.ServeContent`，支持 `Range`；打包下载边压边传，不在磁盘上落临时文件。
- **HTTPS**：`ListenAndServeTLS` 用配置里的证书文件；不存在的路径回前端入口页；入口页、`sw.js`、清单每次都向服务器确认，带哈希文件名的资源长缓存。

前端是 Vue 3 + TypeScript + Vite，手机优先，六个页面：文件（列表/网格、排序、搜索、面包屑、多选、上传面板）、最近、回收站、设置、安装与证书、登录。手机底部四个标签，电脑上是侧边栏。几个取舍：

- **路由自己写**（`src/router/index.ts`，不到一百行）：只有六个固定页面加一个路径参数，用不上 Vue Router 的功能；hash 路由里文件的路径要逐段编码，自己写更直接。
- **上传**（`src/stores/uploads.ts`）：同时最多传几个文件，分片；出错自动重试，重试前先问服务端已经传了多少，从那里接着传；取消或移除任务时通知服务端删掉临时文件。
- **可安装**：手写的清单和 Service Worker，不用 workbox。Service Worker 的缓存名带构建版本，前端更新后新版本激活时清掉旧缓存。

测试三层：Go 单元和接口测试（`internal/*/_test.go`）；前端单元测试（Vitest）；端到端测试（`webapp/e2e`，Playwright 驱动系统里的 Edge，手机和桌面两种视口各跑一遍）。端到端测试在本机启动的就是编译好的 `nasweb-local.exe`，和板子上跑的是同一个程序；指定 `E2E_BASE_URL` 就直接测板子。每个用例只在根目录下自己建的 `e2e-<戳>` 文件夹里写东西，结束时删掉并清掉它在回收站里的条目。

## 落点

实施分支 `feature/pending-lubancat1n-webapp`，从计划提交 `2a0b726` 起共 20 个提交：

| 文件 | 内容 |
|---|---|
| `webapp/build.sh` | 构建入口：图标、前端、全部测试、交叉编译；`--skip-tests`、`--go-only` |
| `webapp/cmd/nasweb/main.go` | 入口；子命令 `hash`、`verify` |
| `webapp/internal/config/` | 读并校验配置 |
| `webapp/internal/auth/` | `HashPassword`、`VerifyPassword`、登录、会话、限速 |
| `webapp/internal/fsx/` | `fsx.go`（路径安全、列目录、条目）、`ops.go`（新建、改名、移动、复制）、`trash.go`、`search.go`、`upload.go`、`usage*.go` |
| `webapp/internal/thumbs/` | 缩略图缓存、`exif.go` 方向处理 |
| `webapp/internal/api/` | `api.go`（路由、统一错误）、`fs.go`、`transfer.go`（上传、下载、打包、缩略图、文本） |
| `webapp/internal/server/` | 路由、HTTP 和 HTTPS 监听、安全头 |
| `webapp/internal/web/` | 嵌入前端产物并托管 |
| `webapp/icons/gen.go` | 画 PWA 图标 |
| `webapp/frontend/` | 前端源码、`public/`（清单、`sw.js`）、`scripts/version-sw.mjs` |
| `webapp/e2e/` | Playwright 配置、`serve.sh`、`helpers.ts`、7 个用例文件 |
| `webapp/README.md` | 开发说明：构建、调试、测试、接口表、设计要点 |
| `board/apply.sh` | 新增 `webapp`、`net-100m`、`net-auto` 三个步骤 |
| `board/30-webapp.sh` | 板端部署 |
| `board/20-link.sh`、`board/files/nas-link-speed.sh` | 网口限速（计划之外） |
| `board/uninstall.sh` | 回滚加上网页应用（网口限速不动） |
| `board/files/nasweb.service`、`board/files/nasweb-config.json` | systemd 单元和配置模板 |
| `board/README.md` | 改成同时覆盖文件共享和网页应用 |
| `.gitignore`、`.gitattributes` | 忽略前端依赖、构建产物、端到端测试的依赖；全部文本文件固定 LF 换行（板子上是 Linux，脚本带 CRLF 会跑不起来） |

板子上由脚本生成的东西：`/usr/local/bin/nasweb`、`/etc/nasweb/config.json`、`/etc/nasweb/certs/`（`ca.crt`、`ca.key`、`server.crt`、`server.key`）、`/var/lib/nasweb/`、`/srv/nas/.trash/`、系统账号 `nasweb`、`nasweb.service`、`/etc/NetworkManager/dispatcher.d/50-nas-link-speed`。

## 与计划的偏差

| 计划写的 | 实际做法 | 原因 |
|---|---|---|
| 前端用 Vue Router（hash 模式） | 自己写了不到一百行的 hash 路由 | 只有六个固定页面加一个路径参数，用不上路由库的功能；文件路径逐段编码的逻辑自己写更直接，还少一个依赖 |
| Vite 7 | Vite 8、Vitest 5 | 计划写的是“实施时取 npm 上的当前稳定版” |
| `/etc/nasweb/config.json` 属组 `nasweb` | 属组 `nas` | 服务账号 `nasweb` 建在 `nas` 组里（要读共享目录），板上没有单独的 `nasweb` 组 |
| 上传接口：`path`、`name`、`offset`、`overwrite` | 另加 `uid`、`done`、请求头 `X-Mtime`，新增 `DELETE /api/upload` | 同名文件重新上传时不能接到上一次的旧数据上；要能放弃上传、删掉临时文件；要保留手机拍的照片原来的时间 |
| `/api/upload/status` 返回 `{partSize}` | 没传完时 `PUT /api/upload` 也返回 `{partSize}` | 前端少一次往返 |
| `/api/zip` 的参数 `paths[]` | 两种写法 `paths[]` 和 `paths` 都接受 | 兼容不打方括号的客户端 |
| 前端路由五个 | 六个，多了 `#/install`（安装与证书的指引页面） | 计划的功能表里有“安装到主屏幕的引导”，需要地方放分步指引 |
| Service Worker 缓存版本随构建变化 | 做到了：`scripts/version-sw.mjs` 在构建最后把缓存名里的占位符换成产物哈希 | 第一版缓存名是写死的，核对计划时补上 |
| T4 的命令是 `BASE_URL=$base npx playwright test` | `E2E_BASE_URL=$base E2E_PASSWORD=<密码> npm test`，并且测试浏览器按公钥信任板子的证书 | 避免和常见的 `BASE_URL` 环境变量混淆；不信任证书时 Service Worker 注册不了 |
| T3 “电脑上起本机构建版” | 端到端测试自己启动编译好的 `nasweb-local.exe` | 测的和板子上是同一个程序 |
| W11 “用板上 `python3 -m zipfile -l` 列出” | 用电脑上的 Python 列出 | 检查的意思相同 |

计划之外的改动：

- **网口限速**（`board/apply.sh net-100m`、`net-auto`，`board/20-link.sh`，`board/files/nas-link-speed.sh`）。原因见上文“网口”。本人决定一直用 100Mbps，所以它是这块板子网络的固定设置，不属于网页应用本身，`uninstall` 也不动它。
- **排查网口时在板子上做过的事**：临时改过几次网口速率（都已恢复，现在是上面说的限速状态）；建过一个 NetworkManager 连接配置 `eth0-100m` 做实验，已经删除（`/etc/NetworkManager/system-connections/` 是空的，和原来一样）；没有安装新软件包，排查用的 `ping`、`ethtool`、`nstat` 都是系统自带的；留下的临时文件已清理。
- **电脑这边**：Go 1.27.5 解压在用户目录下的 `Programs/Go`（不改系统设置）；前端和端到端测试的 npm 依赖装在各自的 `node_modules`（不进 git）；Playwright 用的是系统里已有的 Edge，没有另外下载浏览器。

## 怎么验证

1. 构建：`webapp/build.sh`。会依次打印“生成图标”“构建前端”“后端测试”“按板子的系统检查一遍”“前端测试”“编译（版本 …）”。
2. 部署：`board/apply.sh webapp`。第一次打印建账号、建目录、装程序、生成 CA、签证书、写配置、装单元、设自启、启动，最后“完成：nasweb 已就绪”。再执行一次只打印“已是目标状态，无需改动。”。
3. 验收检查的命令和期望结果见 `board/README.md` 的“验收”一节，与计划的 W1–W14、T3、T4、R1、R2 一致。
4. 端到端测试打到板子：`cd webapp/e2e && E2E_BASE_URL=https://192.168.31.98 E2E_PASSWORD=<密码> npm test`。
5. 回滚：`board/apply.sh uninstall`，最后一行汇总回滚了什么。

## 遗留

- **网口固定用 100Mbps**：本人认为网线比较差，决定不换线，不关心是不是千兆。上传下载上限约 11MB/s。以后换了好的网线想恢复千兆，执行 `board/apply.sh net-auto`。
- **手机上没有真机验证**：安卓 Chrome 的“安装应用”、iPhone 的“添加到主屏幕”、系统里安装并信任 CA 证书，这几步只核对了条件（清单、图标、Service Worker、证书有效期和用途），需要拿本人的手机试。应用里的“安装与证书”页面有分步指引。
- **上传任务不跨页面保留**：同一次上传里出错重试会接着传；刷新或关掉页面后再传同一个文件，是从头开始。
- **按计划不做的**：分享链接、在线解压、Office 预览和编辑、文件版本、相册时间线、视频转码。多个用户、权限也没有——只有一个密码。
- **安全是按“家里局域网内用”的尺度做的**：密码只存哈希、会话 HttpOnly、路径做了严格检查、服务只能写三个目录；但没有做 CSRF 令牌、登录验证码、失败锁定之类的防护，HTTP 访问也没有强制跳转到 HTTPS。
- **板子的 IP 变化**：证书里写的是当前的 IP，IP 变了再部署一次 `board/apply.sh webapp` 会重签；主屏幕上用旧地址安装的应用要删掉重装。建议在路由器里给板子做 DHCP 地址保留。
- **镜像自带的 FTP 服务（vsftpd，21 端口）还在运行**，这个计划不动它。
