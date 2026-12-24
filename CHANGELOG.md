# Changelog

## [0.4.3] - 2026-12-24

### 新增

- macOS 支持通过 `networksetup` 启用和恢复系统代理；Linux 在具备相关 `gsettings` schema 的 GNOME 兼容桌面支持这两项操作。

### 修复

- 修复 Hysteria2 订阅导入和双栈节点探测，保留内核握手错误以便排查。
- 回归测试按实际行验证可换行工具栏，覆盖宽窄视口，不修改产品布局。

### 注意

- Linux 的 `<local>` 绕过取决于客户端；macOS/Linux 系统代理尚未做真机验证。

## [0.4.2] - 2026-12-24

### 修复

- 修正策略成员工具栏回归测试对可换行布局的错误假设，确保 Linux CI 在不同字体度量下稳定通过。

## [0.4.1] - 2026-12-24

### 修复

- 稳定 Linux 下系统代理相关的半关闭计数与 UI 交互回归测试，避免发布 CI 受平台计数时机和滚动布局影响。

## [0.4.0] - 2026-12-23

### 新增

- macOS 支持通过 `networksetup` 管理系统代理，Linux 在 GNOME 兼容桌面通过 `gsettings` 管理系统代理。

### 注意

- Linux 的 `<local>` 绕过标记由客户端解释，GLib `GSimpleProxyResolver` 不保证支持；macOS/Linux 系统代理尚未真机验证。

## [0.3.0] - 2026-12-22

### 新增

- 对齐 Xray 26.x 配置能力：新增 MASQUE、WireGuard、SOCKS、HTTP 出站与 HTTPUpgrade、ECH、ML-DSA-65、Mux/XUDP、来源地址路由、QUIC 阻断与嗅探排除，并支持 TCP Fragment、UDP Noise、UDP Hop、Salamander、Sudoku 等抗审查选项。
- 设置页新增抗审查与 DNS 内核调优分栏，支持浏览器 UA 预设、uTLS 指纹、全局 ECH、Hosts、DNS 并发查询与过期缓存、TUN WFP 防泄漏及局域网共享认证。
- 新增默认脱敏的 Xray `config.json` 分段预览与不含明文凭据的配置备份和恢复。
- 节点页新增协议与出口国家筛选、重复节点清理、分享链接与矢量二维码；订阅支持拉取策略、包含/排除正则过滤及刷新后自动测速和查出口；策略组新增最稳负载调度；规则支持来源 IP/CIDR/geoip 匹配；日志支持单行复制。
- 节点延迟探测支持 Hysteria2 代理，并展示脱敏后的出口查询与下载测速失败原因。

### 优化

- 对齐 Xray 官方配置指南完善浏览器请求头、指纹伪装、Geo 请求头与单节点抗审查拨号，设置页同步完整 uTLS 指纹选项。
- 同步简体中文、繁体中文与英文界面文案。

### 修复

- 修复开发者网络分流 DNS（EasyTier、Tailscale 等组网 DNS 与本地域名）在解析公网域名时被当作兜底上游的问题：分流条目启用 `skipFallback`，未命中时不再等待组网 DNS；缺少通用上游时会在配置校验阶段明确报错。
- 修复无认证 SOCKS / HTTP 代理节点在连接与单节点拨号时误报缺少凭据的问题。

## [0.2.5] - 2026-12-20

### 新增

- 新增应用内材质通透度调节、最近 10 次节点延迟历史与定时自动测速。
- 新增 AI、流媒体、开发服务、通讯社交等场景出口分流，可绑定策略组或固定节点。

### 优化

- 重新设计语言、外观、节点、策略、规则与开发者网络界面，补齐国旗、Lucide 图标和节点详情抽屉。
- 升级 MyGo、Xray-core、图标、国旗与网络依赖，适配新版 Xray 扁平化配置。

### 修复

- 节点探测、出口 IP 查询、下载测速和订阅抓取统一发送浏览器风格 User-Agent，避免被网关误判为 Go HTTP 客户端。

