---
title: 鲁班猫家庭网盘 Web 应用：去掉“最近”和“回收站”
summary: 出于隐私，去掉网页应用的“最近”和“回收站”两个功能：页面、导航项、后端接口全部移除，底部只留“文件”和“设置”；回收站去掉以后删除就是直接删除、无法恢复，删除前确认一次，对话框里写明
status: Done            # Idea / Draft / Locked / Done
class: M               # S / M / L（成稿时填）
type:                   # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: [webapp, board]
requirements: []
tracker: pending
mr: 无（电脑上没有 gh，开不了 PR；本地快进合并后推送，见 Result）
---

## Why

本人原话（触发来源：2026-12-21 会话里的直接请求，未附链接）：

> 1 再讨论一下，如果 最近 这个功能不做的话，有什么可以替代，这个功能出于隐私，不做了

> 回收站功能也不要了，最近 功能也不要了
> 就先保留 文件 和 设置 两个页面

> 删文件都确认一次即可

- 目标：网页应用里不再有任何跨文件夹列出文件的地方。网页不设密码，家里谁打开都能看到“最近”和“回收站”里的文件名和路径，本人不想要这个。
- 前置：网页应用（`lubancat1n_webapp`）和硬盘（`lubancat1n_disk_passwordless`）都已上线。
- 批准方式：本人直接指示了要去掉什么、留下什么；删除怎么确认也是本人定的（第二段原话），不再有待确认的取舍。

## Ideas and options

- 去掉“最近”（本人明确要的）：页面、底部导航项、地址 `#/recent`、后端接口 `GET /api/fs/recent`。
- 去掉“回收站”（本人明确要的）：页面、底部导航项、地址 `#/trash`、后端四个接口（列表、恢复、彻底删除、清空）、配置里的回收站目录、板上的 `.trash` 目录。
- 底部只留“文件”“设置”（本人明确要的）。“设置”里的“安装到主屏幕”说明页是它的子页，手机上安装要用，保留；设了密码时的登录页保留。
- 回收站去掉以后“删除”怎么办：直接删除，无法恢复。删什么都只确认一次（本人明确要的），确认框里写明删除后找不回来。
- 没选的做法：删文件夹或一次删多项时多确认一次。这是我最初加的，本人明确不要。
- 我上一轮建议的替代功能（给文件夹加星标、上传后跳到所在位置）：这一轮先不做（本人没有要）。

## Decision

1. **去掉“最近”。** 前端的页面、导航项、路由，后端的接口和那段遍历目录的代码，全部移除。只藏页面不够：不设密码时接口是公开的，直接访问地址照样拿得到列表。
2. **去掉“回收站”。** 前端的页面、导航项、路由，后端的四个接口和回收站的全部逻辑，全部移除。配置文件里不再有回收站目录；部署时不再建 `.trash`；板上以前留下的 `.trash` 目录是空的就删掉（不是空的就不动）。
3. **删除就是直接删除，没有回收站。** 删什么都只确认一次，不分文件、文件夹还是多项；确认框里写明“删除后无法恢复”，删文件夹时写明连里面的内容一起删。不再多问一次（本人要求）。这和文件共享那边一致：在 Windows 里通过共享删除，本来就是直接删除。
4. **底部导航只剩“文件”和“设置”。** 以前存的地址 `#/recent`、`#/trash` 打开时落到文件页。
5. **保留的保护不变**：不能删除共享目录本身；路径越界照旧拒绝；列目录、搜索、打包照旧跳过 NTFS 盘上的系统文件夹。板上以前留下的 `.trash` 文件夹如果里面还有东西、没被清掉，照旧不显示（同系统文件夹）。
6. **不做替代功能。** 星标、上传后跳转以后想要再提。

## Detailed design

### Tech stack

不引入任何新东西，只做删除和收尾。

| 层面 | 选型 | 版本 | 用途 | 理由 |
|---|---|---|---|---|
| 后端 | Go 标准库（已有） | 1.27 | 直接删除：`os.RemoveAll` | 沿用 |
| 界面 | Vue 3（已有） | 3.5 | 删页面、改删除的确认 | 沿用 |

### Architecture

删除的流程（没有回收站以后）：

```mermaid
sequenceDiagram
    participant U as 使用者
    participant F as FilesView
    participant A as api
    participant X as fsx
    U->>F: 选中条目，点“删除”
    F-->>U: 确认框：确定删除「名字」吗？删除后无法恢复
    U->>F: 确定（只确认这一次）
    F->>A: POST /api/fs/delete
    A->>X: Remove
    X->>X: 逐项删除（不碰共享目录本身）
    alt 文件夹里的文件还有程序开着（NTFS 上常见）
        X->>X: 稍等重试，最多约 2 秒
        X-->>A: 还不行就报“还有程序在打开里面的文件，稍后再试”
    else 删掉了
        X-->>A: 成功
    end
    A-->>F: 204，或带原因的错误
    F-->>U: 提示已删除，刷新列表
```

### Directory structure

```
webapp/
  internal/fsx/trash.go                 删除：换成 remove.go（直接删除和重试）
  internal/fsx/trash_leftover_test.go   删除
  internal/fsx/search.go                改：去掉 Recent 和文件夹队列
  internal/fsx/fsx.go                   改：去掉回收站目录的登记和判断；New 只接收共享目录
  internal/config/config.go             改：不再有 trash
  internal/api/api.go、fs.go            改：去掉五个接口；删除接口回 204
  frontend/src/views/RecentView.vue     删除
  frontend/src/views/TrashView.vue      删除
  frontend/src/api/trash.ts             删除
  frontend/src/components/AppNav.vue    改：导航只剩两项
  frontend/src/router/index.ts          改：去掉两个路由
  frontend/src/views/FilesView.vue      改：删除的确认
  e2e/multi.spec.ts、pages.spec.ts、helpers.ts   改：去掉回收站和最近页的用例
board/
  apply.sh、30-webapp.sh                改：不再传、不再建回收站目录；清掉空的旧目录
  files/nasweb-config.json              改：去掉 trash
  files/nas-share.conf                  改：veto files 里去掉 .trash
```

