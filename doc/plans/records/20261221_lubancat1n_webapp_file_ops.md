---
title: 鲁班猫家庭网盘 Web 应用：新建文件与在线编辑文本
summary: “添加”菜单里可以新建空文件；文本文件能在网页里直接改并保存（保存时发现别处改过会提醒，不会盖掉）；另外加两个小的文件操作：复制文件名和路径、重命名时默认只选中名字
status: Draft          # Idea / Draft / Locked / Done
class: M               # S / M / L（成稿时填）
type:                   # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: [webapp]
requirements: []
tracker: pending
mr:                   # gsw-ship 开完 MR/PR 后填链接
---

## Why

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接）：

> 也支持一些文件操作，比如新建文件，新建文件夹等

- 目标：不连电脑、不开文件共享，只在手机上也能在网盘里建文件、改文本。
- 前置：网页应用（`lubancat1n_webapp`）和硬盘（`lubancat1n_disk_passwordless`）都已上线。新建文件夹已经有了（“添加”菜单里），这一轮不动它。
- 批准方式：本人点名的是“新建文件”；“等”字里包含什么没有具体说，下面的取舍按建议答案定，标“待确认”。

## Ideas and options

- 新建文件（本人点名的）。
- 新建的如果是文本文件，建完直接能写内容。只建一个空文件用处不大，所以配一个在线编辑（建议，待确认）。
- 文本文件在线编辑并保存（建议，待确认）。
- 保存时发现文件在别处被改过，提醒而不是直接盖掉（建议，待确认）。
- 复制文件名、复制路径（单项菜单里）（建议，待确认）。
- 重命名时默认只选中原名、不选中扩展名（建议，待确认）。
- 没选进这一轮的：在网盘里解压压缩包、批量重命名、直接改图片。都更重，用到再说。

## Decision

1. **新建文件**：“添加”菜单里多一项“新建文件”。输入带扩展名的名字，在当前文件夹里建出一个空文件。同名已存在时不覆盖，提示“已经存在”，并把输入框改成“名字 (1).扩展名”让人直接改。
2. **在线编辑文本**：文本预览里加“编辑”按钮，变成可编辑的文本框，有“保存”“取消”。只对能完整显示的文本开放（不超过 256KB，和预览的上限一样）。保存就是用文本框里的内容替换整个文件。
3. **保存不会把文件弄坏**：先写到同目录下的临时文件，写完再改名替换原文件；中途出错，原文件还是原来的样子。
4. **不盖掉别处的修改**：编辑时记下文件的修改时间，保存时一起交给后端。后端发现文件现在的时间和它对不上，就不保存，回“冲突”；界面提示“文件在别处被改过了”，让人选“重新加载”或“仍然保存”。
5. **小操作**：单项菜单里加“复制文件名”“复制路径”；重命名时默认只选中原名。
6. **只加文本，不加别的**：图片、压缩包这些不能在网页里改；编辑器也就是一个多行文本框，不做语法高亮。
7. **和去掉回收站的关系**：回收站按 `lubancat1n_webapp_remove_recent_trash` 去掉以后，“删除后可以撤销”做不了，这一轮不提；这一轮要在它之后做。

待确认：第 2、4、5 条是我建议的。本人只要了“新建文件”的话，做第 1 条加第 3 条里新建那部分就够。

## Detailed design

### Tech stack

| 层面 | 选型 | 版本 | 用途 | 理由 |
|---|---|---|---|---|
| 后端 | Go 标准库（已有） | 1.27 | 新建文件、保存文本 | 沿用。写文件、改名都是标准库 `os` 包里现成的 |
| 接口 | 现有的 JSON 接口（已有） | — | 新增两个：新建文件、保存文本 | 和其余接口一致，前端不用多学一套 |
| 前端编辑器 | 浏览器自带的多行文本框 `<textarea>`（已有组件里用） | 浏览器自带 | 编辑文本 | 备选 CodeMirror：有语法高亮和行号，但多一个依赖、要多打包几百 KB；这里只求能改能存 |
| 测试 | Go 测试、Vitest、Playwright（已有） | — | — | 沿用 |

### Architecture

```mermaid
flowchart LR
    U([使用者]) -->|"添加 → 新建文件"| FV["FilesView"]
    FV -->|"POST /api/fs/create"| API["api"]
    API -->|"建空文件"| FSX["fsx"]
    U -->|"预览 → 编辑"| PH["PreviewHost<br/>文本框"]
    PH -->|"PUT /api/text：内容 + 编辑时的时间"| API
    API -->|"写临时文件、改名替换；时间对不上就拒绝"| FSX
    FSX -.-> Disk[(硬盘上的文件)]
```

保存文本，含“别处改过”的分支：

```mermaid
sequenceDiagram
    participant U as 使用者
    participant P as PreviewHost
    participant A as api
    participant F as fsx
    U->>P: 点“编辑”，改内容，点“保存”
    P->>A: PUT /api/text（内容，编辑时看到的修改时间）
    A->>F: SaveText
    F->>F: 读文件现在的修改时间，和带过来的比
    alt 对不上：别处改过
        F-->>A: 冲突
        A-->>P: 409
        P-->>U: 提示：重新加载 / 仍然保存
    else 对得上
        F->>F: 写同目录的临时文件
        F->>F: 改名替换原文件
        F-->>A: 新的条目（新的修改时间）
        A-->>P: 200
        P-->>U: 提示已保存，回到预览
    end
```

