# vRay 产品规划（Product Plan）

> 项目代号：**vRay**
> 目标：用 **MyGO**（`github.com/egoist/mygo`，纯 Go 桌面应用框架，零 cgo）构建一个**跨平台 Xray 客户端**。
> 底层内核：**Xray-core**（`github.com/xtls/xray-core`，MPL-2.0）。
> 文档版本：v1.0 ｜ 日期：2026-10 ｜ 关联文档：[详细设计](./02-detailed-design.md)

---

## 1. 我们要做的产品

**一句话**：一个开箱即用、原生体验、单进程可分发、支持订阅与分流规则的 Xray 桌面客户端，覆盖 macOS / Windows / Linux。

**目标用户**

| 用户 | 痛点 | 我们提供的价值 |
|---|---|---|
| 个人自建 VLESS/REALITY 的用户 | 手写 `config.json` 容易错，改节点要手动改文件重启 | 导入分享链接即可用；节点列表 + 一键切换；订阅自动更新 |
| 中小团队 / 合租用户 | 订阅链接满天飞，多客户端体验割裂 | 多订阅分组、延迟/丢包质量分、快速故障切换 |
| 需要全局代理的开发者 | 系统代理只覆盖部分应用（Terminal、Docker、IDE 常漏） | TUN 全局模式 + 进程级分流规则 |
| 运营者（自有节点） | 需要看到真实流量与错误定位 | 实时速率、连接列表、路由命中日志、一键导出诊断包 |

**明确不做（v1 范围外）**
- 不做服务端/面板（不替代 Remnawave、3x-ui）；仅做客户端。
- 不做 Android / iOS（Xray TUN 需 VpnService/NetworkExtension，属独立产品线，见规划 §10）。
- 不做自研协议；协议能力完全由内置 Xray-core 决定。
- 不做内置 "机场推荐" 商业导流，不收集用户流量元数据。

---

## 2. 为什么要选这个技术组合（关键决策）

这是本规划最重要的部分，因为它直接决定产品形态。

### 2.1 Xray-core 给我们的

| 能力 | 说明 | 对产品的意义 |
|---|---|---|
| 完整的协议栈 | VLESS（含 **REALITY**、XTLS **Vision**、Post-Quantum VLESS Encryption）、VMess、Trojan、Shadowsocks / SS-2022、**Hysteria2**、**MASQUE**、WireGuard、SOCKS/HTTP | 一次接入，覆盖当前绝大多数商用/自建节点 |
| 现代传输层 | TCP、mKCP、WebSocket、gRPC、**XHTTP / SplitHTTP**、HTTPUpgrade、QUIC、FinalMask（salamander、sudoku、xdns、xicmp、realm 等掩码） | 抗封锁能力直接继承上游，无需自研 |
| 内置路由引擎 | `app/router`：按域名/IP/端口/进程名/入站标签/vless_route 分流，geoip/geosite 数据文件，`balancer` + `leastLoad`/`leastPing` 策略 | 分流规则与自动选优是内核级能力，客户端只需生成配置 |
| **内置 TUN 入站** | `proxy/tun`：Windows（Wintun）、macOS（utun）、Linux、FreeBSD；`autoSystemRoutingTable`、`autoOutboundsInterface`、`autoSystemDnsToGateway`、**Windows WFP 防泄漏** | 客户端不必自己写网络栈和路由管理，**这是选型里最省力的地方** |
| gRPC 管理 API | `HandlerService`（增删改查 in/outbound）、`StatsService`（流量、在线用户、系统状态）、`LoggerService`、`RoutingService`、`ObservatoryService`（健康探测） | 不重启进程即可切节点、可实时画图、可做单节点测速 |
| 官方 CLI 工具集 | `xray api stats/balancer/inbound…`、`xray tls ping`、`xray convert`、`xray uuid`、`xray wg` | 我们只需按固定参数调用，行为与官方一致 |

