---
title: 鲁班猫家庭网盘 Web 应用：对标主流网盘、可添加到手机主屏幕
summary: 自己设计并实现家庭网盘的 Web 应用：手机优先的界面，功能对标主流网盘，可作为独立应用添加到手机主屏幕；后端是 Go 编译的单个可执行文件，自建 CA 提供 HTTPS
status: Done            # Idea / Draft / Locked / Done
class: L                # S / M / L（成稿时填）
type:                   # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: [webapp, board]
requirements: []
tracker: pending
mr: 无（本地仓库，无远端，无 MR/PR）
---

## Why

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接；第一段句尾有语音输入产生的杂字，引用时省略）：

> 然后这个家庭云服务器安装好程序之后，还需要设计一个网页，能够从网页上去查看文件等内容

> 这个 Web 应用其实要好好设计一下，因为要对标已有的主流功能，而且它能够打包成独立浏览器应用。在家里局域网的情况下，通过浏览器网页打开后，利用浏览器创建独立应用的功能，就能把它放在手机主屏上。
> 账号功能先不用做很完善，因为都在家里用
> 也不用考虑太多安全问题

> 实施吧，多做检查。这轮要把整个服务做好，web应用做好，你自己多做测试

> 不仅仅是做设计，一定要实现

- 目标：给家里的网盘做一个自己设计的网页应用，功能向主流网盘看齐，能当独立应用放在手机主屏幕上用。
- 已定：只在家庭局域网内用；要轻量；账号功能先不做完善；不用太多考虑安全问题；这一轮要实现出来并自己测试。
- 前置：文件共享（计划 `lubancat1n_lan_fileshare`）已上线，共享目录 `/srv/nas/share`（属组 `nas`，权限 2775）。本应用和它读写同一个目录。
- 为什么自己设计：原版 Filebrowser 已于 2026-09-01 归档、不再修复（见 `doc/research/202612201356_鲁班猫1N家庭网盘方案调研.md`），本人也明确要求对标主流网盘、好好设计。

## Ideas and options

本人点名的：

- 功能对标已有的主流网盘。
- 能利用浏览器“创建独立应用 / 添加到主屏幕”的功能放到手机主屏幕。
- 账号功能先不做完善；不用太多考虑安全问题。
- 要实现出来，并自己做测试。

成稿前做的调查全文见附件 [调研报告-网盘功能与安装条件](../20261220_lubancat1n_webapp_plan/调研报告-网盘功能与安装条件.md)（每个事实带来源和原文引文）。要点：

- 主流网盘官方写明的功能：批量上传、分享链接、在线预览（视频、Office 文档）、在线解压、文件版本管理、远程访问、移动端 App。三大网盘网页版的逐项功能在可抓取的官方页面里没有明文，群晖 File Station 的帮助页取不到正文，所以对标清单是“官方写明的功能 + 这些产品的通行做法”。
- 安卓上 Chrome 把网站安装为应用的条件：HTTPS；清单（manifest）含名称、192 和 512 像素的图标、启动地址、`display` 为 standalone 等；用户点过页面且累计浏览 30 秒以上；没装过。
- iPhone 上“添加到主屏幕”不要求 HTTPS；但 Service Worker 只能在 HTTPS（或 localhost）下注册。
- 公共免费 CA 不能给 `192.168.x.x` 或 `.local` 签证书；要 HTTPS 只能自建 CA，并把它装到手机上。苹果对这类 CA 签发的服务器证书有硬性要求：有效期不超过 825 天、域名放在 SAN 里、带 serverAuth 用途、RSA 不低于 2048 位。

## Decision

已由本人定下的：

1. **网页自己设计并实现，功能对标主流网盘。**
2. **能作为独立应用添加到手机主屏幕。**
3. **账号功能先不做完善；不用太多考虑安全问题。**
4. **只在家庭局域网内用，要轻量。**
5. **这一轮直接实现，并由我多做测试。** 下面的选择是我按建议答案定的，本人没有逐项确认过（原话：“实施吧……web应用做好，你自己多做测试”“不仅仅是做设计，一定要实现”）。

按建议答案定的（未逐项确认）：

