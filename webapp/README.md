# 家庭网盘 Web 应用（nasweb）

鲁班猫 1N 上家庭网盘的网页应用：手机优先的界面，功能对标主流网盘（浏览、搜索、上传、下载打包、图片视频文本预览、带快进和倍速的视频播放器、新建文件、在线编辑文本），可以添加到手机主屏幕当独立应用用。它和 Samba 文件共享读写同一个目录：板子上是 `/srv/nas/disk`（USB 硬盘的根目录），没接硬盘时是 `/srv/nas/share`。

出于隐私，应用里**没有“最近”和“回收站”**（原因和做法见[这份计划](../doc/plans/records/20261221_lubancat1n_webapp_remove_recent_trash.md)）：网页不设密码，家里人谁打开都能看到这两个页面，而它们会把各个文件夹里的文件名列在一起。所以删除就是直接删除，删掉找不回来，删之前会确认一次。

为什么做、方案怎么定的见[计划](../doc/plans/records/20261220_lubancat1n_webapp.md)和[硬盘与不设密码的计划](../doc/plans/records/20261220_lubancat1n_disk_passwordless.md)；实现过程和测试结果见[实现报告](../doc/plans/records/20261220_lubancat1n_webapp_plan/implementation.md)。怎么部署到板子、怎么在手机上安装见 [board/README.md](../board/README.md)。不熟悉 Go、想知道这套程序是怎么做出来的，看仓库根目录的 [README](../README.md)。

## 组成

一个 Go 程序，内嵌编译好的前端，板上零依赖。

| 目录 | 内容 |
|---|---|
| `cmd/nasweb/` | 入口：读配置起服务；子命令 `hash`、`verify` |
| `internal/config/` | 读并校验配置文件 |
| `internal/auth/` | 密码核对、会话、登录限速 |
| `internal/fsx/` | 文件操作：路径安全、列目录、搜索、新建/改名/移动/复制、删除、新建文件与保存文本、断点上传、空间 |
| `internal/thumbs/` | 缩略图（含 EXIF 方向）与磁盘缓存 |
| `internal/api/` | HTTP 接口 |
| `internal/server/` | 路由、HTTP 和 HTTPS 监听 |
| `internal/web/` | 嵌入前端产物并托管（`dist/` 不进 git，只留占位文件） |
| `icons/gen.go` | 画 PWA 图标的小程序 |
| `frontend/` | Vue 3 + TypeScript 前端；`public/` 里有清单和 Service Worker |
| `e2e/` | Playwright 端到端测试 |
| `build.sh` | 一条命令：图标 → 前端 → 测试 → 编译 |

第三方依赖只有两个：Go 这边是 `golang.org/x/image`（放在 `vendor/`），前端这边是 Vue。路由、Service Worker、图标都是自己写的少量代码，没有再引入库。

## 在电脑上构建

需要 Go 1.27 和 Node.js 22（带 npm）。`build.sh` 找不到 PATH 里的 Go 时，会去用户目录下的 `Programs/Go` 找，不改系统设置。

```bash
webapp/build.sh               # 完整构建：前端、全部测试、编译
webapp/build.sh --skip-tests  # 不跑测试
webapp/build.sh --go-only     # 前端没改时不重新构建前端
```

产物在 `webapp/dist/`：`nasweb-linux-arm64`（放到板子上的，带 `.sha256`）和 `nasweb-local.exe`（电脑本机跑的，端到端测试用它）。版本号是“提交号.时间戳”，工作区不干净时带 `.dirty`。

第一次之前要在 `frontend/` 和 `e2e/` 里各执行一次 `npm ci` 装依赖（`build.sh` 只会自动装 `frontend/` 的）。

## 在电脑上运行和调试