写临时文件那一步出错：把临时文件删掉，返回错误，原文件没被碰过。

### Directory structure

```
webapp/
  internal/fsx/edit.go              新增：CreateFile、SaveText
  internal/fsx/edit_test.go         新增：对应测试
  internal/api/fs.go                改：POST /api/fs/create
  internal/api/transfer.go          改：PUT /api/text
  internal/api/api_test.go          改：两个接口的用例
  frontend/src/api/fs.ts            改：fsCreate、fsSaveText
  frontend/src/components/PreviewHost.vue   改：文本编辑
  frontend/src/views/FilesView.vue  改：新建文件、复制文件名和路径、删除后的撤销
  frontend/src/components/DialogHost.vue    改：重命名时只选中原名
  e2e/files.spec.ts                 端到端用例
```

### Modules and data

| 模块 | 职责 | 对外接口 | 依赖谁 |
|---|---|---|---|
| fsx | 在共享目录里新建空文件；安全地替换一个文本文件的内容 | `CreateFile(dir, name)`、`SaveText(path, text, expectMtime)` | `os`、路径检查（已有） |
| api | 两个新接口：校验请求体大小，把错误码翻译成状态码 | `POST /api/fs/create`、`PUT /api/text` | fsx |
| PreviewHost | 文本编辑框；保存、取消、有没保存的修改时先确认；冲突时给两个选择 | 组件 | api |

接口：

| 方法与路径 | 入参 | 出参 | 说明 |
|---|---|---|---|
| `POST /api/fs/create` | `{path, name}` | 条目 | 新建空文件。`name` 不能带路径分隔符；已经存在回 `409` |
| `PUT /api/text` | `{path, text, mtime?}` | 条目 | 保存文本。请求体最多 1MB，`text` 最多 256KB（超了回 `413`）；文件不是文本（开头有空白字节）回 `415`；`mtime` 给了且和文件现在的时间不一致回 `409` |

关键约定：

- 临时文件叫 `.名字.edit-<随机串>.part`，和上传用的临时文件一样以点开头、以 `.part` 结尾，界面上看不到，打包时也不会被带走。
- `mtime` 用接口返回条目时的同一种写法（RFC3339）。它是“编辑时看到的版本”的标识：文件每被保存一次就变一次。
- 和上传一样，在 NTFS 硬盘上改不了文件的权限和时间，这两步被文件系统拒绝时不算错。

## Acceptance checks

| ID | 检查 | 期望结果 |
|---|---|---|
| F1 | “添加 → 新建文件”，输入 `笔记.txt` | 列表里出现它，大小是 0；直接进入编辑 |
| F2 | 在编辑框里写两行字，保存，关掉预览再打开 | 内容是刚写的两行；板上 `cat` 出来一样；修改时间是保存的时间 |
| F3（预期 FAIL） | 再新建一个同名的 `笔记.txt` | 提示“已经存在”，输入框变成 `笔记 (1).txt`；原来那个文件的内容还在 |
| F4 | 编辑了但没保存，点“取消” | 弹确认“放弃修改？”；选放弃，文件内容没变 |
| F5 | 编辑期间用接口改了同一个文件，然后点保存 | 提示“文件在别处被改过了”；选“重新加载”看到的是接口写入的内容；选“仍然保存”则以文本框里的为准 |
| F6 | 单项菜单里点“复制文件名”“复制路径” | 剪贴板里是文件名、`/` 开头的完整路径 |
| F8 | 重命名 `照片.jpg` | 输入框里只选中了“照片”，`.jpg` 没被选中 |
| F9（预期 FAIL） | 越界和越权：`PUT /api/text` 的 `path` 是 `../x`、是文件夹、是图片、内容超过 256KB；`POST /api/fs/create` 的 `name` 带 `/` | 依次是 `400`、`400`、`415`、`413`、`400`；硬盘上没有多出任何文件 |
| T1 | `cd webapp && go vet ./... && go test ./...` | 通过（含新建文件、保存文本、冲突、临时文件清理的用例） |
| T2 | `cd webapp/frontend && npm run test && npm run typecheck` | 通过 |
| T3 | 端到端测试在本机跑两遍：`cd webapp/e2e && npm test`、`E2E_NO_PASSWORD=1 npm test` | 设了密码的全部通过；不设密码的除了只有设了密码才有意义的用例（跳过）以外全部通过 |
| T4 | `cd webapp/e2e && E2E_BASE_URL=https://192.168.31.98 E2E_PASSWORD= npm test` | 同 T3 的不设密码那一种（在真实的 NTFS 硬盘上新建、保存都成功） |

## Steps

1. 后端：`CreateFile`、`SaveText` 和两个接口，带测试。F9、T1。
2. 前端：新建文件；文本编辑（保存、取消、未保存先确认、冲突时两个选择）。F1–F5。
3. 小操作：复制文件名和路径、重命名只选原名。F6、F8。
4. 构建，本机端到端两种方式（T2、T3），部署到板子，打到板子上的端到端（T4），本人在手机上试。
5. 更新 `webapp/README.md`（接口表、设计要点）和根目录 `README.md`；实现报告。

## Result