6. **后端用 Go 写，编译成单个可执行文件放到板子上；前端用 Vue 3。** 理由：板上零依赖、内存占用小，大文件上传下载和视频拖动需要的分段读取由标准库直接支持；Go 自带测试框架，接口可以在电脑上跑测试。备选“直接用板上自带的 Python 3.8”：不用交叉编译，但并发、分段读取、上传都要自己写，Python 3.8 已经停止维护，健壮性差。备选“不依赖任何框架手写前端”：包更小，但列表、弹层、路由都要手写，工作量大、容易出错。
7. **功能范围（第一版）**：

   | 类别 | 做 | 对标依据 |
   |---|---|---|
   | 浏览 | 列表 / 网格切换；按名称、时间、大小排序；面包屑；多选批量操作 | 网盘通行做法 |
   | 查找 | 按文件名搜索（含子目录）；最近修改的文件 | 夸克“智能搜索，一句话找文件” [R3]；网盘通行做法 |
   | 上传 | 多文件；整个文件夹（保留目录结构）；分片断点续传；进度；重名自动改名或覆盖 | 阿里云盘“支持大文件上传和批量上传” [R2] |
   | 下载 | 单文件；多选或整个文件夹打包成 zip；视频音频拖动进度条 | 百度网盘“极速下载” [R1]；网盘通行做法 |
   | 预览 | 图片（缩略图、全屏左右滑）、视频、音频、文本和代码、PDF | 夸克“支持 4K 原画播放” [R3]；网盘通行做法 |
   | 整理 | 新建文件夹、重命名、移动、复制 | 网盘通行做法 |
   | 回收站 | 网页端删除的先进回收站，可恢复、彻底删除、清空 | 网盘通行做法；飞牛的文件版本管理同样是为了“能找回” [R4] |
   | 其他 | 存储空间显示；“安装到主屏幕”的引导；深色模式；手机和电脑两种布局 | 飞牛“飞牛 App，一手掌握 fnOS” [R5] |
   | 不做 | 分享链接、在线解压、Office 在线编辑、文件版本、相册时间线、视频转码 | 前几项是网盘面向公网或多人的功能，本人说账号和安全从简；视频转码对这块板子太重 |

8. **账号只做一个密码。** 密码就是共享用的 `SMB_PASSWORD`（账号名固定为 `SMB_USER`），登录一次 30 天内免登录（重启服务也保留）。不做多个用户、权限和分享链接。
9. **用自建 CA 提供 HTTPS，同时保留 HTTP 访问。** 板上生成一个 CA 和一张服务器证书（名字含 `lubancat.local`、`localhost`、主机名，地址含板子当前的 IP），有效期 825 天。手机装一次 CA 证书后，用 HTTPS 访问就能在安卓上“安装为应用”。不装证书也能用 HTTP 访问，功能齐全，只是不能安装为应用、不能离线打开；iPhone 在 HTTP 下也可以“添加到主屏幕”。HTTP 页面上给出装证书和改用 HTTPS 的指引。
10. **和文件共享读写同一个目录。** 服务用专门的系统账号 `nasweb` 运行，加入 `nas` 组，新建文件的权限与 Samba 的一致（`0664`，属组 `nas`）。回收站放在 `/srv/nas/.trash`（同一个分区，删除就是改名，不搬数据），Samba 那边看不到它。
11. **部署沿用文件共享的做法。** `board/apply.sh` 增加 `webapp` 步骤：电脑上交叉编译出 arm64 可执行文件，上传到板子，再执行板端的 `board/30-webapp.sh`（建账号、装程序、签证书、写配置、起服务、自检）。回滚并入 `board/apply.sh uninstall`。
12. **测试分三层。** Go 单元和接口测试；前端单元测试；用 Playwright 驱动浏览器做端到端测试（手机和桌面两种视口），在本机构建版和板子上各跑一遍。

## Detailed design

### Tech stack