### Modules and data

接口的变化：

| 方法与路径 | 以前 | 现在 |
|---|---|---|
| `GET /api/fs/recent` | 最近修改的文件 | 没有了，`404` |
| `GET /api/trash/list`、`POST /api/trash/restore`、`POST /api/trash/delete`、`POST /api/trash/empty` | 回收站 | 没有了，`404` |
| `POST /api/fs/delete` | 移进回收站，`200` 带条目编号 | 直接删除，`204` |

关键约定：

- `fsx.New(root)` 只接收共享目录。旧配置文件里多出来的 `trash` 一项会被忽略，不会报错。
- 删除文件夹时，如果里面的文件还有程序开着（Windows 那边通过共享刚读过），NTFS 上文件夹会暂时报“不是空的”：稍等重试，最多约 2 秒；还不行就带着原因报错，不会出现“界面说删了、东西还在”。
- 板上清理只删空目录（`rmdir`），`.trash` 里有东西时不动它。

## Acceptance checks

| ID | 检查 | 期望结果 |
|---|---|---|
| R1 | 打开网页看底部导航 | 只有“文件”“设置”两项 |
| R2 | 地址栏直接打开 `#/recent`、`#/trash` | 都落到文件页 |
| R3（预期 FAIL） | `curl -sk -o /dev/null -w '%{http_code}' https://192.168.31.98/api/fs/recent`；对 `/api/trash/list`、`/api/trash/restore`、`/api/trash/delete`、`/api/trash/empty` 各来一次 | 都是 `404` |
| R4 | 网页里删一个自己上传的文件 | 确认框里写着“删除后无法恢复”，只出现这一次；确认后文件从列表消失，板上 `ls` 也没有了 |
| R5 | 网页里删一个自己建的文件夹 | 同样只确认一次；取消时文件夹还在；确认后整个文件夹没有了，没有再弹第二个确认框 |
| R6（预期 FAIL） | 用接口删除共享目录本身：`{"paths":[""]}` | `400`；硬盘上原有的文件夹都还在 |
| R7 | 板上 `ls -d /srv/nas/disk/.trash /srv/nas/.trash`、`grep -c trash /etc/nasweb/config.json`、`grep -c '.trash' /etc/samba/smb.conf.d/nas-share.conf` | 前两个目录都不存在；后两个都是 0 |
| R8 | Windows 那边刚打开过某个测试文件夹里的文件，立刻经网页删除这个文件夹 | 要么删掉了，要么提示“还有程序在打开里面的文件，稍后再试”；不会提示成功而文件夹还在 |
| R9 | 端到端测试跑完 | 回收站和最近页的用例已经去掉，其余在本机两种方式、板子上各跑一遍都通过 |
| T1 | `cd webapp && go vet ./... && go test ./...` | 通过（含直接删除、不能删共享目录本身、有程序开着时的重试和报错的用例） |
| T2 | `cd webapp/frontend && npm run test && npm run typecheck` | 通过 |
| T3 | 端到端测试在本机跑两遍：`cd webapp/e2e && npm test`、`E2E_NO_PASSWORD=1 npm test` | 设了密码的全部通过；不设密码的除了只有设了密码才有意义的用例（跳过）以外全部通过 |
| T4 | `cd webapp/e2e && E2E_BASE_URL=https://192.168.31.98 E2E_PASSWORD= npm test` | 同 T3 的不设密码那一种 |

验收时的删除只动测试自己建的文件和文件夹，硬盘上原有的内容不碰。

## Steps

1. 后端：去掉“最近”和回收站，删除改成直接删除（带重试和报错），`New` 只接收共享目录，更新测试。R3、R6、T1。
2. 前端：删两个页面和导航项、路由、接口封装，改删除的确认。R1、R2、R4、R5。
3. 板端脚本：不再建回收站目录，清掉空的旧目录，共享配置去掉 `.trash`。R7。
4. 构建，本机端到端两种方式（T2、T3），部署，板上验收 R1–R8，打到板子上的端到端（T4）。
5. 更新 `board/README.md`、`webapp/README.md`、根目录 `README.md`（不再把这两个当功能介绍）；实现报告。

## Result

2026-12-21：实现完成，本地快进合并到 `master`（提交 `431ba11`，功能分支已删）。电脑上没有 `gh`，开不了 PR，和上一轮一样本地合并后推送。板上运行的版本是 `ead6a70.202612210645`。验收检查 R1–R9、T1–T4 全部通过：本机端到端设了密码 55 通过 3 跳过、不设密码 51 通过 7 跳过；打到板子上 51 通过 7 跳过；R8 在真机上实测，开着文件时删文件夹约 2 秒后回 `409` 并说明原因，关掉文件后十几秒再删成功。

计划之外，都是真机上才看到的：删掉一个电脑上还开着的单个文件后，NTFS 的驱动会留一个 `.fuse_hidden…` 的名字在文件夹里，加进了隐藏名单；Windows 关掉文件后还会再握着它十来秒，这段时间里删除照样回 `409`。实现报告：`doc/plans/records/20261221_lubancat1n_webapp_remove_recent_trash_plan/implementation.md`。