> 关键约束来自上游文档：TUN 是三层设备，**"全部走代理" 容易造成回环**，必须用 `autoOutboundsInterface` / 静态路由把内核自身流量排除；macOS 上 TUN **不会**改系统 DNS；Linux 的 `autoSystemDnsToGateway` 依赖 `systemd-resolved` 且检测不通过时会拒绝启动。这些直接写成我们客户端的**实现要求**（见详细设计 §6.4）。

### 2.2 MyGO 给我们的

| MyGO 特性 | 对本产品的价值 |
|---|---|
| **纯 Go、`CGO_ENABLED=0`**，任何机器可交叉编译所有平台 | 一台 CI 出全部产物；与 Xray-core（同样是纯 Go）可编进同一个二进制 |
| **原生 UI（`ui` 包）+ CrychicUI 组件库**（`github.com/ELY-Open-Source/CrychicUI`，1500 组件 / 38 包，MIT） | **不用 WebView**：单二进制、无 IPC、无前端工具链；按钮/表单/列表/表格/图表/弹窗/动效直接可用（本机已验证与 mygo v0.7.1 混编可运行） |
| **自绘标题栏**（默认，不使用系统标题栏）：`TitleBarStyle: TitleBarHidden` + `HideWindowButtons: true` + `.DragWindow()`，配合自绘 `─ □ ✕` | 系统标题栏观感差（Windows 尤甚）。此组合**保留窗口阴影、圆角、四边缩放**，比 `Frameless` 优。标题栏只放品牌与窗口按钮，**不显示速率与连接状态**（速率属于首页与托盘，设计 §4.4.0） |
| **系统托盘** `mygo.NewTray` + 菜单 + `Tray.SetTitle`；`OnClose` 拦截实现关窗后后台运行 | 真·操作系统托盘；关窗收进托盘、进程保活（本机实测通过） |
| **`ui.NewTester`**：无窗口构建视图、点击、输入、断言 | 界面逻辑进常规 `go test`，CI 不需要浏览器或 Playwright |
| 桌面能力齐全：托盘、菜单、全局快捷键、通知、深链接 `urlSchemes`、开机自启、`Secrets`（系统钥匙串/凭据管理器）、网络状态、`Power.OnSuspend`、主题/强调色 | VPN 客户端必需的系统集成都是一等公民，不用自己调 Win32 / AppKit |
| 打包与分发：`.app`+`.dmg`、NSIS 安装器、`.deb`+`install.sh`、公证、代码签名 | 三平台安装包一次产出 |
| 签名自动更新（Sparkle 式更新窗、**delta 增量更新**） | VPN 客户端必须能强推安全更新 |
| `Resources` + 平台资源目录（`resources/windows-amd64/wintun.dll`） | 按平台放架构相关的 `wintun.dll` 与 helper，构建时自动挑选、自动签名 |
| `linux.webview: false` | Debian 包只依赖 GTK，**不依赖 WebKitGTK** |

### 2.3 三项关键结论（已在本机实测，不是推测）

> 完整验证记录见详细设计 §1.3。这三条直接决定了架构。

**① 界面：确认走原生 UI，不用 WebView。**
实测 `CGO_ENABLED=0` 编译 MyGO 原生 UI 示例成功（13.9 MB），窗口在本机正常创建并运行（工作集 79 MB）。控件集覆盖本产品全部需求，且有 `ui.NewTester` 可在无窗口环境做界面测试。因此**没有前端构建链、没有 IPC、没有 WebView 依赖**。

**② 内核：`xray-core` 能作为 Go 库进程内嵌，子进程不是唯一选项。**
实测 `go get github.com/xtls/xray-core` 拉取成功，并在进程内调用三个公开 API：

```go
core.LoadConfig("json", reader)                     // 进程内配置校验，等价 xray -test
inst, err := core.StartInstance("json", cfgBytes)   // 在宿主进程内启动内核
inst.Close()                                        // 幂等；关闭后端口立即释放
```