| 层面 | 选型 | 版本 | 用途 | 理由 |
|---|---|---|---|---|
| 后端 | Go，标准库 `net/http`；唯一的第三方依赖 `golang.org/x/image`（缩放图片、解 WebP，放进 vendor） | 1.27（电脑上交叉编译出 linux/arm64） | 文件接口、登录、HTTPS、托管前端 | 见 Decision 6 |
| 前端 | Vue 3 + Vue Router（hash 模式）+ TypeScript + Vite | Vue 3.5、Vite 7（实施时取 npm 上的当前稳定版） | 手机优先的单页应用 | 组件化和路由现成；构建产物是静态文件，嵌进可执行文件。备选见 Decision 6 |
| 可安装应用 | 手写 manifest 和 Service Worker（不用 workbox） | — | 添加到主屏幕、离线打开外壳 | 逻辑很少，不值得引入构建期依赖 |
| HTTPS | OpenSSL 自建 CA | 板上自带 1.1.1f | 签服务器证书 | 公共 CA 不能给局域网地址签证书 [R9] |
| 图标 | Go 小程序画 PNG | — | 192、512、maskable、apple-touch 图标 | 电脑上没有图像工具；安装条件要求 192 和 512 的图标 [R6] |
| 进程管理 | systemd，账号 `nasweb`，授予绑定 80、443 端口的能力 | 系统自带 | 开机自启、退出后重启 | 系统自带 |
| 部署 | `board/apply.sh`（scp + SSH）+ 板端 `30-webapp.sh` | — | 可重复执行、可回滚 | 沿用文件共享的做法 |
| 测试 | Go 自带 `testing`；Vitest；Playwright（用电脑上已装的 Edge） | — | 单元、接口、端到端 | 都能在电脑上跑；Playwright 用系统浏览器，不用再下载 |

给没接触过的人：**PWA（可安装的 Web 应用）** 是普通网页加上两样东西——一份清单（manifest，写明名字、图标、打开后的样子）和一个 Service Worker（离线也能打开页面外壳的脚本）；满足条件后浏览器就允许把它“安装”到主屏幕。**CA 证书**是让手机信任自签 HTTPS 的根证书，装一次即可。

### Architecture

```mermaid
flowchart LR
    subgraph Dev["电脑（Windows）"]
        Src["webapp/ 源码<br/>Go + Vue"]
        Build["build.sh<br/>构建前端、测试、交叉编译"]
        Bin[("nasweb<br/>linux/arm64 可执行文件<br/>内嵌前端")]
        Src --> Build --> Bin
        Apply["board/apply.sh webapp"]
        Bin --> Apply
    end
    subgraph Board["鲁班猫 1N"]
        Svc["nasweb.service<br/>账号 nasweb，属组 nas<br/>HTTP :80  /  HTTPS :443"]
        Cfg[("/etc/nasweb/<br/>config.json、certs/")]
        Share[("/srv/nas/share<br/>共享目录")]
        Trash[("/srv/nas/.trash<br/>回收站")]
        Data[("/var/lib/nasweb<br/>缩略图缓存、会话")]
        Smb["Samba（文件共享）"]
    end
    Phone(["手机 / 电脑上的浏览器<br/>网页或已安装的应用"])
    Apply -->|"scp 上传 + SSH 执行 30-webapp.sh"| Svc
    Svc -.-> Cfg
    Svc -.-> Data
    Svc -->|"读写"| Share
    Svc -->|"删除 = 改名到这里"| Trash
    Smb -->|"读写"| Share
    Phone -->|"HTTPS / HTTP"| Svc
```

浏览和上传的时序：

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant A as nasweb（Go）
    participant F as 共享目录 / 回收站
    B->>A: POST /api/login（密码）
    A->>A: 核对密码哈希，发会话 Cookie（30 天）
    B->>A: GET /api/fs/list?path=照片
    A->>F: 读目录
    A-->>B: 条目列表（名称、类型、大小、时间）
    B->>A: PUT /api/upload（分片，带偏移量）
    A->>F: 追加写到 .part 临时文件
    B->>A: PUT /api/upload（最后一片）
    A->>F: 改名成正式文件（0664，属组 nas）
    B->>A: POST /api/fs/delete
    A->>F: 改名移进回收站，记下原路径
    B->>A: GET /api/raw（Range: bytes=…）
    A-->>B: 206，只回请求的那一段
