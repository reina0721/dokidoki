# 控制台文档

[← 返回控制台首页](../README.md) · [仓库首页](../../README.md)

## 架构（`architecture/`）

| 文档 | 内容 |
|---|---|
| [架构总览](architecture/overview.md) | 单包分层拓扑、静态业务域注册表、与 Go 后端契约对齐校准及关键技术取舍摘要。 |
| [技术选型校验与业界标杆](architecture/stack-and-benchmarks.md) | Nuxt 4、Vite 8 + Rolldown、Nitro、Node 22 LTS / pnpm、单核 Vue + Reka UI 设计系统底座与开源标杆架构取舍。 |
| [工作区结构与扩展协议](architecture/workspace-and-extensions.md) | 单包目录分层、单向依赖边界、Nuxt 4 自动导入隔离、静态业务域注册表与跨域版本化槽位协议。 |
| [大体量承载与平台工程底座](architecture/scale-and-platform.md) | 十万级游标/有界分页、URL 同步、虚拟滚动、零缓冲 SSE/下载流式代理、零 XSS 高敏提权（含 Passkey）、动态 RBAC 与五语种 i18n。 |
| [设计系统、空间布局与涟漪交互](architecture/design-system-and-motion.md) | `ui/` 封装边界、无边框 MD3 表面阶梯与凸浮卡片骨架、KIRAKIRA 同源 `vue-directive-ripple` 水波纹动效与键盘无障碍基线。 |
| [架构守卫与实施路线](architecture/guards-and-roadmap.md) | 11 类红灯负向对照架构守卫（含 OpenAPI 编译期派生契约守卫、设计系统层导出与偏好主权）与能力演进闭环。 |
| [管理工作台与巡检范围](architecture/console-workflows.md) | 页面职责、复合权限范围和明暗分屏验收样本。 |