日志输出 `Xray 26.3.27 started`，`pid` 与宿主进程一致，SOCKS 入站端口可正常连接，`Close()` 可重复调用不 panic。**结论：采用库内嵌，单进程模型。**

**③ 代价与取舍（诚实说明）。**

| 项 | 子进程方案 | 库内嵌方案（采用） |
|---|---|---|
| 进程数 | 2（+helper） | **1**（+可选 helper） |
| 进程间通信 | stdin 传配置 + gRPC 回环端口 | 无；内存直连（还省掉端口暴露） |
| 配置落盘 | 需临时文件或 stdin | **不落盘**，`[]byte` 直接传 |
| 崩溃隔离 | 内核崩溃 UI 存活 | **无隔离**：内核 panic 会带走进程（有 `recover()` 降级方案） |
| 内核重启 | 重新 spawn | 需验证同进程 `Close → StartInstance` 是否干净 |
| 二进制体积 | 主程序 14 MB + 内核 14.3 MB | **单文件约 44 MB**（未裁剪）；目标裁到 ≤ 30 MB |

**净结论**：内嵌换来"零 IPC、零端口暴露、配置不落盘、单二进制分发"，代价是体积与崩溃隔离。对个人版代理工具，收益明显大于代价，故**采用内嵌**；`recover()` + 实例级重建作为崩溃对策（详细设计 §6.5.3）。

**④ 特权边界（唯一必须保留的独立进程）。**
TUN 与系统路由需要 root，而 GUI 进程是普通用户权限：
- macOS/Linux：注册特权辅助程序 `vray-helper`（macOS：`SMAppService` 登录项；Linux：polkit 策略 + `pkexec`），只做白名单操作（建 TUN FD / 加删路由 / 设还原 DNS），把 fd 交回主进程（`XRAY_TUN_FD` 注入，与上游 Android/iOS 一致）。
- Windows：Wintun 与 WFP 通常不需要管理员，`wintun.dll` 随包分发即可。
- 这是**首版最大工程不确定性**，必须在 M0 用 PoC 打掉（规划 §9 风险表 R1）。

### 2.4 为什么不用 Electron / Tauri / Flutter

| 方案 | 结论 |
|---|---|
| Electron + Xray 子进程 | 包体 100 MB+、内存 200 MB+，且要额外带一个内核二进制；对一个常驻托盘的代理工具明显过重 |
| Tauri（Rust 壳） | 需要 Rust + Go 两套语言栈，Rust 侧仍要处理内核与特权，没有收益 |
| Flutter | 桌面托盘/安装器/签名链路要自建，与 Go 内核的绑定要手写 |
| WebView 版 MyGO（Web 前端） | 可行但**不必要**：包体更大、需要 IPC 与前端工具链、界面测试要引入浏览器；本产品界面（列表/表单/设置）用原生控件即可完整表达 |
| **MyGO 原生 UI + 内嵌 Xray-core** | **单语言、单进程、单二进制**；原生控件覆盖全部界面；`ui.NewTester` 让界面可测；托盘/签名/更新一站式 |

---

## 3. 竞品与差异化

| 产品 | 平台 | 优点 | 可被我们超越的点 |
|---|---|---|---|
| v2rayN | Windows 为主 | 功能全、生态大 | UI 老旧、体积大、跨平台弱 |
| Furious | Win/mac/Linux (Qt) | 跨平台、GPL | Go/Qt 双栈复杂，更新链路弱 |
| v2rayA | Linux（Web UI） | 部署灵活 | 面向自托管/路由器，非桌面体验 |
| OneXray / GoXRay | 部分平台 | Go 实现 | 单平台或能力覆盖不全 |
| Happ / Streisand | 移动为主 | iOS 生态强 | 桌面端非重点 |

