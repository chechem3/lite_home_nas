---
title: 野火鲁班猫 1N（RK3566）：刷写工具、刷写方式与官方 SDK/镜像调研
summary: 为把鲁班猫 1N 裸板做成家庭 NAS，先梳理需要哪些刷写工具、怎么刷写，以及官方 SDK 和已有官方镜像的刷写方式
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

本人原话（触发来源：2026-12-20 会话里的直接请求，未附链接；原话中的"原神"已由本人当场更正为"N1"）：

> 我有一个银河鲁班猫的 N1 RK3566 板子，现在想把它在家里做个家庭 NAS。看看这个事情怎么做。我现在有块裸板，我会看一下需要什么刷写工具、怎么刷写，以及官方的 SDK 和已有的官方镜像怎么去刷写

- 现状：手上只有一块裸板。
- 目标：在家里做一台家庭 NAS。
- 眼前要弄清的：需要什么刷写工具、怎么刷写、官方 SDK 和已有的官方镜像怎么刷写。
- 板型对应（按项目目录名"野火鲁班猫1N"推断，待本人确认）：野火（WildFire）鲁班猫 1N，主控 RK3566。

## Ideas and options

本人点名的调研方向（尚未选定任何方案）：

- 刷写工具：需要准备哪些刷写工具。
- 刷写方式：裸板怎么刷写。
- 官方 SDK：官方 SDK 怎么拿去刷写。
- 已有官方镜像：已有的官方镜像怎么刷写。

## Decision

## Detailed design

## Acceptance checks

## Steps

## Result

2026-12-20 调研完成，产出：`doc/research/202612201102_鲁班猫1N刷写调研.md`（附件在同名目录）。
结论：裸板刷系统不需要 SDK，用官方通用镜像 `lubancat-rk3566-*_update.img`，经 Type-C OTG 线 + RKDevTool（MASKROM）刷进 eMMC，或用 SDDiskTool 做 TF 启动卡；刷写工具与一个校验通过的官方镜像本机已有。