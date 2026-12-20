# 实现报告：去掉“最近”和“回收站”

计划：[20261221_lubancat1n_webapp_remove_recent_trash.md](../20261221_lubancat1n_webapp_remove_recent_trash.md)（class M，`webapp`、`board` 两个包）

## 做了什么

网页应用里“最近”和“回收站”两个功能整个去掉了：页面、底部导航项、地址、后端接口、配置项、板上的目录。底部只剩“文件”和“设置”。没有回收站以后，删除变成直接删除硬盘上的东西，界面上删什么都只确认一次。

| 验收检查 | 结果 | 怎么验的 |
|---|---|---|
| R1 底部导航只有“文件”“设置” | 通过 | 端到端 `pages.spec.ts`（本机两种方式、板子上各一遍） |
| R2 老地址 `#/recent`、`#/trash` 落到文件页 | 通过 | 同上；单元测试 `router.test.ts` |
| R3（预期 FAIL）五个旧接口都是 `404` | 通过 | 板上 `rcheck.mjs`（六个地址，正文里不带文件名）；Go 测试 `TestAPIRemovedEndpoints`；端到端 `pages.spec.ts` |
| R4 删一个文件：只确认一次，写明无法恢复 | 通过 | 端到端 `multi.spec.ts` 两条；板上 `rcheck.mjs`（接口回 `204`，硬盘上文件没有了） |
| R5 删一个文件夹：只确认一次，取消时还在 | 通过 | 端到端 `multi.spec.ts`；板上 `rcheck.mjs`（整个文件夹连内容没有了） |
| R6（预期 FAIL）删除共享目录本身回 `400` | 通过 | 板上 `rcheck.mjs`：`[""]`、`[".."]`、`[]` 都是 `400`；验收前后根目录的五个原有文件夹一样 |
| R7 板上没有 `.trash`、配置和共享配置里没有它 | 通过 | 部署时两个空的旧目录被自动删除；`rcheck.mjs`：两个目录都不存在，`grep -c` 都是 `0`，`testparm` 正常 |
| R8 电脑上开着文件时经网页删文件夹 | 通过 | 板上 `r8b.mjs`、`r8.ps1`：开着时约 2 秒后回 `409`，提示“还有程序在打开里面的文件，稍后再试”，文件夹还在；关掉文件后十几秒再删成功。没有出现“回成功但文件夹还在” |
| R9 端到端用例跟上 | 通过 | T3、T4 |
| T1 `go vet` + `go test` | 通过 | 7 个包，38 个测试函数 |
| T2 前端单元测试 + 类型检查 | 通过 | 12 个文件，79 个测试 |
| T3 本机端到端两种方式 | 通过 | 设了密码 55 通过 3 跳过；不设密码 51 通过 7 跳过；0 失败 |
| T4 端到端打到板子上 | 通过 | 51 通过 7 跳过，0 失败；硬盘根目录没有留下测试文件 |

板上运行的版本：`ead6a70.202612210645`。连续部署两次 `samba` 和 `webapp`，第二次都打印“已是目标状态，无需改动”。

## 怎么实现的

### 去掉两个功能

- **后端**：`fsx` 不再登记回收站目录，`New` 只接收共享目录；回收站的全部逻辑（原来的 `trash.go`）和“最近”的遍历代码删除。`api` 少了五个接口的登记：`GET /api/fs/recent` 和四个 `/api/trash/*`。它们现在落到路由的默认分支，回 `404`。配置结构体里去掉了 `trash`；旧配置文件原样放着也能读（JSON 里多出来的一项被忽略），也不要求那个目录存在。
- **前端**：`RecentView.vue`、`TrashView.vue`、`api/trash.ts` 删除；`RouteName` 少了两个值，`parseHash` 不再认 `recent`、`trash`，这两个老地址落到默认分支（文件页根目录）。底部导航的两项、应用入口里对应的两个页面、主屏幕图标长按菜单里的“最近”快捷方式（`manifest.webmanifest` 的 `shortcuts`）一并去掉。

### 删除

```mermaid
sequenceDiagram
    participant U as 使用者
    participant V as FilesView
    participant A as api
    participant X as fsx
    participant D as 硬盘（NTFS）
    U->>V: 选中条目，点“删除”
    V-->>U: 确认框（只这一次）：确定删除「名字」吗？删除后无法恢复
    U->>V: 删除
    V->>A: POST /api/fs/delete {paths}
    A->>X: Delete(paths)
    X->>X: 逐项：路径检查、不能是共享目录本身
    X->>D: os.RemoveAll
    alt 删掉了
        D-->>X: 成功
        X-->>A: nil
        A-->>V: 204
        V-->>U: 提示“已删除”，刷新列表
    else 文件夹里的文件还有程序开着（NTFS）
        D-->>X: “不是空的”
        X->>X: 每 200 毫秒再试，最多 2 秒
        X-->>A: 还不行：conflict（还有程序在打开里面的文件，稍后再试）
        A-->>V: 409 + 原因
        V-->>U: 显示原因；列表照样刷新，剩下的条目还选着
    end
```