**vRay 差异化主张**
1. **原生手感**：全原生 UI（MyGO `ui` 包 GPU 绘制）、原生托盘与菜单、系统强调色与深色跟随；窗口首帧 < 300 ms；已连接空闲 RSS 目标 ≤ 120 MB（含内嵌内核，实测空窗口 79 MB 为基线）。
2. **真实质量指标**：不只有 ping，而是 "延迟 + 握手成功率 + 最近 5 分钟丢包" 的复合评分，配合内核 `observatory/leastPing` 自动选路。
3. **可解释的分流**：界面上能看到 "这条连接命中了哪条规则、走了哪个 outbound"，而不只是一个日志文件。
4. **零配置起步**：粘贴一条 `vless://`/订阅链接即可联网；高级用户仍能直接编辑完整 JSON。

---

## 4. 功能范围（按版本）

图例：`●` 必须 ｜ `○` 可选 ｜ `—` 不做

### 4.1 节点与订阅
| 功能 | v1.0 | v1.1 | 说明 |
|---|---|---|---|
| `vless://` `vmess://` `trojan://` `ss://` `hysteria2://` `socks://` 链接解析 | ● | | 含 REALITY、Vision、mKCP、WS、gRPC、XHTTP 参数 |
| 剪贴板/QR/文件导入（批量） | ● | | 二维码识别走前端库或系统能力 |
| 订阅 URL 导入、手动+定时更新、`subscription-userinfo` 流量/到期展示 | ● | | 支持 User-Agent 伪装与 base64 列表 |
| 分组（手工 / 订阅 / 自动测速） | ● | | |
| 节点搜索、排序、自定义别名、收藏 | ● | | |
| 分享链接导出、二维码导出 | ○ | ● | |
| 订阅合并去重、多订阅并存 | ● | | |

### 4.2 连接与代理
| 功能 | v1.0 | v1.1 | 说明 |
|---|---|---|---|
| 系统代理模式（HTTP/SOCKS 混合入站 + 系统代理设置） | ● | | 无需特权，默认模式 |
| TUN 全局模式 | ● | | 依赖特权辅助程序（macOS/Linux） |
| 分流模式：全局 / 规则 / 直连 | ● | | |
| 快速切换节点（不重启进程，走 gRPC `AlterOutbound`） | ○ | ● | v1.0 先做重启切换 |
| 自动选择（`leastPing` / `leastLoad` balancer） | ○ | ● | |
| 规则集管理：geoip/geosite、自定义域名/IP 规则、进程规则 | ● | | 预设模板 + 可视化编辑 |
| DNS 设置（DoH/DoT/本地、fakeDNS、`dns` outbound） | ● | | |
| 开机自启 + 静默启动到托盘 | ● | | |
| 局域网共享（允许 LAN 连接） | ○ | ● | |
| 订阅级/节点级 TUN 例外（直连内网网段） | ● | | 防回环必需 |

### 4.3 观测与运维
| 功能 | v1.0 | v1.1 | 说明 |
|---|---|---|---|
| 实时上下行速率、累计流量（`StatsService`） | ● | | 1s 采样，滚动 60s 曲线 |
| 当前连接列表（目标、进程、规则命中、outbound） | ○ | ● | |
| 单节点测速（真实请求 + 握手延迟） | ● | | |
| 批量测速（并发 + 取消） | ● | | |
| 内核日志查看、级别切换、关键词过滤 | ● | | |
| 一键诊断包导出（脱敏 config + 日志 + 系统信息） | ○ | ● | |
| 托盘实时速率显示（MyGO `Tray.SetTitle`） | ● | | macOS 用 figure space 对齐数字 |

### 4.4 平台与分发
| 功能 | v1.0 | 说明 |
|---|---|---|
| macOS 12+（arm64 + amd64 universal，`.dmg`，公证） | ● | MyGO `-platform darwin/universal` |
| Windows 10/11（x64 + arm64，NSIS 安装器，代码签名） | ● | 随包 Wintun |
| Linux（x64 + arm64，`.deb` + `install.sh`，可选 AppImage 风格 tar） | ● | |
| 深链接（`vray://` 导入）、文件关联（`.json`/`.txt` 订阅） | ● | MyGO `urlSchemes` / `fileAssociations` |
| 中/英/繁 i18n | ● | MyGO i18n 目录 |
| 签名自动更新 + 增量更新 | ● | MyGO `updates` + `deltas` |
| 系统主题（浅/深）跟随 | ● | |

