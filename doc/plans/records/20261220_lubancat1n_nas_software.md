---
title: 野火鲁班猫 1N 家庭网盘（局域网 NAS）软件选型调研
summary: 梳理有哪些家庭网盘方案能在鲁班猫 1N（RK3566、2GB 内存、Ubuntu 20.04 arm64、USB 外接硬盘）上跑起来，作为后续实现计划的依据
status: Done          # Idea / Draft / Locked / Done
class:                # S / M / L（成稿时填）
type: research        # research（研究类，走 gsw-research）或留空（实现类）
language: zh
packages: []
requirements: []
tracker: pending
mr:                   # gsw-ship 开完 MR/PR 后填链接
---

## Why

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接）：

> 现在不看这个串口问题了。我现在已经把 USB 硬盘插在鲁班猫上了,先看一下你能不能看到这个USB的硬盘
> 如果有的话，就直接看现在怎么做一个家庭局域网。主要是做个家庭网盘，先调研一下有什么比较好的家庭网盘能在上面跑

- 前置事实（同一会话内经 SSH 实测）：板子为 LubanCat-1N，2GB 内存、8GB eMMC，系统为 Ubuntu 20.04.6（内核 4.19.232），对应官方镜像 `lubancat-rk3566-ubuntu20.04-lite-20260110`；串口只能收不能发，问题在转接板 TXD 到板子 RXD 的连线，暂不处理。
- 第一步：确认板子能否识别已插入的 USB 硬盘。
- 第二步：调研有哪些“比较好的家庭网盘”能在它上面跑。

## Ideas and options

本人没有点名具体软件，只给了方向：“比较好的家庭网盘”，能在鲁班猫 1N 上跑，面向家庭局域网。

## Decision

## Detailed design

## Acceptance checks

## Steps

## Result

2026-12-20 调研完成，产出：`doc/research/202612201356_鲁班猫1N家庭网盘方案调研.md`（附件在同名目录）。
结论：有证据能跑的方案分三类——现有 Ubuntu 20.04 直接装 Samba、现有 Ubuntu 装 CasaOS（野火官方教程路径）、换刷 Debian lite 镜像后装 OpenMediaVault；TrueNAS SCALE 与 Immich 不满足硬件要求。
前置问题：USB 硬盘在板子上留不住（两次开机分别掉线、无法枚举，报错都在 USB 3.0 链路上），原因未定位，需先解决。