- 确认框的措辞：单个文件“确定删除「名字」吗？删除后无法恢复”；文件夹“……和里面的全部内容吗？删除后无法恢复”；多项“确定删除这 N 项吗？删除后无法恢复”。
- 多项删到一半失败时，前面几项已经删掉了。这时照样刷新列表，并把已经不存在的条目从多选里去掉：使用者看到的是“剩哪些、还选着”，可以直接再试一次，不会拿着已经删掉的路径反复报“不存在”。
- NTFS 上为什么会有“暂时删不掉”：一个文件要等最后一个打开它的程序关掉，名字才真正从文件夹里消失。Windows 那边通过共享刚读过文件夹里的文件时，`rmdir` 会报“不是空的”。`removeTree` 对这一种错误（`ENOTEMPTY`、`EBUSY`）重试，别的错误立刻报出来。等到头还删不掉时回 `conflict`（HTTP `409`）而不是笼统的“服务器读写文件时出错”，界面才能把原因告诉人。

### 板端

`30-webapp.sh` 不再接收、也不再建回收站目录。它会在 `$share_dir/.trash` 和 `/srv/nas/.trash` 两处找以前留下的回收站目录：是空的就 `rmdir` 并算作一次改动；里面有东西就不动，只打印一句提醒（确认不要了可以手动删）。`apply.sh` 送给板端脚本的变量里，`TRASH_DIR`、`TRASH_ON_DISK` 换成了一个 `SHARE_ON_DISK`（只表示根目录是不是挂好的硬盘，用来决定要不要先检查硬盘挂上了）。配置模板和 Samba 共享配置模板去掉了 `.trash`。

## 落点

| 文件 | 改动 |
|---|---|
| `webapp/internal/fsx/remove.go` | 新增：`Delete`（`remove.go:18`）、`removeTree`（`remove.go:43`，带重试）、`stillOpen`（`remove.go:62`） |
| `webapp/internal/fsx/fsx.go` | `Store` 去掉回收站字段，`New(root)`（`fsx.go:78`）；`checkInside` 去掉回收站那段；`hidden`（`fsx.go:212`）加进 `.fuse_hidden`，`.trash` 留在名单里 |
| `webapp/internal/fsx/search.go` | 删掉 `Recent` 和文件夹队列；`Search`、`Walk` 去掉回收站判断 |
| `webapp/internal/fsx/trash.go`、`trash_leftover_test.go` | 删除 |
| `webapp/internal/fsx/remove_test.go` | 新增：直接删除、开着文件时的重试和报错、系统文件夹不外露 |
| `webapp/internal/api/api.go`、`fs.go` | 去掉五个接口；`delete` 回 `204`（`fs.go:134`） |
| `webapp/internal/config/config.go` | 去掉 `Trash` 字段和必填校验 |
| `webapp/internal/server/server.go` | `fsx.New(cfg.Root)` |
| `webapp/internal/api/api_test.go`、`config_test.go`、`server_test.go`、`fsx_test.go` | 跟着改；新增 `TestAPIRemovedEndpoints`、`TestAPISystemFoldersHidden`、`TestLoadIgnoresOldTrash` |
| `webapp/frontend/src/views/FilesView.vue` | `confirmDeleteText`、`deleteEntries`（`FilesView.vue:208`、`:218`）；`load` 刷新时清理多选（`FilesView.vue:55`） |
| `webapp/frontend/src/router/index.ts`、`App.vue`、`components/AppNav.vue` | 去掉两个页面和路由 |
| `webapp/frontend/src/api/fs.ts`、`types.ts` | `fsDelete` 回空（`emptyOk`）；去掉最近、回收站的类型 |
| `webapp/frontend/src/views/RecentView.vue`、`TrashView.vue`、`api/trash.ts` | 删除 |
| `webapp/frontend/src/components/Icon.vue`、`public/manifest.webmanifest`、`styles/base.css` | 去掉不再用的图标和快捷方式；两项导航靠中间、每项最宽 240px |
| `webapp/e2e/helpers.ts`、`multi.spec.ts`、`pages.spec.ts`、`serve.sh` | 用例跟上；`remove` 按 `204` 判断 |
| `board/apply.sh`、`30-webapp.sh`、`files/nasweb-config.json`、`files/nas-share.conf`、`files/nasweb.service` | 见上面“板端” |
| `README.md`、`webapp/README.md`、`board/README.md` | 不再把这两个当现有功能介绍；写明删除是直接删除、旧接口 `404`、旧配置怎么处理、旧目录怎么处理；`board/README.md` 加了这一轮的验收表（P1–P6） |