---

## 5. 信息架构与主要用户流程（摘要）

完整流程图见详细设计 §7。

```mermaid
flowchart LR
  A[首次启动] --> B[引导: 选择导入方式]
  B --> C[粘贴链接 / 扫码 / 订阅 URL / 导入文件]
  C --> D[解析 & 校验]
  D --> E[节点列表 + 自动测速]
  E --> F[一键连接]
  F --> G{模式}
  G -->|系统代理| H[混合端口 + 系统代理]
  G -->|TUN| I[特权辅助程序建 TUN]
  H --> J[连接成功: 托盘显示速率]
  I --> J
```

---

## 6. 路线图与里程碑

总工期估算：**4 个里程碑，约 14 周**（1 名全职 Go + 1 名兼职前端/设计）。

| 里程碑 | 周期 | 交付物 | 验收标准（Exit Criteria） |
| **M0 技术验证 (PoC)** | 2 周 | ① 原生 UI 壳 + 内嵌 xray 的最小可运行程序（`core.StartInstance`，混合入站）；② **实测 `Close → StartInstance` 能否复用**；③ 体积裁剪实验（`-s -w` + 最小注册集）；④ macOS `utun` / Linux `tun` FD 获取 PoC | 单进程内 curl 透过本地 SOCKS 出网；ENG-01～ENG-05 全绿；体积 ≤ 30 MB；TUN 在 macOS 与 Linux 各跑通且无回环 |
| **M1 可用版本 (Alpha)** | 5 周 | 原生 UI 六页（首页/节点/订阅/规则/设置/日志）+ 节点与订阅管理 + 系统代理模式 + 托盘 + 通知 + `ui.NewTester` 用例 | 导入订阅→连接→切换节点→断开 全链路无崩溃；`LoadConfig` 预检 100% 拦截坏配置；视图测试全绿；日志无敏感信息 |
| **M2 TUN 与规则 (Beta)** | 4 周 | 特权辅助程序（三平台）、TUN 全局模式、分流规则编辑、DNS 设置、防泄漏策略 | macOS/Linux 首次连接正确弹授权；异常退出后路由/DNS 自动复原；规则编辑器改动能即时生效 |
| **M3 分发与更新 (RC→1.0)** | 3 周 | 三平台安装包、公证与签名、自动更新（含 delta）、i18n、诊断包、崩溃上报 | 三平台从零安装成功率 ≥ 99%（自测矩阵）；1.0.1 → 1.0.2 增量更新在三个平台都成功 |
| **v1.1** | +4 周 | 热切换节点、balancer 自动选优、连接列表、诊断包完善 | 切换节点 < 1.5 s 且不断开已有 TCP 之外的新连接（新连接即时走新出口） |

**版本号策略**：语义化版本；`1.0.x` 仅修安全/兼容问题；订阅格式或配置 schema 破坏性变更 → 次版本号 + 迁移器（`schemaVersion` 字段）。

---

## 7. 成功指标（North Star 与护栏）

| 类型 | 指标 | 目标 |
|---|---|---|
| 激活 | 首次启动到成功连接的中位耗时 | < 90 s（含订阅导入） |
| 稳定性 | 每 1000 次连接尝试的异常退出率 | < 0.5 |
| 资源 | 空闲（已连接、无流量）常驻内存 / 进程数 | < 80 MB / ≤ 2 进程 |
| 质量 | 连接成功后 5 分钟内掉线率 | < 2 % |
| 安全 | 默认配置下的 DNS 泄漏（自测套件） | 0 例 |
| 更新 | 发布后 7 天内升级到最新版本的用户占比 | ≥ 70 % |

