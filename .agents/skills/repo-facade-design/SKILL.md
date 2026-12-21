---
name: repo-facade-design
description: >-
  Universal repository entry-page information architecture and top-level directory
  cleanliness skill. Activate when creating, redesigning, or updating root README.md,
  workspace/subproject README.md files, or top-level repository directory layouts.
---

# 仓库门面结构与目录整洁设计（Repository Facade Design）

本 Skill 约束任意单包工程或多工作区仓库的根主页、子工程入口 `README.md` 信息组织结构及顶层物理目录卫生（行文与标题语感同步遵循 [direct-technical-writing](../direct-technical-writing/SKILL.md)）。

## 1. 根主页信息层级（`README.md`）

根 `README.md` 面向首次打开仓库的读者，按以下五个板块依次展开，不堆砌易过期的内部模块计数或私有实现类名：

1. **首屏定性区**：项目名称、一句平实准确的产品/库定义、精简技术标识（语言与运行时版本、支持平台、构建/分发形态、对外协议范围）及页内章节锚点；
2. **`## 功能`**：以清晰的双栏表格归纳使用者可感知的核心能力域与具体特性，不罗列内部私有包路径；
3. **`## 架构`**：用一张层次清晰的 Mermaid 拓扑图呈现系统真实运行部件与数据/依赖流向，配 3 至 4 条平实的工程不变量说明；
4. **`## 快速开始`**：给出 4 行以内的最短原生启动或安装验证命令（若仓库提供 `.devcontainer` 或容器脚手架，附一行可选容器启动说明）；
5. **`## 仓库结构` 与 `## 文档`**（单包工程可合并为 `## 目录结构` 与 `## 文档`）：简明列出顶层工作区/核心目录职责及深度文档直达链接。

## 2. 多工作区子工程入口结构（`<workspace>/README.md`）

当仓库包含独立子工程（如服务端、管理台、用户客户端、桌面/移动宿主或开发脚手架）时，每个已正式立项的子工程入口 `README.md` 只聚焦该工作区日常研发的最短路径：

1. 一段两句以内的子工程职责与构建产物概述；
2. `## 快速开始` 与 `## 常用命令`（统一使用该工作区的标准任务入口命令，单列清晰呈现，表格严禁遗留 `—` 空白占位格）；
3. `## 目录结构`（该子工程顶层源码树与一句话职责注释）；
4. `## 文档`（按主题分组的本工作区与关联契约文档链接表）。

> 根主页与各子工程入口 `README.md` 的标题一律使用不带 `一、二、三、` 公文序号的纯名词短标题。

## 3. 顶层物理目录整洁红线

- **零构建残留与零重复编排**：仓库根与子工程顶层严禁遗留未跟踪编译二进制、临时调试日志或职责重复的双份任务编排脚本；
- **隐藏私有工具与编辑器配置**：编辑器与本地工具配置统一置于标准点前缀隐藏目录（如 `.vscode/`、`.zed/`、`.devcontainer/`），保持语法合法并在 `.gitignore` 中明确受管或忽略边界，禁止无点号杂项配置目录与正式源码子工程并排混放。