## 与计划的偏差

1. **删除只确认一次**（不是偏差，是本人的决定）：计划成稿时我加的是“删文件夹或一次删 3 项以上确认两次”，标了待确认。本人随后明确说“删文件都确认一次即可”，计划先改好、重新锁定，再动代码。验收检查 R4、R5 也是按“只确认一次”写的。
2. **多了一处：刷新列表时清理多选**。计划只写了“删不掉就带着原因报错”。实现时想到多项删到一半的情况：不刷新的话列表还显示着已经删掉的条目，不清理多选的话再点一次会对着不存在的路径报错。这两行是为此加的。
3. **多了一处：`.fuse_hidden…` 加进隐藏名单**。计划里没有。验收 R8 时在真机上顺带测了“删掉一个电脑上还开着的单个文件”：接口立刻回 `204`、名字马上消失，但 NTFS 的驱动（ntfs-3g）会把它的内容先挪到同目录下 `.fuse_hidden0002…` 这样的名字下，等对方关掉才真正消失——这十几秒里它会出现在网页的文件列表里。本机的测试盘上不会出现这个名字，所以之前的测试和上一轮的验收都没碰到。加了隐藏规则和一个测试。
4. **板端脚本送进去的变量改了名**：`TRASH_ON_DISK` 原来身兼两职（建回收站目录、检查硬盘挂上了）。回收站没了以后只剩后一职，改名成 `SHARE_ON_DISK`，和 `10-samba.sh` 用的名字一致。电脑端和板端的脚本在同一个仓库里一起改，手工运行板端脚本的人按提示输入，不受影响。
5. **部署顺序**：这一轮先部署 `samba` 再部署 `webapp`（共享配置里去掉 `.trash`）。重复部署照样是“无需改动”。

## 真机上量到的两个数（R8 相关，以后调参数时参考）

- 电脑上通过共享开着文件夹里的一个文件时，经网页删这个文件夹：请求在约 **2 秒**后返回 `409`（就是 `removeTree` 的重试上限），文件夹还在，提示“还有程序在打开里面的文件，稍后再试”。
- 在电脑上关掉文件以后，Windows 那头还会再握着它 **十来秒**（实测关掉后约 12–14 秒），这期间再删仍然是 `409`；之后就成功。重试上限没有因此调长：真要等十来秒，不如把原因告诉人、让人过一会儿再点一次。

## 怎么验证

```bash
cd webapp && go vet ./... && go test ./...                 # 7 个包全部 ok
cd webapp/frontend && npm run test && npm run typecheck     # 79 个测试通过
webapp/build.sh                                             # 完整构建
cd webapp/e2e && npm test                                   # 设了密码：55 通过 3 跳过
cd webapp/e2e && E2E_NO_PASSWORD=1 npm test                 # 不设密码：51 通过 7 跳过
board/apply.sh samba && board/apply.sh webapp               # 部署；再各跑一次应打印“已是目标状态，无需改动。”
node rcheck.mjs                                             # 板上 R3–R7：28 项通过（脚本不在仓库里，见下）
node r8b.mjs                                                # 板上 R8
cd webapp/e2e && E2E_BASE_URL=https://192.168.31.98 E2E_PASSWORD= npm test   # 打到板子上：51 通过 7 跳过
```

`rcheck.mjs`、`r8b.mjs`、`r8.ps1` 是这一轮验收用的临时脚本，放在电脑的临时目录里，没有进仓库。它们的检查内容已经写成 `board/README.md` 里的验收表（P1–P6），照着表也能手工验。

## 遗留

- **删不掉时没有进度提示**：重试的 2 秒里界面上没有转圈之类的提示，点“删除”以后要等一下才看到结果。
- **删一个还开着没关的单个文件**：接口立刻回成功、名字马上消失，这是对的（它确实已经删了）；硬盘上它的空间要等对方关掉才释放。正常使用感觉不到。
- **Windows 关掉文件后还会多握十来秒**：这是 Windows 的行为，网页应用管不了。刚看完一个视频马上删它所在的文件夹，会提示稍后再试。
- **以前回收站里的东西**：板子上两个 `.trash` 都是空的，部署时已经删掉。没有需要抢救的文件。
- **星标、上传后跳到所在位置**（替代“最近”的办法）：没有做，本人也没有要。
