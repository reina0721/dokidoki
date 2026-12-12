# 前端文档

[← 返回前端首页](../README.md) · [仓库首页](../../README.md)

## 架构（`architecture/`）

| 文档 | 内容 |
|---|---|
| [架构总览](architecture/overview.md) | 微内核与扩展生态拓扑、与 Go 后端契约对齐校准以及关键技术取舍摘要。 |
| [技术选型校验与业界标杆](architecture/stack-and-benchmarks.md) | Nuxt 4、Vite 8 + Rolldown、Nitro、Node 22 LTS / pnpm、`@material/web@2.5.0+` 接入策略与七大开源标杆架构取舍。 |
| [工作区结构、微内核与扩展协议](architecture/workspace-and-extensions.md) | Monorepo 依赖边界、Nuxt 4 自动导入隔离、单域分形结构、`@dokidoki/kernel` 微内核与跨域版本化槽位协议。 |
| [大体量承载与平台工程底座](architecture/scale-and-platform.md) | 十万级游标/有界分页、URL 同步、虚拟滚动、批量异步任务、零 XSS 高敏提权、动态 RBAC、五语种 i18n 与未来 C 端缓存/媒体实时契约。 |
| [设计系统、空间布局与涟漪交互](architecture/design-system-and-motion.md) | `@dokidoki/ui` 封装边界、无边框 MD3 表面阶梯与凸浮卡片骨架、KIRAKIRA 同源 `vue-directive-ripple` 单轨水波纹动效与键盘无障碍基线。 |
| [架构守卫与分阶段实施路线](architecture/guards-and-roadmap.md) | 11 类红灯负向对照架构守卫（含物理删域冷验收与偏好主权）与全工程交付路线。 |
| [管理工作台与巡检范围](architecture/console-workflows.md) | 页面职责、复合权限范围和明暗分屏验收样本。 |