```

### Directory structure

```
.
├── doc/                         已有
├── board/                       已有：文件共享的部署脚本，这里扩展
│   ├── apply.sh                 改：增加 webapp 步骤（上传可执行文件、执行板端脚本）
│   ├── 30-webapp.sh             新：板端部署 Web 应用
│   ├── uninstall.sh             改：增加回滚 Web 应用
│   ├── files/nasweb.service     新：systemd 单元
│   ├── files/nasweb-config.json 新：配置模板
│   └── README.md                改：增加 Web 应用章节
├── webapp/                      新：Web 应用本体
│   ├── README.md
│   ├── build.sh                 构建前端 → 测试 → 编译（电脑本机版和板子的 arm64 版）
│   ├── go.mod  go.sum  vendor/  Go 模块；x/image 放在 vendor 里
│   ├── cmd/nasweb/main.go       入口：读配置起服务；子命令 hash 生成密码哈希
│   ├── internal/config/         配置的读取与校验
│   ├── internal/auth/           登录、会话、限速
│   ├── internal/fsx/            文件操作：路径安全、列目录、搜索、最近、增删改移复制、回收站、空间
│   ├── internal/thumbs/         缩略图（含 EXIF 方向）与磁盘缓存
│   ├── internal/api/            HTTP 接口
│   ├── internal/server/         路由、HTTP 与 HTTPS 监听
│   ├── internal/web/            前端产物的嵌入与托管（dist/ 不进 git，只留占位）
│   ├── icons/gen.go             生成 PWA 图标的小程序
│   └── frontend/                前端源码
│       ├── package.json  vite.config.ts  tsconfig.json  index.html
│       ├── public/              manifest、sw.js、图标
│       └── src/                 main.ts、App.vue、router.ts、api/、stores/、views/、components/、utils/、styles/
└── .gitignore                   改：忽略前端依赖、构建产物
```

板子上由脚本生成的东西：系统账号 `nasweb`；`/usr/local/bin/nasweb`；`/etc/nasweb/config.json`（root:nasweb，0640）；`/etc/nasweb/certs/`（`ca.crt`、`ca.key`、`server.crt`、`server.key`）；`/var/lib/nasweb`（缩略图缓存、会话记录）；`/srv/nas/.trash`。

### Modules and data

后端模块：

| 模块 | 职责 | 对外接口 | 依赖谁 |
|---|---|---|---|
| `cmd/nasweb` | 读配置、起 HTTP 和 HTTPS 两个监听；`nasweb hash` 从标准输入读密码、输出哈希 | 命令行 | `config`、`server`、`auth` |
| `internal/config` | 读 `config.json`，校验必填项 | `Load(path)` | — |
| `internal/auth` | 核对密码（PBKDF2-HMAC-SHA256，21 万次）、发会话、会话落盘、登录限速 | `Login`、`Logout`、`RequireSession`（中间件） | — |
| `internal/fsx` | 所有文件操作，都先做路径安全检查 | 见下面的接口表 | 操作系统 |
| `internal/thumbs` | 生成缩略图并缓存到磁盘；读 EXIF 方向 | `Get(path, size)` | `x/image` |
| `internal/api` | 把 HTTP 请求转成 `fsx`、`thumbs`、`auth` 的调用，统一错误格式 | 见下面的接口表 | 上面三个 |
| `internal/server` | 路由；不存在的路径回前端入口页；HTTPS | `New(cfg)` | `api`、`web` |
| `internal/web` | 嵌入前端产物，设置缓存头 | `Handler()` | — |

接口（除注明外都要登录；路径参数是相对共享目录的斜杠分隔路径，逐段做 URL 编码，空串表示根目录）：

| 方法与路径 | 入参 | 出参 | 说明 |
|---|---|---|---|
| `GET /api/health` | — | `{"ok":true}` | 不用登录 |
| `GET /ca.crt` | — | CA 证书 | 不用登录，给手机装证书用 |
| `POST /api/login` | JSON `{"password"}` | `204` + 会话 Cookie | 同一地址连续失败 5 次后每次等待 1–5 秒 |
| `POST /api/logout` | — | `204` | — |
| `GET /api/me` | — | `{"user","https","version"}` | 当前是否登录 |
| `GET /api/fs/list` | `path`、`sort=name\|mtime\|size`、`order=asc\|desc` | `{path, entries[]}` | 列目录 |
| `GET /api/fs/search` | `q`、`path`（可选）、`limit` | `{entries[]}`（带 `path`） | 按文件名递归搜索，不分大小写；最多搜 5 秒、500 条 |
| `GET /api/fs/recent` | `limit` | `{entries[]}` | 最近修改的文件，从新到旧 |
| `GET /api/fs/usage` | — | `{total, used, free}` | 共享目录所在分区的空间 |
| `GET /api/fs/meta` | `path` | 条目 | 单个条目 |
| `POST /api/fs/mkdir` | `{path, name}` | 条目 | 新建文件夹，`name` 可含子路径 |
| `POST /api/fs/rename` | `{path, name}` | `{path, entry}` | 重命名 |
| `POST /api/fs/move` | `{paths[], dest}` | — | 移动；跨分区时退化为复制后删除 |
| `POST /api/fs/copy` | `{paths[], dest}` | — | 递归复制 |
| `POST /api/fs/delete` | `{paths[]}` | `{ids[]}` | 移入回收站 |
| `GET /api/trash/list` | — | `{entries[]}`（带原路径、删除时间） | 回收站 |
| `POST /api/trash/restore` | `{ids[]}` | `{paths[]}` | 恢复；原名被占用时自动改名 |
| `POST /api/trash/delete` | `{ids[]}` | — | 彻底删除 |
| `POST /api/trash/empty` | — | — | 清空 |
| `PUT /api/upload` | `path`、`name`、`offset`（可选）、`overwrite`（可选）；请求体是文件内容 | 条目 | 上传。带 `offset` 就从临时文件 `.name.part` 的该位置续写；传完改名成正式文件。重名默认自动改名 |
| `GET /api/upload/status` | `path`、`name` | `{partSize}` | 续传前查已传多少 |
| `GET /api/raw` | `path`、`download=1`（可选） | 文件内容，支持 `Range` | 预览或下载 |
| `GET /api/zip` | `paths[]` | zip 流 | 打包下载 |
| `GET /api/thumb` | `path`、`size` | JPEG | 缩略图，按路径、修改时间、尺寸缓存 |
| `GET /api/text` | `path` | `{text, truncated}` | 文本预览，前 256KB |

- **条目**：`{"name","path","type":"dir"|"file","size","mtime"}`，`mtime` 是 RFC3339 时间。
- **错误**：状态码 400（路径或参数不合法）、401（没登录或密码错）、404、409、500，正文 `{"error","message"}`。
- **路径安全**：拒绝空段、`.`、`..`、含斜杠或空字节的段；解析后必须落在共享目录或回收站之内。越界一律 400。
- **配置**（`/etc/nasweb/config.json`）：`root`、`trash`、`data_dir`、`http_addr`、`https_addr`、`cert_file`、`key_file`、`ca_file`、`username`、`password_hash`。板上不存明文密码，只存哈希。
- **会话**：随机 32 字节，哈希后存在 `data_dir/sessions.json`，30 天过期。Cookie 用 HttpOnly，HTTPS 下加 Secure。
- **缩略图缓存**：`data_dir/thumbs/<键>.jpg`，键由路径、修改时间、尺寸算出，源文件变了自动失效。
- **前端路由**（hash）：`#/login`、`#/files/<路径>`、`#/recent`、`#/trash`、`#/settings`。手机底部四个标签：文件、最近、回收站、设置。
- **Service Worker**：打开页面先走网络、断了用缓存的外壳；带哈希文件名的静态资源直接用缓存；接口永远走网络。版本随构建变化，旧缓存在激活时清掉。
- **标识与失效条件**：应用名“家庭网盘”、短名“网盘”。已安装的应用绑定安装时的地址（IP 或 `lubancat.local` 二者不同），所以板子 IP 变了，用 IP 安装的应用就失效——建议在路由器里给板子保留固定 IP。证书里的 IP 过期或变了，下次部署会重新签。密码变了，已登录的会话作废。

