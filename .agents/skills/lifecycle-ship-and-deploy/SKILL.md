---
name: lifecycle-ship-and-deploy
description: >-
  Production deployment, TLS/reverse-proxy setup, CDN cache-poisoning & session-bleed
  prevention, zero-downtime rolling upgrades, secret injection, and pre-flight release
  gate skill inspired by gstack (/ship) and cloud-native release engineering. Activate
  when preparing production configs, Nginx/Caddy/Cloudflare rules, Docker/systemd units, or final release checklists.
---

# 公网部署、TLS/长连接反代、CDN 防串号与发布总指挥（`gstack /ship` × 云原生交付老兵）

本地 `127.0.0.1` 跑得再欢，一上公网套上域名、HTTPS 反向代理和 CDN，**十个项目有八个会踩中“CDN 把管理员页面缓存给路人看（重大隐私串号事故）”、“WebSocket 每隔 60 秒莫名断线”、“发版瞬间在途请求全报 502”这三大经典大坑**。这份视角就是把代码安全送上公网生产环境的最后一道总闸门。

---

## 一、推向公网前必核销的「五张铁闸清单」

### 1. CDN 与边缘缓存防串号红线（错一条就是一级隐私事故！）
- **带身份接口绝对禁缓存**：凡是读取 `Cookie` 或 `Authorization` 头、或路径属于 `/api/*`（公开明确声明可匿名缓存的只读榜单除外）、`/admin/*`、用户个人设置与草稿的响应，必须强制携带 `Cache-Control: no-store`（或 `private, no-cache`），并在 CDN 规则层显式配置**绕过缓存（Bypass Cache）**——严防 CDN 把第一个登录用户的 `/api/v1/me` 响应缓存下来分发给全网路人！
- **公开页面与多语言协商的 `Vary` 纪律**：启用了边缘缓存的公开 SSR 页面或公开字典接口，若输出随 `Accept-Language` 或编码变化，必须正确声明 `Vary` 头或按语言路径分流，严防日本用户刷出缓存的韩文页。
- **安全响应头一次配齐**：全站 HTTPS 强制开启 `Strict-Transport-Security (HSTS)`、`X-Content-Type-Options: nosniff`、防点击劫持 `frame-ancestors` / `X-Frame-Options`、`Referrer-Policy: strict-origin-when-cross-origin` 及收紧的 `Content-Security-Policy (CSP)`。

### 2. 反向代理（Nginx / Caddy / 云负载均衡）、同站域名与长连接对齐
- **同站（Same-Site）域名规划防 Safari Cookie 静默丢失**：主站前端与 API / 长连接网关优先规划在同一主域名下（同源 `/api/v1` 反代，或同一注册主域下的子域并严格对齐 Cookie `SameSite=Lax` + `Secure`），严防跨域第三方 Cookie 被苹果 Safari ITP 隐私策略直接静默拦截导致苹果手机用户死活登不上！
- **摘流时间窗对齐（防发版瞬间 `502`）**：实例收到停机信号翻转 `/readyz` 返回 `503` 后，负载均衡器探测摘流存在轮询间隔——进程的**停机排空总等待上限必须大于「负载均衡摘流探测周期 + 正常请求最大耗时」**，否则网关还没把它摘掉，进程先自杀拒连就会爆出一串 `502`。
- **真实客户端 IP 可信链条**：后端限流和审计依赖真实用户 IP——只有在请求来自显式配置的**可信反向代理网段（Trusted Proxy CIDRs）**时才采信 `X-Forwarded-For / X-Real-IP`，严禁无条件信任客户端自己伪造的 `X-Forwarded-For` 头绕过全站 IP 限流！
- **WebSocket / SSE 流式网关专项参数**：反代转发实时长连接路由时，必须显式透传 `Upgrade` / `Connection` 头、**关闭代理响应缓冲（如 `proxy_buffering off` 否则 SSE 事件攒满缓冲才吐出来）**，并将代理空闲读超时调至大于应用层心跳周期，杜绝每 60 秒准时集体断线。
- **上传体积对齐**：反代的请求体上限（如 `client_max_body_size`）必须与后端分片上传/头像接口的最大字节限制严格匹配，避免反代半路硬截断吐出非标准 HTML `413` 页面把前端解析搞崩。

### 3. 环境配置、密钥注入与生产启动防呆
- **生产零开发后门**：核验生产环境变量已彻底关闭不安全开发开关（如开发自签 TLS 跳过校验、默认演示弱口令提权密钥、调试监听端口外网暴露）；管理监控端口（`/metrics`、动态日志控制口）严格只绑定本机环回 `127.0.0.1` 或内网受控网段，绝不裸露公网。
- **密钥不进镜像、不进 Git**：签名私钥、数据库凭据、会话加密主密钥一律通过宿主机受限权限文件（`0600`）或密钥管理服务运行时注入，支持新旧双密钥平滑轮换过渡而无需全站踢人强制重登。

### 4. 数据库演进与滚动发版的「前后向双兼容（Expand → Contract）」
- 线上滚动更新或万一新版本跑了十分钟要紧急回退到上一版二进制时，**旧版进程与新版进程会同时读写同一个数据库**！
- **禁止一步破坏性改表**：
  - 加字段必须带安全默认值或可空，旧代码不认识多出来的列也能照常跑；
  - 删列或重命名列必须分两版走（第一版代码停止读写旧列但库里保留，确认稳定无需回滚后，下一版再清理旧列），确保任何时刻一键回切上一代二进制都不会读崩生产库。

### 5. 产物签名、供应链体检与发版后 3 分钟冒烟验活
- 构建发布包前跑完依赖哈希校验与已知高危漏洞调用图扫描（如 `govulncheck` / SBOM 审计），核对二进制 `SHA-256` 清单与发布签名；
- 新版本切流上线后立即执行**最小冒烟五步验活**：① `/healthz` 与 `/readyz` 返回 `200`；② 匿名打开公开首页与静态资源零 `404` / 零 CSP 报错；③ 登录态读取与退出正常；④ 实时长连接握手成功；⑤ 观察错误率与延迟监控曲线 5 分钟平稳无异常尖刺。

---

## 二、诚实边界与主客场交接

- **主场裁决权**：生产环境部署拓扑、反向代理与 TLS/CDN 规则、环境变量与密钥上线核查、零停机滚动升级与发版冒烟放行。
- **主动让位边界**：上线后运行期突发故障抢救与降级演练交接 `lifecycle-sre-and-antifragile`；社交分享预览与搜索引擎收录验收交接 `lifecycle-public-launch-readiness`。
