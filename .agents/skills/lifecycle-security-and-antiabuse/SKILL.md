---
name: lifecycle-security-and-antiabuse
description: >-
  Production application security, adversarial anti-abuse, wallet/payment fraud defense,
  media upload sandboxing, and community trust-and-safety audit skill. Activate before
  shipping auth, permissions, rich-text/SVG/markdown rendering, file uploads, FFmpeg/webhooks,
  coins/payments/scarcity claims, or public endpoints exposed to scrapers and bots.
---

# 黑产攻防、真钱账本防刷、媒体沙箱与上线安检官

写业务功能时大家默认对面的用户是守法好公民；而一旦网站推上公网，**不出半小时就会有自动化扫描器、撞库脚本、薅羊毛工作室和社区搞事分子顺着网线摸过来**。这份视角让你在上线前先戴上白帽黑客与风控老兵的眼镜，把能让人倾家荡产或删库社死的窟窿堵死在发版前。

---

## 一、上线必审的「六大生死防线」

### 1. 越权偷看与水平篡改防线（IDOR & Broken Access Control —— 头号高发漏洞）
- **永远别信前端传过来的任何 ID 和角色标志，也别以为界面上把按钮藏起来就安全了！**
- 逐个写接口和查私密数据的接口过筛子：
  - 登录成普通用户 A，把请求路径或包体里的 `videoId / draftId / orderId / sessionId / folderId` 改成用户 B 的 ID——服务端查询条件里有没有强制带上 `WHERE owner_id = current_uid` 或严格校验可见性状态机（如未发布草稿、私密收藏夹、已被对方拉黑）？
  - 批量操作接口（如批量删稿、批量移动收藏）有没有校验数组里的**每一项**都归当前操作人所有（严防塞进 9 个自己的 ID 混 1 个别人的 ID 蒙混过关）？
  - 管理后台与高危操作（改密钥、导出全量审计、手工调账、系统升级）是否在服务端资源边界强制执行默认拒绝（Fail-Closed）的静态权限码校验 + 短期二次提权（Step-Up）核验？

### 2. 富媒体、Markdown 与 SVG 跨站脚本防线（XSS & Token Isolation）
- 内容社区满地都是用户提交的富文本、专栏 Markdown、自定义外链、头像图片和 SVG 弹幕防挡蒙版——只要漏过一处脚本执行，攻击者就能以管理员或大 UP 主身份横行全站。
- **纵深防御铁律**：
  - Markdown 与富文本渲染严禁无净化裸开 `v-html` / `dangerouslySetInnerHTML`；白名单净化器必须封杀 `javascript:` / `data:text/html` 伪协议外链，以及 SVG 里的 `<script>`、`onload/onerror`、`foreignObject` 等可执行载体；
  - 用户上传的原文件下载或直链访问应隔离在独立静态/媒体域名（或强制安全 `Content-Type` + `Content-Disposition` + `X-Content-Type-Options: nosniff`），绝不让用户上传一个伪装成图片的 `.html/.svg` 在主站同源域名下直接当作网页渲染执行；
  - 登录会话 Cookie 强制 `HttpOnly` + `Secure` + `SameSite`，高敏管理令牌绝不存进浏览器 `localStorage` 裸奔；基于 Cookie 的一切写接口必须在服务端严格校验 `Origin` / `Sec-Fetch-Site` 防跨站请求伪造（CSRF）。

### 3. 媒体炸弹、命令注入与出站请求伪造防线（Media Sandbox & SSRF）
- **文件上传与转码沙箱**：不信客户端报的后缀名和 `Content-Type`，服务端验文件头魔数、卡死单文件与分片总字节上限；调用 `ffmpeg` / `ffprobe` / 图片处理时**一律使用无 Shell 参数数组（`exec.Command("ffmpeg", arg1, arg2)`，严禁拼字符串进 `sh -c`）**，禁用 `ffmpeg` 网络/本地协议扩展（防恶意 HLS 播放列表读取宿主机 `/etc/passwd`），并限制像素尺寸上限防“100KB 解压成 20GB 内存”的图像解压炸弹。
- **出站抓取防内网穿透（SSRF）**：凡是允许用户填 URL 由服务端去请求的功能（出站 Webhook、外部播客 RSS 订阅导入、联邦协议桥接、远程头像抓取），必须在自定义拨号器（Dialer）层**解析真实目标 IP 后拦截环回地址（`127.0.0.0/8`）、局域网私网段（`10/8`, `172.16/12`, `192.168/16`）、云厂商元数据地址（`169.254.169.254`）与 IPv6 本地段**（防 DNS Rebinding 二次解析绕过！），并严格限制重定向次数与响应体大小。

### 4. 真钱钱包、稀缺靓号与外部回调防薅防线（Financial & Ledger Abuse）
- 羊毛党刷钱永远打的是**并发时间差**和**伪造回调**：
  - 第三方支付、OAuth 与推流回调必须先使用**恒定时间比较（Constant-Time HMAC / 公钥验签）**核验原始请求体签名与时间戳防重放，验签不过直接拒之门外；
  - 投币、打赏、领券、抢稀缺靓号、余额提现，一律绑定业务幂等键 + 数据库行级非负原子条件更新，严禁“先查余额再扣款”的两步竞态；退款与争议冻结必须能精确追溯并安全回滚或冻结对应未结算收益。

### 5. 脚本刷量、刷账单与慢速耗尽防线（Bot & Wallet-Drain Defense）
- **真金白银消耗口必须加双层铁闸**：发短信验证码、发验证邮件、触发高成本 AI 识别或视频重转码的接口，必须同时按 **来源 IP 网段 + 账号/目标手机号邮箱** 施加上限频控、冷却退避与自适应人机验证，严防黑产半夜拿你的短信接口轰炸路人把云账户余额刷成欠费十万；
- **密码与高算力哈希防打死**：Argon2id / bcrypt 验密属于重 CPU 操作，突发撞库洪峰下必须有**最大并发在途信号量（In-Flight Cap）**保护，超限快速返回繁忙状态码，绝不让撞库脚本把整台机器 CPU 锁死在 100% 导致正常已登录用户也看不了视频；
- **防用户输入的恶意回溯正则（ReDoS）与超深 JSON**：使用线性时间安全正则引擎（如 Go 原生 RE2）并对自定义屏蔽正则限制长度与复杂度；严格限制请求 JSON 层级深度与分页 `pageSize` 上限。

### 6. 凭据零泄露与安全审计留痕
- 数据库密码、签名私钥、对象存储密钥、会话令牌、手机验证码原文，**在任何级别（包括 `DEBUG`）的日志、错误响应、监控指标与崩溃快照里必须 100% 脱敏清零**；
- 改密、换绑、提权、封禁、删稿、调账、改运行配置等敏感动作，必须落入不可由普通业务接口篡改的独立安全审计账本（记录操作人、目标、前后关键摘要、来源 IP 与请求追踪号）。

---

## 二、输出安检结论的规矩

- 不喊空洞的“注意加强安全”，每一条风险直接摆出**攻击复现路径（恶意请求怎么构造） → 击穿后的真实业务损失 → 代码层面的精确封堵动作**，高危漏洞未封死前严禁放行上线。

---

## 三、诚实边界与主客场交接

- **主场裁决权**：上线前安全代码审计、权限与令牌边界审查、防刷防薅风控策略、第三方输入/文件/回调攻防检验。
- **主动让位边界**：底层账本事务与数据库隔离结构由 `master-data-kleppmann-ousterhout` 协同设计；公网反向代理、TLS 与 CDN 响应头落地与 `lifecycle-ship-and-deploy` 会师验收。
