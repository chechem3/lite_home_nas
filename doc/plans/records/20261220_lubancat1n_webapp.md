---
title: 鲁班猫家庭网盘 Web 应用：对标主流网盘、可添加到手机主屏幕
summary: 为家庭局域网网盘自己设计并实现一个 Web 应用：功能对标主流网盘，能作为独立应用放到手机主屏幕；账号与安全从简
status: Idea           # Idea / Draft / Locked / Done
class:                 # S / M / L（成稿时填）
type:                  # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: []
requirements: []
tracker: pending
mr:                   # gsw-ship 开完 MR/PR 后填链接
---

## Why

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接；第一段句尾有语音输入产生的杂字，引用时省略）：

> 然后这个家庭云服务器安装好程序之后，还需要设计一个网页，能够从网页上去查看文件等内容

> 这个 Web 应用其实要好好设计一下，因为要对标已有的主流功能，而且它能够打包成独立浏览器应用。在家里局域网的情况下，通过浏览器网页打开后，利用浏览器创建独立应用的功能，就能把它放在手机主屏上。
> 账号功能先不用做很完善，因为都在家里用
> 也不用考虑太多安全问题

- 目标：给家里的网盘做一个自己设计的网页应用，功能向主流网盘看齐，能当独立应用放在手机主屏幕上用。
- 已定：只在家庭局域网内用；要轻量；账号功能先不做完善；不用太多考虑安全问题。
- 前置：文件共享由计划 `lubancat1n_lan_fileshare` 先做（Samba，共享目录 `/srv/nas/share`）；本应用和它读写同一个目录。
- 为什么自己设计：现成的网页文件管理器里，原版 Filebrowser 已于 2026-09-01 归档、不再修复（见 `doc/research/202612201356_鲁班猫1N家庭网盘方案调研.md`），本人也明确要求对标主流网盘、好好设计。

## Ideas and options

本人点名的：

- 功能对标已有的主流网盘。
- 能利用浏览器“创建独立应用 / 添加到主屏幕”的功能放到手机主屏幕。
- 账号功能先不做完善。
- 不用太多考虑安全问题。

成稿前已核实的事实（供设计用，带来源；2026-12-20 15:10 核实）：

- **可安装的 Web 应用离不开 HTTPS。** 微软 Edge 官方文档《Publish a Progressive Web App》：<https://learn.microsoft.com/en-us/microsoft-edge/progressive-web-apps/how-to/> 写道：“To make a Progressive Web App (PWA) available to users, you deploy the Progressive Web App (PWA) on a web server that's accessible via HTTPS (unlike a local development environment).” 同页：“Some parts of the Progressive Web Apps (PWAs) platform, such as service workers, require using HTTPS.” 以及 “When your Progressive Web App (PWA) goes live, you must publish it to an HTTPS URL. … Let's Encrypt offers a free alternative for creating the necessary certificates.” 浏览器只对 `localhost` 地址例外。
- **iOS 上“添加到主屏幕”的网页应用可以像原生应用一样显示。** 苹果官方文档《Configuring Web Applications》：<https://developer.apple.com/library/archive/documentation/AppleApplications/Reference/SafariWebContent/ConfiguringWebApplications/ConfiguringWebApplications.html> 写道：“You can tailor your web application for Safari on iOS even further, by making it appear like a native application when the user adds it to the Home screen.”
- **未核实：** 苹果这份文档没有说 HTTP（非 HTTPS）站点能否添加到主屏幕并全屏运行；Chrome 的安装条件页（web.dev、MDN）在当前网络下打不开。这两条成稿前要补查或拿真机验证。
- **开发环境（实测 2026-12-20）：** 板子 Ubuntu 20.04，4 核、2GB 内存、根分区可用约 4.8G；板上有 Python 3.8.10，没有 Node、Go、ffmpeg（板子软件源里的版本太旧：Node 10.19、Go 1.13）。开发电脑有 Node 22.22.3、npm 10.9.8、Python 3.11、git，没有 Go。

成稿时要定的方向（都还没有定）：

- HTTPS 怎么做：自签证书装到手机上 / 用真实域名申请免费证书 / 只用 HTTP 接受功能缩水。取决于本人用的是什么手机、有没有域名。
- 对标哪些主流网盘、先做哪些功能。
- 后端用什么写（在电脑上交叉编译成单个可执行文件，还是直接用板上的 Python）。