### 核实记录

带来源的全文见附件。编号对应附件里的来源表。

- [R1]–[R3] 百度网盘、阿里云盘、夸克网盘的官方文案（附件来源 23、25、27、26）。
- [R4] 飞牛文件版本管理（附件来源 33）。
- [R5] 飞牛官网与移动 App（附件来源 30）。
- [R6] Chrome 安装条件：web.dev《What does it take to be installable?》，web.dev 直连打不开，经官方 GitHub 源码仓库取得原文（附件来源 1）。
- [R7] iPhone：WebKit 官方博客《Web Push for Web Apps on iOS and iPadOS》——“Since the first iPhone, users could add any website to their Home Screen”；Service Worker 规范要求安全上下文（附件来源 6、9、10）。
- [R8] 苹果对 TLS 服务器证书的要求与手动信任 CA 的步骤（附件来源 12、13）。
- [R9] 公共 CA 不得给内部名字和保留地址签证书；Let's Encrypt 不能给 `localhost` 签（附件来源 20、16）。
- [R10] 2026-12-20 经 SSH 只读检查板子：OpenSSL 1.1.1f、curl 7.68 可用；没有 `nasweb` 用户；80、443 端口没有被占用；共享目录属组 `nas`、权限 2775 已就绪。电脑：Node 22.22.3、npm 10.9.8；Go 官方下载站（golang.google.cn）可达，go1.27.5 的 Windows 压缩包 79MB；npm 源可达。
- **未核实**：Chrome 安卓版是否信任用户安装的 CA（按规范应为安全上下文，但没有找到官方明文）；iOS 在 HTTP 下添加到主屏幕后的全屏表现没有真机验证。这两条在板子部署后需要拿真机确认。