```bash
# 1. 起一个后端：共享目录随便指一个文件夹，密码哈希用 hash 子命令算
mkdir -p /tmp/nas/{root,data}
printf '%s\n' 'my-password' | webapp/dist/nasweb-local.exe hash
# 把输出的哈希填进配置
cat > /tmp/nas/config.json <<'EOF'
{
  "root": "C:/Users/me/AppData/Local/Temp/nas/root",
  "data_dir": "C:/Users/me/AppData/Local/Temp/nas/data",
  "http_addr": "127.0.0.1:18080",
  "username": "cat",
  "password_hash": "这里填 hash 的输出"
}
EOF
webapp/dist/nasweb-local.exe -config "$(cygpath -m /tmp/nas/config.json)"
```

然后打开 <http://127.0.0.1:18080>。不配证书就只开 HTTP；配了 `https_addr`、`cert_file`、`key_file` 才开 HTTPS。不设密码就把 `password_hash` 写成空串。

配置文件的字段（相对路径按配置文件所在的目录补全）：

| 字段 | 说明 |
|---|---|
| `root` | 共享目录（必填） |
| `data_dir` | 缩略图缓存和会话记录（必填） |
| `http_addr` / `https_addr` | 监听地址，如 `:80`、`:443`；为空就不开，两个至少配一个 |
| `cert_file` / `key_file` / `ca_file` | 服务器证书、私钥、CA 证书；开 HTTPS 时前两个必填 |
| `username` | 账号名，只用于显示（必填） |
| `password_hash` | 密码的哈希，由 `nasweb hash` 生成；板上不存明文密码。留空就是不设密码：接口不要求登录，打开就能用（只适合家庭局域网） |

旧版本的配置里还有一项 `trash`（回收站目录）。现在没有回收站了，这一项不再必填；旧配置文件原样放着也能读，它会被忽略。

子命令：`nasweb hash` 从标准输入读密码、输出哈希；`nasweb verify <哈希>` 从标准输入读密码、核对哈希（退出码 0 一致、1 不一致），部署脚本用它判断密码有没有变。

改前端时用热更新：先按上面的方法起后端（监听 `127.0.0.1:18080`），再 `cd frontend && npm run dev`，打开 Vite 打印的地址，`/api` 和 `/ca.crt` 会转发给后端。后端不在 18080 时用 `NASWEB_API_PORT` 指定端口。

## 测试

| 层 | 命令 | 覆盖 |
|---|---|---|
| Go | `cd webapp && go vet ./... && go test ./...` | 路径安全、每个文件操作、直接删除（含有程序开着文件时的重试和报错）、系统文件夹不外露、断点上传、密码和会话（含不设密码）、限速、缩略图和 EXIF 方向、接口整流程、HTTP/HTTPS 监听 |
| 前端 | `cd webapp/frontend && npm run test && npm run typecheck` | 路由、路径编码、上传计划、文件类型判断、格式化、文件名拆分和建议、换行符、复制到剪贴板、视频续播和倍速的记忆、字幕转换和 GBK 兜底、播放器的手势判断、组件和几个页面、浮层与系统返回（`overlayHistory`）、滚动位置（`scrollMemory`） |
| 端到端（本机，设了密码） | 先 `webapp/build.sh`，再 `cd webapp/e2e && npm test` | 用系统里的 Edge 在手机和桌面两种视口下走一遍登录、浏览、新建、改名、移动、上传（含分片）、多选、删除、预览、下载、新建文件与在线编辑（保存、冲突、没保存先问）、复制文件名和路径、重命名只选原名、视频播放器（自动播放、±10 秒、双击、滑动、长按倍速、倍速菜单、拖进度条、续播、上一个 / 下一个、选集、全屏、字幕、放不了、播完、返回、键盘、画中画）、各页面和 PWA 资源；系统返回（`page.goBack()`）、滚动位置、图片手势（双击、捏合、拖动、下滑） |
| 端到端（本机，不设密码） | `cd webapp/e2e && E2E_NO_PASSWORD=1 npm test` | 同上，另加“打开就是文件页、设置页没有退出登录”；只有设了密码才有意义的几个用例跳过 |
| 端到端（板子） | `cd webapp/e2e && E2E_BASE_URL=https://192.168.31.98 E2E_PASSWORD=<密码> npm test`（板子上不设密码时写 `E2E_PASSWORD=`） | 同上，打的是板子上的真实部署 |