## [0.2.4] - 2026-11-02

### 修复

- 规则的保存、删除、移动与启停改为在同一把锁内完成读-改-写，快速连点不再丢失操作，也不会把已删除的规则写回。
- 重复点击连接或断开会被忽略，不再把正常运行中的隧道报告为“内核启动失败”。
- 加密密钥的生成移入互斥锁并缓存，并发写入多个较大凭据时不再导致先写入的值永久无法解密；系统凭据库不可用时回退加密会在日志中明确提示。
- 只配置进程名的路由规则不再被静默丢弃，此前这类规则永远不会生效。
- 日志文件轮转失败时不再每行重试、也不再向已关闭的文件句柄写入，文件日志不会静默中断。
- 策略组节点取证失败时不再静默把节点剔出组外：部分失败记录警告日志，全部失败时连接会报错并说明原因。
- 流量采样不再持有采样器锁调用界面回调，消除潜在死锁。

### 优化

- 日志页按缓冲区变更签名缓存显示内容，空闲帧不再复制整个缓冲区并逐行做描述匹配。
- 标题栏、主题配色、强调色文字对比与策略组索引按帧缓存，重绘时不再重复做深拷贝与颜色计算，界面在悬停动画下更省 CPU。
- 翻译结果按语言与原文记忆化，未收录的字符串不再每帧重复正则匹配。
- 策略组流量计数改用单次批量查询，节点较多时每秒的 API 往返次数从数十次降到个位数。
- 导入订阅时凭据写入移出操作锁，节点一次批量入库；数百节点的订阅导入不再长时间阻塞连接与断开。
- 数据存储按修改时间校验缓存已读取的文件内容，减少重复读盘。
- 订阅抓取复用 HTTP 连接池，减少重复的 TLS 握手。
- 加载日志缓冲、脱敏地址匹配等小热点不再重复分配。

### 其他

- 提交了此前未入库的 `tools/` 与 `cmd/` 工具，`gbkgen` 补充 Windows 构建约束，CI 增加 mygo 版本门禁。
- 移除代码注释中对设计文档路径的引用。

## [0.2.3] - 2026-10-31

### 新增

-  新增并行延迟测试功能及设置

## [0.2.2] - 2026-10-31

### 新增

- 添加readme
- 修复actions流程

## [0.2.1] - 2026-10-30

### Added

- Custom policy groups with editable names, four policy types, ordered members, nested references and validation for cycles and invalid members.
- Exit-IP and region filtering with bulk selection for building groups from nodes that share a persisted exit.
- A title-bar update action that downloads and stages an available signed release, then becomes a restart action.
- Platform-standard per-user data storage with automatic legacy migration, `VRAY_DATA` overrides and portable mode.
- A data-directory setting with conflict checks, restart-based migration, preservation of the old directory, backup of stale default-directory data and one-click restore to the platform default.
- Redesigned application and tray icons, with state-aware artwork for idle, connecting, connected and failed states.

### Changed

- The settings page now keeps its title and Save/Cancel actions fixed while only the settings body scrolls.
- Custom groups use their own stable namespace, so subscription refreshes do not replace or delete them.
- Process logging now uses `log/slog` with a Chinese console formatter.
- Source comments and runtime diagnostics are written in Chinese; duplicated helpers and dead code have been removed.

## [0.2.0] - 2026-10-30

### Added

- Signed application updates with a daily 04:00 check, manual checks, install progress and restart.
- Software update, About and Disclaimer & Terms of Use entries in Settings.
- A versioned first-run agreement that blocks all network activity until accepted.
- GitHub Actions quality checks and tag-triggered Windows, macOS and Linux release builds.

### Changed

- Updates use MyGO's Ed25519-verified update manifests and publish through a draft GitHub Release.
- Legal acceptance, automatic-update preference and update state are integrated with the local settings store.

## [0.1.1] - 2026-10-30

### Changed

- Refined the home dashboard, policy groups, subscriptions, node details and window materials.
- Added persistent exit-IP enrichment and download speed tests.