## Acceptance checks

密码从 `board/board.env` 的 `SMB_PASSWORD` 读取，写作 `<密码>`。`base` 指 `https://192.168.31.98`，`jar` 指保存会话 Cookie 的文件。在电脑的 Git Bash 里执行。

| ID | 检查 | 期望结果 |
|---|---|---|
| W1 | `ssh cat@192.168.31.98 'systemctl is-active nasweb; systemctl is-enabled nasweb; ps -o user= -C nasweb \| sort -u'` | `active`、`enabled`、`nasweb` |
| W2 | `curl -sk $base/api/health`；`curl -s -o /dev/null -w '%{http_code}' http://192.168.31.98/` | `{"ok":true}`；`200` |
| W3 | 未登录：`curl -sk -o /dev/null -w '%{http_code}' "$base/api/fs/list?path="` | `401` |
| W4（预期 FAIL） | 错误密码：`curl -sk -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"password":"wrong-password"}' $base/api/login` | `401` |
| W5 | 正确密码：`curl -sk -c $jar -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"password":"<密码>"}' $base/api/login`；再 `curl -sk -b $jar -o /dev/null -w '%{http_code}' "$base/api/fs/list?path="` | `204`；`200`，正文是含 `entries` 的 JSON |
| W6 | 经接口新建文件夹、上传、重命名、删除到回收站、恢复；板上 `stat -c %U:%G:%a /srv/nas/share/<文件>` | 每一步接口成功；文件为 `nasweb:nas:664`；恢复后文件回到原处 |
| W7 | 两边互通：板上 `smbclient` 从共享里取回 W6 上传的文件；从 Windows 往共享里放一张图片，接口列目录能看到，`/api/thumb` 返回 `image/jpeg` | 两边都能看到并读到对方的文件 |
| W8 | 断点续传：先传前一半，查 `/api/upload/status`，再从断点续传其余部分，比对 sha256 | 与原文件相同 |
| W9 | 分段读取：`curl -sk -b $jar -H 'Range: bytes=0-9' -o /dev/null -w '%{http_code} %{size_download}' "$base/api/raw?path=<文件>"` | `206 10` |
| W10（预期 FAIL） | 越界：`$base/api/fs/list?path=../../etc`、`$base/api/raw?path=/etc/passwd`、`$base/api/raw?path=..%2f..%2fetc%2fpasswd` | 都是 `400`，不返回文件内容 |
| W11 | 打包：对一个含两个文件的文件夹请求 `/api/zip`，用板上 `python3 -m zipfile -l` 列出 | `200`，压缩包里是这两个文件 |
| W12 | `GET /api/fs/search?q=<关键字>`、`GET /api/fs/recent` | 搜索返回名字含关键字的条目；最近按修改时间从新到旧 |
| W13 | 板上 `openssl x509 -in /etc/nasweb/certs/server.crt -noout -dates -ext subjectAltName`；`openssl verify -CAfile /etc/nasweb/certs/ca.crt /etc/nasweb/certs/server.crt` | SAN 含 `DNS:lubancat.local` 和板子的 IP；有效期不超过 825 天；`OK` |
| W14 | `curl -sk $base/manifest.webmanifest`、`-I $base/sw.js`、取两个图标 | 清单含 `name`、`display: standalone`、192 和 512 的图标；`sw.js` 带 `Service-Worker-Allowed: /`；图标是 PNG |
| T1 | 电脑上 `cd webapp && go vet ./... && go test ./...` | 全部通过 |
| T2 | 电脑上 `cd webapp/frontend && npm run test -- --run && npm run typecheck` | 全部通过 |
| T3 | 电脑上起本机构建版，`npx playwright test`（手机和桌面两种视口）：登录、浏览、新建、上传、重命名、搜索、删除到回收站、恢复、安装资源 | 全部通过；在 `http://localhost` 上 Service Worker 注册成功 |
| T4 | 端到端打到板子上：`BASE_URL=$base npx playwright test` | 全部通过 |
| R1 | 不重新编译，连续两次 `board/apply.sh webapp` | 第二次输出“无需改动” |
| R2 | `board/apply.sh uninstall` 后 `nasweb` 为 `inactive`；再 `board/apply.sh samba`、`board/apply.sh webapp` | 文件共享和 Web 应用都恢复，共享目录里的文件还在 |
| R3 | 经本人同意重启板子，再跑 W1、W2、W5 | 通过 |