端到端测试在本机启动的是编译好的 `nasweb-local.exe`（临时目录、独立端口），测的和板子上跑的是同一个程序，所以前端改了要先重新构建。测试只在根目录下自己建的 `e2e-<戳>` 文件夹里写东西，结束时删掉，所以打到真实硬盘上也安全。需要电脑上有 Edge；没有的话把 `e2e/playwright.config.ts` 里的 `channel` 去掉，并执行 `npx playwright install chromium`。视频播放器的用例用的视频是让浏览器现场录的 12 秒小视频（`helpers.ts` 的 `makeClip`），录一次存到系统的临时目录里；仓库里不放二进制文件。

在 Windows 的 Git Bash 里写验收脚本要注意：把带中文的参数交给 `curl.exe`、`powershell.exe` 这类原生程序时，中文会变成 GBK，发出去的就是乱码。要么先把中文做百分号编码，要么改用 Node 这类按 UTF-8 处理参数的程序发请求。

## 接口

都在 `/api/` 下，除注明外都要登录（会话 Cookie `nasweb_session`）；不设密码时全部不用登录。路径参数是相对共享目录的斜杠分隔路径，每一段单独做 URL 编码；空串是根目录。错误统一是 `{"error","message"}`：400 参数或路径不合法、401 没登录或密码错、404 不存在、409 冲突、500。

| 方法与路径 | 入参 | 出参 | 说明 |
|---|---|---|---|
| `GET /api/health` | — | `{"ok":true}` | 不用登录 |
| `GET /ca.crt` | — | CA 证书 | 不用登录；手机装证书用 |
| `POST /api/login` | JSON `{"password"}` | `204` + 会话 Cookie | 同一地址连续失败 5 次后，每次要等 1–5 秒（`429`，带 `Retry-After`）。不设密码时谁来都成功 |
| `POST /api/logout` | — | `204` | — |
| `GET /api/me` | — | `{"user","https","version","password"}` | 当前登录状态；`password` 表示有没有设密码 |
| `GET /api/fs/list` | `path`、`sort=name\|mtime\|size`、`order=asc\|desc` | `{path, entries[]}` | 列目录，文件夹在前 |
| `GET /api/fs/search` | `q`、`path`（可选）、`limit` | `{entries[], complete}`（条目带 `path`） | 按文件名递归搜索，不分大小写；最多 5 秒、500 条（上限 1000）。到时间或到条数就停，`complete` 是 `false`，表示结果可能不全 |
| `GET /api/fs/usage` | — | `{total, used, free}` | 共享目录所在分区的空间 |
| `GET /api/fs/meta` | `path` | 条目 | 单个条目 |
| `POST /api/fs/mkdir` | `{path, name}` | 条目 | 新建文件夹，`name` 可以含子路径 |
| `POST /api/fs/create` | `{path, name}` | 条目 | 新建空文件；同名已经存在回 `409`，不覆盖。`name` 不能带路径分隔符 |
| `POST /api/fs/rename` | `{path, name}` | `{path, entry}` | 重命名 |
| `POST /api/fs/move` | `{paths[], dest}` | — | 移动；跨分区时复制后删除 |
| `POST /api/fs/copy` | `{paths[], dest}` | — | 递归复制，重名自动改名 |
| `POST /api/fs/delete` | `{paths[]}` | `204` | 直接删除，文件夹连里面的内容一起。没有回收站，删掉就找不回来。文件夹里的文件还有程序开着时会暂时删不掉：稍等重试，最多约 2 秒；还不行回 `409`，`message` 里说明原因 |
| `PUT /api/upload` | `path`、`name`、`uid`、`offset`、`done`、`overwrite`；请求体是这一片的内容 | 没传完：`{"partSize"}`；传完：条目 | 分片上传，见下 |
| `GET /api/upload/status` | `path`、`name`、`uid` | `{"partSize"}` | 续传前查已经传了多少 |
| `DELETE /api/upload` | `path`、`name`、`uid` | `204` | 放弃上传，删掉临时文件 |
| `GET /api/raw` | `path`、`download=1`（可选） | 文件内容，支持 `Range` | 预览或下载；网页能执行的内容（HTML、SVG 等）一律按附件下载 |
| `GET /api/zip` | `paths[]`（也接受 `paths`） | zip 流 | 打包下载，边压边传 |
| `GET /api/thumb` | `path`、`size` | JPEG | 缩略图；不是图片返回 `415` |
| `GET /api/text` | `path` | `{text, truncated}` | 文本预览，前 256KB |
| `PUT /api/text` | `{path, text, mtime?}` | 条目 | 保存文本：用 `text` 替换文件的全部内容。`mtime` 是开始编辑时文件的修改时间（条目里的 `mtime` 原样带回来）；从那时起文件被别处改过了回 `409`，不带就不核对。先写临时文件再改名替换，中途出错原文件不变；原文件被别的程序打开、替换不了时回 `409` 并说明原因。不是文本文件（开头有空字节）回 `415`；`text` 超过 256KB 或请求体超过 2MB 回 `413` |