---

## 8. 非功能需求

- **性能**：窗口首帧 < 300 ms；节点列表 1000 条滚动 60 fps；测速 50 个节点并发完成 < 20 s。
- **可靠**：内核崩溃自动重启（最多 3 次/5 分钟）并提示；程序被强杀后，下次启动检测到残留路由/TUN 并自动清理。
- **安全**：订阅与凭据可存系统钥匙串（MyGO `Secrets`，单条 ≤ 2560 字节，超限则加密落盘）；日志默认脱敏 UUID/密码/订阅 URL；不内置遥测，崩溃上报需显式同意。
- **合规**：MPL-2.0 要求对 `xray-core` 的修改开源（我们不改内核，仅分发未修改二进制 + 附许可证与来源声明）；自研部分采用与业务匹配的许可（建议 GPL-3.0 或 MIT+商业授权双许可，需在立项时确定）。
- **可访问性**：键盘可达、VoiceOver/NVDA 基本可用、深浅色对比度达标。

---

## 9. 风险登记册

| # | 风险 | 影响 | 概率 | 缓解 |
|---|---|---|---|---|
| R1 | macOS 特权辅助程序（`SMAppService` 注册 + XPC + 公证）实现复杂 | 高 | 中 | M0 先 PoC；提供降级路径（系统代理模式始终可用）；DNS 改写走 `networksetup` 而非 SystemConfiguration，降低 entitlement 与公证风险 |
| R2 | Xray TUN 回环（内核自身流量进 TUN） | 高 | 中 | 严格使用 `autoOutboundsInterface`；连接前解析并固定 outbound 目标 IP；E2E 覆盖"拨号失败后网络仍可用" |
| R3 | Linux 发行版差异（systemd-resolved 缺失、非 glibc、无 polkit） | 中 | 高 | `autoSystemDnsToGateway` 仅作可选开关；默认 DNS 由客户端自己接管；用类似 `mygo doctor` 的环境自检 |
| R4 | 上游 Xray 配置 schema 变动（内嵌后随版本编译进二进制） | 中 | 中 | 固定内核版本 + 升级流程（设计 §12.5）；`LoadConfig` 集成测试覆盖全部黄金配置 |
| R5 | MyGO 为较新框架（API 可能演进） | 中 | 中 | 固定 `go.mod` 版本；`internal/shell` 隔离框架 API，`ui` 调用集中在 `internal/ui` 一层 |
| R6 | Windows Wintun 驱动签名/企业策略拦截 | 中 | 低 | 只分发官方预签名 `wintun.dll`，且架构与内嵌内核一致；安装器给出指引 |
| R7 | ~~二进制体积：内嵌后单文件约 44 MB~~ | — | — | **已缓解（2026-10-27 实测）**：自建 `internal/core/distro` 替代 `distro/all` 后，空壳+内核裁剪构建 **10.71 MB**（默认 14.96 MB），远低于 30 MB 目标。随页面增加仍需 CI 体积门禁（`scripts/check-size.sh`，S10-2） |
| R8 | 批量测速实现路径未定（复用运行中内核 vs 进程内临时实例） | 中 | 中 | M1 做 API 探针实验定方案；并发上限 4；若不达标把 50 节点目标放宽到 30 s（设计 §5.6） |
| R9 | **内嵌后内核 panic 会带走整个应用**（无进程隔离） | 高 | 低 | 所有内核调用点包 `recover()` → `Problem.CORE_PANIC`，降级为"仅系统代理/直连可用"；写 `last-panic.log` 供下次启动提示；M0 用 ENG-04 注入验证 |
| R10 | ~~同进程 `Close()` 后能否再次 `StartInstance`~~ | — | — | **已关闭（2026-10-27 实测）**：3 轮 Start/Close 全部成功，端口每轮释放，goroutine 5 → 3。切节点可走 `Stop()` → `Start()`，无需重启应用。证据见 [notes/s1-baseline.md](./notes/s1-baseline.md) |
| R11 | CrychicUI 声明依赖 `mygo v0.5.5`，我们实际用 `v0.7.1`（MVS 取高版本）；上游若后续不兼容会编译破裂 | 中 | 中 | 已实测混编可编译可运行；CI 加 UI-04 回归（每次升 mygo 都跑）；退路：`replace` 固定版本，或把用到的组件抄进 `internal/ui/kit`，或整体退回直接用 MyGO `ui` |
| R12 | 误把 CrychicUI 的 `desktop.WindowFrame`/`TrayMenu` 当成真窗口/真托盘 | 低 | 中 | 已在设计 §4.1.1 与 §4.4.0 明文禁止；评审检查项；真托盘只用 `mygo.NewTray` |
| R13 | 自绘标题栏失去系统能力：右键窗口系统菜单、最大化按钮的 Snap Layouts 悬停面板 | 中 | 高 | 设计 §4.4.0(7) 已列取舍：自绘右键菜单；双击标题栏最大化与 `Win+方向键` 仍可用。保留阴影/圆角/四边缩放是选 `TitleBarHidden + HideWindowButtons` 而非 `Frameless` 的关键 |
| R14 | CrychicUI 只声明 `mygo v0.5.5`，`go mod tidy` 会把 mygo 降回 v0.5.5，导致 `HideWindowButtons` 等 v0.7 字段编译失败 | 高 | 高 | `go.mod` 显式 `require mygo v0.7.1`；CI 加 `go list -m github.com/egoist/mygo` 断言（设计 §4.1.1） |