## Steps

1. 工具链：电脑上装 Go（用户目录下解压，不改系统设置）；建 `webapp/` 的 Go 模块和前端工程；写 `build.sh`。
2. 后端：按接口表实现 `fsx`、`auth`、`api`、`thumbs`、`server`、`web`，每个包带测试（T1）。
3. 前端：手机优先的界面，按功能范围表实现；单元测试和类型检查（T2）。
4. 部署：`board/30-webapp.sh`、`apply.sh` 的 `webapp` 步骤、`uninstall.sh` 的回滚、配置模板、systemd 单元。
5. 测试：Playwright 端到端（T3），修到通过。
6. 板上实测：部署，逐条跑 W1–W14、T4、R1、R2，修到通过。
7. 写 `webapp/README.md` 和 `board/README.md` 的 Web 应用章节；写实现报告。

## Result

2026-12-20：实现完成，本地快进合并到 `master`（提交 `6fd3992`，功能分支已删；本地仓库无远端仓库，无 MR/PR）。板子上运行的版本是 `cfd83d1.202612201802`。验收检查 W1–W14、T1–T4、R1、R2 全部通过（W1–W14 共 51 项，端到端测试在本机和板子上各 49 个通过、1 个跳过）。R3（重启板子后复查）于 2026-12-20 18:53 经本人同意重启板子后补做：约 20 秒后板子恢复联网，W1、W2、W5 通过，W1–W14 重跑仍是 51 项全过，网口限速在真正的重启后也生效。

计划之外：验收时查出板子的网口在千兆下丢包 15%～25%（下载只有几十 KB/s），加了部署步骤 `board/apply.sh net-100m` 把网口限速到 100Mbps（约 11MB/s，零重传）。本人认为网线比较差，决定不换线、一直用 100Mbps，所以它是这块板子网络的固定设置（提交 `dc05798` 起 `uninstall` 不再取消它）。手机上“安装应用”和装 CA 证书还没有真机验证。实现报告：`doc/plans/records/20261220_lubancat1n_webapp_plan/implementation.md`。