条目：`{"name","path","type":"dir"|"file","size","mtime"}`，`mtime` 是 RFC3339 时间。

以前的 `GET /api/fs/recent` 和 `/api/trash/list`、`/api/trash/restore`、`/api/trash/delete`、`/api/trash/empty` 已经去掉，访问一律 `404`。不能只藏页面：不设密码时接口谁都能调，留着接口等于还留着那两个功能。

**上传**：每个文件带一个自己生成的 `uid`，内容先写进 `.名字.uid.part` 临时文件。`offset` 是这一片在文件里的起始位置，和服务端已有的长度不一致返回 `409`（说明中间漏了一片），要先用 `/api/upload/status` 查一下。`done=1` 表示传完了，服务端把临时文件改名成正式文件。重名时默认自动改名，`overwrite=1` 才覆盖。请求头 `X-Mtime` 可以带上文件的修改时间（毫秒时间戳），用来保留手机拍的照片原来的时间。

**路径安全**：拒绝空段、`.`、`..`、含斜杠或空字节的段，解析后必须落在共享目录之内，符号链接指向外面也不行。越界一律 `400`。

**藏起来的条目**：各系统的杂项文件（`.DS_Store`、`Thumbs.db`、`._*`）、上传中的 `.part`，以及 NTFS 盘上的 `$RECYCLE.BIN`、`System Volume Information`、已删除但还有程序开着的 `.fuse_hidden*`，和以前回收站留下的 `.trash`（硬盘上可能还有一个没清掉的），列目录、搜索、打包都跳过它们。只藏界面：在 Windows 那边的共享里看不到系统文件夹是靠 Samba 的 `veto files`。

## 设计要点