---

## 10. 后续演进（1.1 之后）

1. **v1.2 场景化配置**：配置文件仓库 + 一键切换（"公司直连 / 家宽分流 / 公共 WiFi 全代理"）。
2. **v1.3 团队包**：由运营者签名分发的 "托管配置包"（订阅 + 规则 + 品牌化托盘），面向小型服务商。
3. **v2.0 平台扩展**：Android（Xray `VpnService` fd 注入，`XRAY_TUN_FD`）；iOS/macOS NetworkExtension 需评估 App Store 政策。
4. **可选**：本地 Web 控制台（独立可执行文件，复用同一套 `internal/app` 业务层；仅作脚本化/远程管理用途，不影响主程序的纯原生 UI 定位）。

---

## 11. 组织与交付

- **团队**：1 名 Go/桌面（内核集成、特权、打包）、1 名前端（界面、i18n）、0.5 名设计、0.5 名 QA（三平台测试矩阵）。
- **分支策略**：`main` 保护 + PR 必过 CI（`go vet ./...` 三平台 + 单测 + 配置生成黄金测试 + E2E smoke）。
- **发布列车**：每 2 周 RC 一轮；安全修复 48 小时内出补丁版本。
- **文档**：本规划 + [详细设计](./02-detailed-design.md) + `CONTRIBUTING.md` + 用户手册（站点托管于 MyGO 静态站点能力或 GitHub Pages）。

---

## 12. 与详细设计的对应关系

| 规划条目 | 详细设计章节 |
|---|---|
| 规划 §2.1 Xray 能力与约束 | 设计 §3 上游能力矩阵、§6.4 TUN 与回环防护 |
| 规划 §2.3 特权与子进程 | 设计 §6.5 进程生命周期、§6.6 特权辅助程序 |
| 规划 §4 功能范围 | 设计 §5 模块设计、§7 流程图 |
| 规划 §5 信息架构 | 设计 §8 UI 线框图 |
| 规划 §8 非功能需求 | 设计 §9 数据与存储、§10 安全与隐私 |
| 规划 §6 里程碑 | 设计 §11 测试策略（每个里程碑的 DoD） |

> 约定：本文中单独编号（如「设计 §6.5」）一律指**详细设计**的对应章节；本文自身小节写作「规划 §x」。