- **密码和会话**：密码用 PBKDF2-HMAC-SHA256（21 万次）存哈希。会话是随机 32 字节，哈希后存在 `data_dir/sessions.json`，30 天过期，重启服务也还在。Cookie 是 HttpOnly，HTTPS 下加 Secure。`password_hash` 留空就是不设密码：这时接口不要求登录，登录接口谁来都成功（前端在设了密码和没设密码两种情况下走的代码是一样的）。
- **和 Samba 的互通**：新建的文件权限 `0664`、属组 `nas`（由 systemd 的 `UMask=0002` 和服务账号的属组保证），Samba 那边同组可写。
- **没有“最近”和“回收站”**（本人出于隐私的要求）：这两个页面、导航项、后端接口全部移除，底部只剩“文件”和“设置”；老地址 `#/recent`、`#/trash` 落到文件页。代价是删除变成直接删除：界面上删什么都只确认一次，确认框里写明“删除后无法恢复”。这和文件共享那边一致——在 Windows 里通过共享删除，本来就是直接删除。板上以前留下的 `.trash` 目录，部署时是空的就删掉，里面还有东西就不动。
- **在 NTFS 硬盘上（ntfs-3g）**：文件没有各自的权限位，权限由挂载参数统一决定，`chmod` 会被拒绝；只有文件的主人（共享账号）能指定修改时间，这个服务的账号不是主人。所以设权限、设修改时间这两步在“被文件系统拒绝”时不报错（`fsRefuses`），别的错误照常报。代价：网页上传到 NTFS 盘的文件不保留原来的修改时间。另外，一个文件要等最后一个打开它的程序关掉，名字才真正从文件夹里消失：Windows 那边通过共享刚读过某个文件夹里的文件时，马上在网页里删除这个文件夹，它会暂时报“不是空的”。这时删除会稍等重试，最多约 2 秒；还不行就回 `409` 并说明原因（`fsx/remove.go` 的 `removeTree`），不会报成成功而东西还在。在真机上实测（Windows 通过共享开着文件夹里的一个文件）：开着时删除，约 2 秒后回 `409`，文件夹还在；关掉文件以后 Windows 还会替你多握着它十几秒，这期间再删仍是 `409`，之后就成功。删掉一个还开着的**单个文件**则立刻回 `204`、名字马上消失；关掉之前，驱动先把它的内容放在同目录下一个 `.fuse_hidden…` 的隐藏名字下（界面上不显示）。
- **大盘上的搜索**：搜索要遍历目录。盘上文件很多时（实测 4TB 的盘有十万个以上的文件，整棵树走一遍热的时候也要一分钟），遍历不能没有上限：最多 5 秒。没走完就如实告诉前端（`complete: false`），页面上提示只是一部分。
- **缩略图**：按“路径、修改时间、尺寸”算缓存键存成 JPEG，源文件变了自动失效；读 EXIF 方向把照片转正；同时最多生成 2 张，不拖慢浏览。
- **前端路由**：hash 路由（`#/files/<路径>`、`#/settings`、`#/install`、`#/login`），路径逐段编码。实现是 `src/router/index.ts` 里一百行出头的代码，没有引入 Vue Router——只需要四个固定页面加一个路径参数。为什么做、怎么定的见[返回键与手势的计划](../doc/plans/records/20261221_lubancat1n_webapp_nav_ux.md)。
- **浮层和系统返回**（`src/utils/overlayHistory.ts`）：预览、对话框、底部菜单、搜索层、多选状态都算浮层。每打开一层，就往浏览器历史里压一条地址不变的记录；安卓的返回键、返回手势退回的是这条记录，应用收到 `popstate` 后只关掉最上面的一层，页面不动。用界面上的按钮关浮层时把这条记录退回去。跳转页面前先把浮层全部关掉、等记录退干净，否则新页面会压在浮层的记录后面，下次按返回会先落到一条“页面没变”的记录上。刷新以后带着浮层标记的记录会被自动退掉。关闭函数还可以返回 `KEEP_OPEN` 表示“这一层先不关”（编辑器里还有没保存的修改时用）：它被放回原来的位置并补压一条记录，系统返回先轮到它弹出的确认框。自己触发的几次后退还有没到货时不对账，否则会多退一层。
- **在线编辑文本**（`src/components/PreviewHost.vue`、`internal/fsx/edit.go`）：只对能完整显示的文本开放（不超过 256KB）。保存带着“开始编辑时文件的修改时间”，后端发现文件在这期间被别处改过了就回 `409`，界面在编辑框上方给出“重新加载”“仍然保存”两个选择（不弹框：点框外面就等于“仍然保存”，太容易误盖）。后端先写同目录下的临时文件再改名替换，中途出错原文件不变。在 NTFS 硬盘上实测：原文件正被电脑上的程序通过共享开着时也能替换——驱动把旧的一份挪到一个界面上看不到的隐藏名字（`.fuse_hidden…`）下，等那个程序关掉、Windows 松手以后才消失；别的文件系统上替换不了时回 `409` 并说明原因。还有没保存的修改时，取消、关闭、系统返回都会先问一句。文件原来的换行符（Windows 的 `\r\n`）保存时保持不变（`utils/text.ts`）。为什么做、怎么定的见[新建文件与在线编辑文本的计划](../doc/plans/records/20261221_lubancat1n_webapp_file_ops.md)。
- **滚动位置**（`src/utils/scrollMemory.ts`）：每个文件夹离开时的位置记在内存里（最多 200 个），返回或前进时回到离开的位置，新进入的文件夹从顶部开始。浏览器自带的滚动恢复关掉了（`history.scrollRestoration = 'manual'`）：它在回退时试图恢复，但那时列表还没加载出来，恢复不了，反而把位置弄乱——这就是以前“返回后位置变了”的原因。
- **图片查看的手势**（`src/components/ImageViewer.vue`）：手指、鼠标、触控笔统一走指针事件。双击放大到 2 倍、以点的地方为中心；双指捏合以两指中点为中心；放大后单指拖动有边界（图片边缘最多越过屏幕 40 像素）；单击切换顶栏和文件名；没放大时左右滑翻页、下滑关闭。单击要等 280 毫秒看有没有第二下，所以比双击慢半拍。太靠边的地方双击时，“不把图片拖出屏幕”优先于“对准手指”。
- **视频播放器**（`src/components/VideoPlayer.vue`）：预览视频时不再用浏览器原生的控制条。快进 / 快退有四种办法：±10 秒按钮、双击画面两侧（中间是暂停 / 继续）、在画面上左右滑动（一屏宽算 90 秒，手指往下超过 60 像素以后灵敏度降到五分之一，用来精调；松手才跳）、拖进度条。倍速 0.5–2.0 六档，记住上次选的，长按画面在当前倍速上再加倍（最多 4 倍）。续播：每个视频看到的位置按“路径的指纹”记在浏览器里（存储里不出现路径和文件名），离结尾不到 5 秒的不记。同一个文件夹里上一个 / 下一个、选集；全屏（横的视频、竖着的手机时试着转成横向；iPhone 上用系统播放器的全屏）、画中画；同名字幕（`.srt` / `.vtt`，取原始字节在前端解码，GBK 兜底）；通知栏和耳机线控；电脑键盘。手势的判断在 `useVideoGestures.ts`：只用指针事件，按下时先不确定是哪种，移动超过 10 像素是滑动、按住 400 毫秒是长按、抬起时没动是点按（280 毫秒内连两下是双击）。倍速菜单和选集列表画在播放器里面（全屏时浏览器只显示全屏的元素和它的子孙），但照常登记为浮层。三处容易踩的坑：有的视频头部没写时长（微信、部分安卓手机录的），要先跳到一个很大的时间点把时长算出来，算完一定要跳回该放的位置；浏览器一换视频就把播放速度重置成默认值，所以把“默认速度”也设成用户选的；关预览时要在卸载以前记进度、先暂停，卸载钩子里视频元素的引用已经空了。为什么做、怎么定的见[视频播放器的计划](../doc/plans/records/20261221_lubancat1n_webapp_video_player.md)。
- **Service Worker**：手写的，约一百行。打开页面先走网络、断了用缓存的外壳；带哈希文件名的脚本和样式直接用缓存；接口永远走网络。缓存名带构建版本（`scripts/version-sw.mjs` 在构建最后写入），前端更新后新版本激活时清掉旧缓存。
- **可安装（PWA）**：手写的清单（名字、192/512/maskable 图标、`display: standalone`）加上 Service Worker。安卓上 Chrome 要求 HTTPS，所以手机要先装板子的 CA 证书再改用 `https://` 访问，应用里的“安装与证书”页面有分步指引。
