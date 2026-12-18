# vRay 详细设计（Detailed Design）

> 对应产品规划：[产品规划](./01-product-plan.md) ｜ 文档版本：v2.0 ｜ 目标版本：v1.0
> 技术栈：**MyGO 原生 UI**（`github.com/egoist/mygo` 的 `ui` 包，GPU 绘制，**不使用 WebView**）+ **Xray-core 作为 Go 库进程内嵌**（不启动子进程）
> 阅读顺序建议：§1.3 实测结论 → §2 架构 → §5 模块 → §6 内核集成 → §7 流程图 → §8 线框图

---

## Ŀ¼

1. [设计目标与约束](#1-设计目标与约束)
2. [总体架构](#2-总体架构)
3. [上游能力矩阵](#3-上游能力矩阵)
4. [技术选型与工程结构](#4-技术选型与工程结构)
5. [模块设计](#5-模块设计)
6. [Xray 集成设计](#6-xray-集成设计)
7. [流程图](#7-流程图)
8. [UI 设计](#8-ui-设计)
9. [数据与存储](#9-数据与存储)
10. [安全与隐私](#10-安全与隐私)
11. [测试策略](#11-测试策略)
12. [构建分发与更新](#12-构建分发与更新)
13. [可观测性与诊断](#13-可观测性与诊断)
14. [附录：接口契约与配置示例](#14-附录接口契约与配置示例)

---

## 1. 设计目标与约束

### 1.1 目标

| 编号 | 目标 | 可验证方式 |
|---|---|---|
| G1 | 一条分享链接 / 订阅即可连通 | 冷启动 → 连接中位数 < 90 s |
| G2 | 两种代理模式：系统代理（无特权）与 TUN（需要特权），共用同一套配置生成 | 同一节点在两种模式下生成配置仅 `inbounds` 段不同 |
| G3 | 单一进程、单一二进制；UI 不因内核异常而白屏或崩溃 | 配置错误时 UI 仍可交互并给出可读错误；进程数恒为 1（+ 可选 helper） |
| G4 | 分流规则可解释 | 日志/连接列表能给出 `ruleTag → outbound` |
| G5 | 退出（含异常退出后重启）必须还原系统状态 | 强杀后路由表/DNS 无残留 |
| G6 | 三平台可交叉构建、可签名、可增量更新 | CI 一条流水线产出全部产物 |

### 1.2 硬约束（已在本机实测确认）

> 以下 6 条来自上游源码与我本机的实测验证，不是推测。验证方法见 §1.3。

1. **MyGO 要求 `CGO_ENABLED=0`**，且 xray-core 也满足此条件（`wintun`、`wireguard`、`quic-go`、`utls` 全是纯 Go 或通过 `syscall`/`purego` 调用）→ **两者可以在同一二进制里共存**。
2. **MyGO 主线程规则**：`App.Run()` 必须在主 goroutine；事件回调、菜单/托盘点击在主线程，必须短小；原生 UI 的视图函数每帧在主线程执行 → **所有内核控制与网络 IO 必须放 goroutine，视图只读状态快照**。
3. **Xray TUN 不是真 VPN**：它是把 L3 流量导入代理引擎的设备。配置 `0.0.0.0/0 → tun` 会导致内核自身上行流量回环。必须用 `autoOutboundsInterface`（默认随 `autoSystemRoutingTable` 开启）或静态主机路由排除。
4. **系统 DNS 与 TUN 的关系**：macOS 上 TUN 的 `dns` 字段不修改系统 DNS；Linux 的 `autoSystemDnsToGateway` 依赖 `systemd-resolved` + `resolvectl`，条件不满足上游会**拒绝启动**。故客户端必须自己实现"系统 DNS 接管/还原"（§6.4.3），并把 `autoSystemDnsToGateway` 作为可选开关而非默认。
5. **Xray 没有"当前连接列表"的公开 API**：连接级视图只能来自日志观察器 + `StatsService` 计数（§6.8）。
6. **MyGO `Secrets` 单条上限 2560 字节**（Windows 凭据管理器限制），超出需自行加密落盘。

### 1.3 本机验证记录（v2.0 架构的依据）

| 验证项 | 方法 | 结果 |
|---|---|---|
| xray-core 能否作为库内嵌 | `go get github.com/xtls/xray-core@latest` → 调用 `core.StartInstance("json", []byte(cfg))` | **可以**。日志 `Xray 26.3.27 started`，`pid` 与宿主进程相同；`LoadConfig` 可在进程内做配置校验；`Instance.Close()` 幂等，关闭后端口立即释放 |
| 内嵌的二进制代价 | `import _ ".../main/distro/all"` + `core`，`CGO_ENABLED=0` 构建 | **43.6 MB**（Debug 未裁剪）。官方独立 `xray.exe` 约 **14.3 MB**。相差约 29 MB，主要是 Go 二进制含调试符号与未裁剪的 distro |
| 能否裁剪 | 计划用 `-ldflags="-s -w"` + 只导入用到的协议子包替代 `distro/all` | 待 M0 实测（目标 ≤ 26 MB） |
| MyGO 原生 UI 能否运行 | `go build` 官方 `examples/counter-native`（`CGO_ENABLED=0`） | **可以**。13.9 MB，窗口成功创建并持续运行，工作集 79 MB |
| 原生 UI 控件覆盖度 | 枚举 `ui` 包导出符号 | 覆盖本产品全部需求：`Sidebar`/`List`/`Table`/`Tabs`/`Split`/`Form`/`TextInput`/`SearchField`/`Select`/`Combobox`/`Switch`/`Checkbox`/`Slider`/`Progress`/`Meter`/`Badge`/`Tooltip`/`Popover`/`Dialog`/`AlertDialog`/`Toast`/`Tree`/`Accordion`/`RichText`/`chart`（`Line`/`Area`/`Plot`/`Time`/`Stack`）/`Motion`/`Timeline`/`Theme` |
| 原生 UI 可测性 | 文档与符号 | 有 `ui.NewTester`，可在**无窗口**环境点击、输入、断言（本机可直接跑 `go test`） |
| Go 依赖拉取 | `GOPROXY=https://goproxy.cn` | 正常。`mygo v0.7.1` 15 s 拉取完成 |

> **结论**：改用"纯原生 UI + 库内嵌"后，进程数从 3 降到 1（TUN 模式额外 1 个 helper），不再需要 stdin 传配置、SIGTERM 回收、gRPC 回环端口、孤儿进程清理这一整套机制；代价是二进制体积与"内核 panic 会带走 UI"这一新风险（§6.5.3 有对策）。

---

## 2. 总体架构

### 2.1 进程与层次（单进程模型）

```mermaid
flowchart TB
    subgraph P1["进程：vRay（唯一主进程，纯 Go，CGO_ENABLED=0）"]
        direction TB
        MAIN["main(): mygo.App.WhenReady → NewWindow(Content: ui.View(a.view))"]
        UI["UI 层（每帧在主线程执行）<br/>a.view(*ui.Context)"]
        STATE["状态层 app.State<br/>互斥锁保护的快照 + 事件序号"]
        SVC["业务层 internal/app<br/>Profiles / Sources / Rules / Settings"]
        KERN["内核算子 internal/core<br/>Engine（持有 *xray.Instance）"]
        STORE["存储 internal/store<br/>SQLite + Secrets"]
        MAIN --> UI
        UI -- "读：Snapshot()" --> STATE
        UI -- "写：调用方法（非阻塞）" --> SVC
        SVC --> KERN
        SVC --> STORE
        KERN -- "状态变更后 Invalidate()" --> STATE
        STATE -- "ui 重绘" --> UI
    end

    subgraph P2["可选进程：vray-helper（仅 TUN 模式 / macOS+Linux）"]
        HP["白名单：建 TUN FD / 加删路由 / 设还原 DNS"]
    end

    KERN -- "进程内调用 core.StartInstance / Instance.Close" --> XR["Xray-core（同一进程内 goroutine）"]
    KERN -- "Xray gRPC /api 包（进程内 bufconn 或回环）" --> XR
    KERN -- "polkit / SMAppService" --> HP
    HP --> OS["操作系统网络栈"]

    style P1 fill:#eef6ff,stroke:#3b82f6
    style P2 fill:#fff7ed,stroke:#f59e0b
```

**与上一版的差异（为什么这么改）**

| 项 | 子进程方案（已废弃） | 单进程内嵌（现行） |
|---|---|---|
| 进程数 | 主程序 + `xray`（+ helper） | 1（+ 可选 helper） |
| 配置传递 | stdin / 临时文件 | 直接 `[]byte` 交给 `StartInstance` |
| 状态获取 | gRPC over `127.0.0.1:随机端口` | 直接调用 Go 接口；统计走 `stats` 服务对象 |
| 内核停止 | SIGTERM → 等 3 s → SIGKILL | `Instance.Close()`（实测幂等） |
| 崩溃隔离 | 内核崩溃 UI 存活 | **无隔离**：内核 panic 会带走进程（对策见 §6.5.3） |
| 界面 | WebView + 生成 TS 客户端 | `ui` 包声明式视图，无 WebView、无 IPC |

**分层原则**

- **UI 只依赖 `app.State` 的只读快照**。视图函数不得直接调用内核或做 IO，否则会阻塞主线程导致掉帧。
- **业务方法一律非阻塞**：耗时的（导入订阅、测速、连接）在内部起 goroutine，立即返回；进度通过状态版本号驱动重绘。
- **`internal/core` 不认识 UI**：它只暴露 `Engine` 接口与 `Stats()`/`State()` 读取方法，便于无窗口单测。
- 重绘触发统一走 `ui` 的失效机制（`Context.Invalidate`/绑定值变更），不手动 `for { update() }` 轮询。

### 2.2 运行时数据流（连接态）

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户（点击"连接"）
    participant V as view()（主线程，每帧）
    participant A as app.Service
    participant E as core.Engine
    participant X as xray.Instance（同进程）
    participant S as app.State

    U->>V: 点击 PrimaryButton
    V->>A: Connect(profileID, mode)  // 起 goroutine，立即返回
    A->>S: Phase = Connecting（版本号++）
    S-->>V: 下一帧读到 Connecting → 重绘
    A->>E: Start(cfgBytes, mode)
    E->>X: core.LoadConfig → core.New → Start（实测可行）
    X-->>E: 就绪 / 错误
    E-->>A: 结果
    A->>S: Phase = Connected / Problem{Code}
    A->>A: 启动统计采样 goroutine（500ms）
    loop ÿ 500ms
        A->>E: Stats()
        E-->>A: 上下行累计
        A->>S: Traffic 更新（版本号++）
    end
    U->>V: 点击"断开"
    V->>A: Disconnect()
    A->>E: Stop()（还原副作用 → Close）
    A->>S: Phase = Idle
```
## 3. 上游能力矩阵

本表是"我们能用什么"的唯一事实来源，来自 `xray-core` 源码与官方文档。

### 3.1 入站（inbounds）—— 我们生成的部分

| 我们生成的入站 | 协议 | 用途 | 关键字段 |
|---|---|---|---|
| `in-socks`（默认） | `mixed`（socks 4/5 + HTTP） | 系统代理模式；本地应用手动指向 `127.0.0.1:<port>` | `port`、`listen`、`sniffing` |
| `in-tun`（TUN 模式） | `tun` | 全局模式 | `name`（`utunN`/`xray0`/`vraytun`）、`mtu`、`gateway`、`dns`、`autoSystemRoutingTable`、`autoOutboundsInterface`、`desc`（Windows Wintun 适配器类型） |
| `in-api`（内部） | `dokodemo-door` | API 入口（`tag=api`，仅 `127.0.0.1`） | `address`、`port` |
| （可选）`in-lan` | `mixed` 绑定 `0.0.0.0` | 局域网共享（v1.1） | `listen` |

**约束**：`tun` 入站的 `port` 必须为 `0`（不监听端口），`settings.name` 在 macOS 必须匹配 `utunN`、FreeBSD 必须匹配 `tunN`；Windows 需 `wintun.dll` 与 `xray.exe` 同目录；Android/iOS 需 `XRAY_TUN_FD`。
→ **我们的落地方式**：`vray-helper` 先在特权侧创建 utun/tun（拿到 fd），再以 `XRAY_TUN_FD` 方式交给内核（Android/iOS 同样的机制），从而避免内核自己 require root（§6.6）。

### 3.2 出站（outbounds）—— 节点即 outbound

| 协议 | 支持的特征（来自 `infra/conf` 加载器与 proto） | 分享链接映射 |
|---|---|---|
| `vless` | `id`、`flow`（`xtls-rprx-vision`）、`encryption`（含 X25519/ML-KEM 类后量子）、`reverse` | `vless://uuid@host:port?type=tcp&security=reality&fp=chrome&pbk=…&sni=…&sid=…&flow=xtls-rprx-vision` |
| `vmess` | `id`(UUID)、`alterId`、`security`、`experiments` | `vmess://base64(json)` |
| `trojan` | `password`、`flow` | `trojan://password@host:port?sni=…` |
| `shadowsocks` | `method`、`password`；SS-2022 走 `shadowsocks_2022` | `ss://base64(method:pass)@host:port` |
| `hysteria` | `proxy/hysteria`（客户端：`client.go`） | `hysteria2://auth@host:port?sni=…` |
| `wireguard` | `proxy/wireguard`（`xray wg` 工具） | `.conf` 导入 |
| `masque` | `proxy/masque`（客户端连接池） | 暂仅高级 JSON 编辑 |
| `socks` / `http` | 上游代理链（联动出口） | — |
| `freedom`（直连） | `domainStrategy`、`fragment`、`noise` | 系统内置 |
| `blackhole`（拦截） | — | 系统内置（广告拦截规则指向它） |
| `dns` | Xray 自带 DNS 出站（用于 `dns` 规则） | 系统内置 |

### 3.3 传输层（`streamSettings`）映射表

| JSON 字段 | 取值 | 分享链接参数 |
|---|---|---|
| `network` | `tcp` / `ws` / `grpc` / `httpupgrade` / `xhttp`(`splithttp`) / `kcp` / `quic` | `type=` |
| `security` | `none` / `tls` / `reality` | `security=` |
| `tls.serverName` | SNI | `sni=` / `host=` |
| `tls.allowInsecure` | bool | `allowInsecure=1` |
| `tls.fingerprint` | uTLS 指纹（`chrome` 等） | `fp=` |
| `tls.alpn` | 数组 | `alpn=` |
| `reality.publicKey` / `shortId` / `spiderX` | REALITY 三要素 | `pbk=` / `sid=` / `spx=` |
| `ws.path` / `ws.headers.Host` | 路径与 Host | `path=` / `host=` |
| `grpc.serviceName` | gRPC 服务名 | `serviceName=` / `path=` |
| `xhttp.path` / `xhttp.mode` / `xhttp.extra` | XHTTP 参数（`auto`/`packet-up`/`stream-up`…） | `path=` / `mode=` / `extra=` |
| `sockopt.tcpFastOpen` / `mark` / `domainStrategy` | socket 级 | `tfo=` 等 |
| `multiplex`（`proxyman.MultiplexingConfig`） | `enabled` / `concurrency` / `xudpConcurrency` | — |

### 3.4 智能与观测

| Xray 组件 | API | 我们怎么用 |
|---|---|---|
| `app/observatory` | `ObservatoryService`：`alive`、`delay`、`lastErrorReason`、`healthPing` | 后台健康探测，喂给节点质量评分与 tray 状态 |
| `app/router`（含 `balancer`） | `RoutingService`（规则增删/查看）、`balancer` 配置 | 自动选优（`leastPing`/`leastLoad`）与规则可视化 |
| `app/stats` | `StatsService.GetStats/QueryStats/GetSysStats` | 速率曲线、节点累计流量、内核内存/GC |
| `app/log` | `LoggerService`（`RestartLogger` 改级别） | 日志面板 + 规则命中解析 |
| `app/proxyman` | `HandlerService.AddOutbound/AlterOutbound/RemoveOutbound` | **热切换节点**（不重启进程）；`AddInbound` 用于动态开关 `in-tun` |
| `app/commander` | gRPC 服务端 | 配置 `api` 段 + `dokodemo-door` 入站 |

---

## 4. 技术选型与工程结构

### 4.1 选型结论

| 关注点 | 选择 | 理由 |
|---|---|---|
| 外壳 | **MyGO**（窗口/托盘/菜单/通知/深链接/自启/更新） | 系统集成一站式；纯 Go、`CGO_ENABLED=0` |
| UI 组件库 | **CrychicUI**（`github.com/ELY-Open-Source/CrychicUI`，MIT，38 包 1500 组件） | 基于 MyGo `ui` 的上层组件库，外观统一、自带动效与音效；本机实测与 mygo v0.7.1 混用可编译可运行（§4.1.1） |
| 窗口标题栏 | **自绘标题栏**：`TitleBarStyle: mygo.TitleBarHidden` + `HideWindowButtons: true` | **不使用系统标题栏**（Windows 系统标题栏观感差）。此组合**保留窗口阴影、圆角、四边缩放**，比 `Frameless` 好；标题栏由 CrychicUI 组件绘制（§4.4.0） |
| 标题栏内按钮 | 自绘 `─ □ ✕`（Win/Linux 右侧，Windows 11 风格 44×36 悬停块）/ 红绿灯（macOS 左侧） | 调 `win.Minimize/Maximize/Close`；**标题栏不放速率与状态**，只放品牌与按钮 |
| 内核 | **xray-core 作为 Go 库进程内嵌**（`core.StartInstance`） | 单进程、零 IPC、配置直接传 `[]byte`；实测可用 |
| 内核注册清单 | 自建 `internal/core/distro`（**不用** `main/distro/all`） | 见 §4.3.1：`distro/all` 是 48 个包的"全套插件清单"，会把服务端/TOML/YAML/CLI 一并编进来 |
| 内核接口 | 直接调 Go 方法 + 进程内 gRPC（`bufconn`） | 免去回环端口；统计/路由/观测全部可编程 |
| 视图模型 | `app.State`（互斥锁 + 版本号）驱动，视图为纯函数 | 主线程不掉帧；逻辑可单测 |
| 存储 | SQLite（`plugins/sqlite` 或纯 Go 驱动） | 节点/订阅可 > 1000 条，需要查询与事务 |
| 敏感数据 | MyGO `Secrets` + 超限加密落盘 | 系统级加密 |
| 协议解析 | 自研 `internal/suburl`（纯函数） | 完全自定义的兼容性与容错 |
| 图表 | CrychicUI `chart` 包（60 个组件）+ `ui/chart` | 速率曲线、质量分布直接可用 |
| 动效 | CrychicUI `motion`/`fx` + MyGo `Motion`/`Transition` | 遵循系统"减弱动态" |

### 4.1.1 UI 组件库：CrychicUI 评估结论

**它是什么**：MyGo 原生 UI 之上的组件库，`go.mod` 里只有 `github.com/egoist/mygo v0.5.5` 一个直接依赖。38 个分类包（`button`/`layout`/`input`/`choice`/`feedback`/`data`/`chart`/`navigation`/`overlay`/`desktop`/…），共 1500 组件，MIT，Lucide 图标，音效在 `sound` 包里合成（不读音频文件）。

**本机实测**（不是看 README 猜的）：

| 项 | 结果 |
|---|---|
| `go get` 拉取 | 成功，`v0.0.0-20261027050735-bf15ddf6600a` |
| 版本约束（**有坑**） | CrychicUI 的 `go.mod` 写死 `mygo v0.5.5`。执行 `go mod tidy` 后，我们工程实际使用的是 **v0.5.5**，不是最新的 v0.7.1 —— MVS 只取各依赖声明中的**最大值**，而没有任何依赖要求 v0.7.1 |
| 显式升级 | `go get github.com/egoist/mygo@v0.7.1` 后生效（实测 `upgraded v0.5.5 => v0.7.1`），此时 CrychicUI 仍编译通过 |
| 混用编译（v0.5.5） | 成功（14.7 MB） |
| 混用编译（v0.7.1） | **成功**（15.4 MB），包含 `HideWindowButtons` 等 v0.7 新字段 |
| 运行 | **成功**，窗口正常创建，工作集 82.6 MB |
| API 风格 | 组件是函数：`func Name(c *ui.Context, required...) ui.Element`，可选项放在末尾 `NameOptions`，容器内容作为最后一个 `func()` |

**结论**：采用。但有三条约束必须写进工程规范：

1. **在 `go.mod` 里显式要求 mygo 版本，并锁住它**。因为 CrychicUI 只声明 v0.5.5，任何一次 `go mod tidy` 都可能把 mygo 悄悄降回 v0.5.5——而 v0.5 没有 `HideWindowButtons`，会直接编译失败。做法：`require github.com/egoist/mygo v0.7.1` 显式写全版本，并且**每次 `go mod tidy` 后检查 `go list -m github.com/egoist/mygo`**（CI 里加这条断言）。退路：`replace` 固定版本，或把用到的组件抄进 `internal/ui/kit`。
2. **不要用它的 `desktop.WindowFrame` / `desktop.TrayMenu` 充当真实窗口与托盘**。这两个是"应用内绘制"的演示组件：`WindowFrame` 在窗口**内部**画一个带标题栏的卡片；`TrayMenu` 画一个带弹出菜单的按钮。它们**不调用**操作系统，**不是**系统托盘，也不会创建窗口。真实能力必须来自 MyGO：`mygo.NewTray`、`mygo.NewWindow`、`mygo.WindowOptions.TitleBarStyle`。
3. **自绘标题栏时不要用 `desktop.WindowFrame` 去拼标题栏**。它是"卡片式窗口"的演示，带内阴影与圆角，套在我们的主窗口上会多出一层边框。标题栏用 `ui.Row(...).DragWindow()` + `button`/`icon` 自建（§4.4.0(3)）。

**分工**：*画界面*用 CrychicUI（`button`/`layout`/`input`/`data`/`feedback`/`chart`…）；*操作系统*用 MyGO（窗口、托盘、菜单、通知、自启、更新）。这条边界不可越过。

**体积与依赖注意**：CrychicUI 有 4157 个文件，但 Go 只编译被 import 的包；只引 `button`/`layout`/`input` 等少数包不会把 1500 个组件全带进来。CI 加体积门禁（§12.1 的 `check-size.sh`）。

### 4.2 仓库结构

```
vRay/
├── main.go                     # 入口：构造 app、mygo.App.WhenReady → NewWindow(Content: ui.View(...))
├── main_test.go
├── mygo.json                   # 纯原生 UI 项目配置（无前端，故用 JSON，见 §4.4）
├── go.mod
├── resources/
│   ├── icon.png                # 1024×1024
│   ├── tray-template.png       # macOS 模板图标（黑/透明，32×32）
│   ├── tray.png                # Windows/Linux 彩色托盘图标
│   ├── windows-amd64/wintun.dll   # TUN 必需，必须与被内嵌内核的架构一致
│   ├── darwin/bin/vray-helper
│   └── linux/bin/vray-helper
├── internal/
│   ├── app/                    # 业务编排：Profiles/Sources/Rules/Settings/Prober
│   │   ├── state.go            #   State 快照 + 版本号（唯一跨线程共享结构）
│   │   └── service.go
│   ├── ui/                     # 界面（原生）
│   │   ├── root.go             #   root.View(c)：Sidebar + 路由
│   │   ├── page_home.go
│   │   ├── page_nodes.go
│   │   ├── page_sources.go
│   │   ├── page_rules.go
│   │   ├── page_settings.go
│   │   ├── page_logs.go
│   │   ├── dialog_profile.go   #   节点编辑（Dialog）
│   │   ├── titlebar.go         #   标题栏（默认交给系统；Windows 可选自绘，§4.4.0）
│   │   ├── tray.go             #   托盘菜单与状态（§4.4.0）
│   │   ├── chrome/             #   CrychicUI 组件的薄封装与设计令牌
│   │   └── *_test.go           #   ui.NewTester 视图测试（无窗口）
│   ├── core/
│   │   ├── engine.go           #   Engine 接口 + xray 实例生命周期（§6.5）
│   │   ├── distro/distro.go    #   ← 内核注册清单，替代 main/distro/all（§4.3.1）
│   ├── core/
│   │   ├── engine.go           #   Engine 接口 + xray 实例生命周期（§6.5）
│   │   ├── configgen/          #   节点 → outbound；设置 → 完整 config
│   │   ├── apiclient/          #   进程内 gRPC（bufconn）：stats/router/observatory
│   │   ├── prober/             #   测速、质量评分
│   │   ├── routesvc/           #   规则模板与编译
│   │   ├── dnssvc/             #   DNS 方案 + 系统 DNS 接管
│   │   └── effects/            #   副作用日志与还原（§6.4.2）
│   ├── store/                  # SQLite 迁移与仓储
│   ├── suburl/                 # 分享链接/订阅解析（纯函数 + 黄金测试）
│   ├── secrets/                # 封装 mygo.Secrets
│   ├── shell/                  # MyGO 适配层（托盘/通知/窗口/自启/网络/休眠）
│   └── helper/protocol/        # 与 vray-helper 的协议定义（两端共享）
└── cmd/
    └── vray-helper/            # 特权辅助程序（独立二进制）
```

> 不再有 `frontend/`、`src/mygo.ts`、`dist/`、`package.json`、Vite。整个项目是一个 Go module。

### 4.3 依赖与版本策略

```go
// go.mod（示意，版本为本机实测可用）
module github.com/sbgayhub/vray
go 1.27.3

require (
    github.com/egoist/mygo v0.7.1                          // 系统集成：窗口/托盘/通知/更新
    github.com/ELY-Open-Source/CrychicUI v0.0.0-2026...    // UI 组件库（声明依赖 mygo v0.5.5，MVS 取 v0.7.1）
    github.com/xtls/xray-core v1.260327.0                  // 内嵌内核
    google.golang.org/grpc v1.84.0                         // 进程内 bufconn 客户端
)
```

**内核注册**：不用 `main/distro/all`，用自建的 `internal/core/distro`（完整清单见 §4.3.1）。

- **内核版本固定**：`internal/core/version.go` 中 `PinnedXray = "v1.260327.0"`。升级流程见 §12.5。
- **体积优化（M0 任务）**：用 `-ldflags="-s -w"` 并尝试用**最小注册集**替代 `distro/all`。已核实 `main/distro/all/all.go` 一共 `import _` 了 **48 个包**（涵盖 server 侧、各种传输与掩码、Lua 等），客户端用不到其中大部分；我们只需注册 `proxyman`(inbound/outbound)、`dispatcher`、`router`、`stats`、`dns`(+`fakedns`)、`observatory`、`policy`、`log`、`commander`、`tun`、`dns` 出站与 `vless`/`vmess`/`trojan`/`shadowsocks(_2022)`/`hysteria`/`wireguard`/`socks`/`http`/`freedom`/`blackhole`/`loopback` 等确实需要的协议。目标：内嵌净增 ≤ 26 MB。
- **gRPC 客户端**：仍从 xray-core 的 proto 生成 Go stub，但**不需要额外的 `genproto.sh`**——stub 由 xray-core 模块自身提供（它自己就依赖 `google.golang.org/grpc`），我们直接使用其导出的 `command` 包类型。

### 4.3.1 专题：`main/distro/all` 是什么，我们到底要不要它

> 这是最容易误解的一点：**`distro/all` 不是内核本身**，它只是"把所有可选插件都注册一遍"的空白导入包。回答问题需拆成五层。

#### （1）它是什么、在哪个文件

- 位置：`github.com/xtls/xray-core/main/distro/all`，只有一个文件 `all.go`（约 2.9 KB）。
- 内容：**全是 `import _ "..."`**，没有任何函数、类型或变量。
- 原注释写得很直白：`The following are necessary as they register handlers in their init functions.`

文件开头与分类（原文节选）：

```go
package all

import (
	// The following are necessary as they register handlers in their init functions.

	// Mandatory features. Can't remove unless there are replacements.
	_ "github.com/xtls/xray-core/app/dispatcher"
	_ "github.com/xtls/xray-core/app/proxyman/inbound"
	_ "github.com/xtls/xray-core/app/proxyman/outbound"

	// Default commander and all its services. This is an optional feature.
	_ "github.com/xtls/xray-core/app/commander"
	_ "github.com/xtls/xray-core/app/log/command"
	_ "github.com/xtls/xray-core/app/proxyman/command"
	_ "github.com/xtls/xray-core/app/stats/command"

	// Developer preview services
	_ "github.com/xtls/xray-core/app/observatory/command"

	// Other optional features.
	_ "github.com/xtls/xray-core/app/dns"
	_ "github.com/xtls/xray-core/app/dns/fakedns"
	_ "github.com/xtls/xray-core/app/log"
	_ "github.com/xtls/xray-core/app/metrics"
	_ "github.com/xtls/xray-core/app/policy"
	_ "github.com/xtls/xray-core/app/reverse"
	_ "github.com/xtls/xray-core/app/router"
	_ "github.com/xtls/xray-core/app/stats"

	// Fix dependency cycle caused by core import in internet package
	_ "github.com/xtls/xray-core/transport/internet/tagged/taggedimpl"

	// Developer preview features
	_ "github.com/xtls/xray-core/app/observatory"

	// Inbound and outbound proxies.
	_ "github.com/xtls/xray-core/proxy/blackhole"
	_ "github.com/xtls/xray-core/proxy/dns"
	_ "github.com/xtls/xray-core/proxy/dokodemo"
	_ "github.com/xtls/xray-core/proxy/freedom"
	_ "github.com/xtls/xray-core/proxy/http"
	_ "github.com/xtls/xray-core/proxy/loopback"
	_ "github.com/xtls/xray-core/proxy/shadowsocks"
	_ "github.com/xtls/xray-core/proxy/socks"
	_ "github.com/xtls/xray-core/proxy/trojan"
	_ "github.com/xtls/xray-core/proxy/vless/inbound"
	_ "github.com/xtls/xray-core/proxy/vless/outbound"
	_ "github.com/xtls/xray-core/proxy/vmess/inbound"
	_ "github.com/xtls/xray-core/proxy/vmess/outbound"
	_ "github.com/xtls/xray-core/proxy/wireguard"

	// Transports
	_ "github.com/xtls/xray-core/transport/internet/grpc"
	_ "github.com/xtls/xray-core/transport/internet/httpupgrade"
	_ "github.com/xtls/xray-core/transport/internet/kcp"
	_ "github.com/xtls/xray-core/transport/internet/reality"
	_ "github.com/xtls/xray-core/transport/internet/splithttp"
	_ "github.com/xtls/xray-core/transport/internet/tcp"
	_ "github.com/xtls/xray-core/transport/internet/tls"
	_ "github.com/xtls/xray-core/transport/internet/udp"
	_ "github.com/xtls/xray-core/transport/internet/websocket"

	// Transport headers
	_ "github.com/xtls/xray-core/transport/internet/headers/http"
	_ "github.com/xtls/xray-core/transport/internet/headers/noop"

	// JSON & TOML & YAML
	_ "github.com/xtls/xray-core/main/json"
	_ "github.com/xtls/xray-core/main/toml"
	_ "github.com/xtls/xray-core/main/yaml"

	// Load config from file or http(s)
	_ "github.com/xtls/xray-core/main/confloader/external"

	// Commands
	_ "github.com/xtls/xray-core/main/commands/all"
)
```

#### （2）为什么要它：Xray 的"注册式插件"机制

Xray 用 `common.RegisterConfig`（`infra/conf`）把"配置里的字符串"映射到"能构造该组件的 Go 类型"。例如配置写 `"protocol": "vless"`，只有在 `proxy/vless/outbound` 包被某个 `init()` 执行过、把它注册进表之后，加载器才知道怎么构造它。

**没注册 = 配置校验直接失败**（形如 `unknown protocol: vless`）。这就是 `import _` 的唯一作用：执行这些包的 `init()`。

因此 `distro/all` 本质上是**官方给命令行版 `xray` 准备的"全套插件清单"**——命令行版无法预知用户会写什么配置，只能把一切都编进去。

#### （3）我们的情况：会用到吗？

**会用到其中一部分，用不到全部。** 分三类：

| 类别 | 举例 | 需要 | 原因 |
|---|---|---|---|
| **必须注册**（缺了跑不起来） | `dispatcher`、`proxyman/inbound`、`proxyman/outbound`、`main/json` | 必需 | 没有它们连一个入站都建不起来 |
| **业务需要的** | `router`、`stats`、`policy`、`dns`(+`fakedns`)、`log`、`commander` 及四个 `command` 包、`observatory`、`tun`、`dokodemo`、`freedom`、`blackhole`、`vless/outbound`、`vmess/outbound`、`trojan`、`shadowsocks`、`socks`、`http`、`wireguard`、`reality`、`tls`、`tcp`、`udp`、`websocket`、`grpc`、`httpupgrade`、`splithttp`、`kcp`、`headers/*` | 必需 | 见 §3 能力矩阵 |
| **不需要** | `app/metrics`、`app/reverse`、`main/toml`、`main/yaml`、`main/confloader/external`、`main/commands/all`（整套 CLI）、`vless/inbound`、`vmess/inbound`（我们是客户端）、`proxy/loopback` | 可省 | 服务端/运维/其他配置格式/CLI 工具 |

#### （4）构建时会被打包进去吗？——取决于你怎么 import

Go 只把"被 import 到的包"编译进二进制。所以：

| 写法 | 结果 |
|---|---|
| `import _ ".../main/distro/all"` | **48 个包全进来**（本机实测 43.6 MB，未裁剪） |
| 自建 `internal/core/distro`，只 `import _` 第 2 类 | **只编进用到的部分**（目标 ≤ 30 MB） |
| 一个都不导 | **运行必然失败**：`unknown protocol: vless` |

**一句话结论：`distro/all` 会打包进去——但只在你 import 它的时候。** 它本身不神秘，就是个便利清单；我们应该用自己的裁剪清单替代它。

#### （5）我们的落地清单（`internal/core/distro/distro.go`）

```go
// Package distro registers exactly the Xray components a client needs.
// It replaces main/distro/all, which also pulls in server-side proxies,
// TOML/YAML loaders and the whole CLI command tree.
package distro

import (
	// 必需：核心功能
	_ "github.com/xtls/xray-core/app/dispatcher"
	_ "github.com/xtls/xray-core/app/proxyman/inbound"
	_ "github.com/xtls/xray-core/app/proxyman/outbound"
	_ "github.com/xtls/xray-core/main/json" // 我们只喂 JSON

	// 我们生成的配置用到的功能
	_ "github.com/xtls/xray-core/app/log"
	_ "github.com/xtls/xray-core/app/policy"
	_ "github.com/xtls/xray-core/app/router"
	_ "github.com/xtls/xray-core/app/stats"
	_ "github.com/xtls/xray-core/app/dns"
	_ "github.com/xtls/xray-core/app/dns/fakedns"
	_ "github.com/xtls/xray-core/app/observatory"

	// API：统计 / 路由 / 热切换 / 日志级别
	_ "github.com/xtls/xray-core/app/commander"
	_ "github.com/xtls/xray-core/app/log/command"
	_ "github.com/xtls/xray-core/app/proxyman/command"
	_ "github.com/xtls/xray-core/app/stats/command"
	_ "github.com/xtls/xray-core/app/observatory/command"
	_ "github.com/xtls/xray-core/app/router/command"

	// 上游注释要求的依赖环修复
	_ "github.com/xtls/xray-core/transport/internet/tagged/taggedimpl"

	// 出站协议（客户端只做出站，不注册 server 侧 inbound）
	_ "github.com/xtls/xray-core/proxy/freedom"
	_ "github.com/xtls/xray-core/proxy/blackhole"
	_ "github.com/xtls/xray-core/proxy/dns"
	_ "github.com/xtls/xray-core/proxy/vless/outbound"
	_ "github.com/xtls/xray-core/proxy/vmess/outbound"
	_ "github.com/xtls/xray-core/proxy/trojan"
	_ "github.com/xtls/xray-core/proxy/shadowsocks"
	_ "github.com/xtls/xray-core/proxy/socks"
	_ "github.com/xtls/xray-core/proxy/http"
	_ "github.com/xtls/xray-core/proxy/wireguard"
	// 需要时可加：hysteria、masque

	// 入站：只用 mixed(socks 包) / tun / dokodemo(API)
	_ "github.com/xtls/xray-core/proxy/dokodemo"
	_ "github.com/xtls/xray-core/proxy/tun"

	// 传输层
	_ "github.com/xtls/xray-core/transport/internet/tcp"
	_ "github.com/xtls/xray-core/transport/internet/udp"
	_ "github.com/xtls/xray-core/transport/internet/tls"
	_ "github.com/xtls/xray-core/transport/internet/reality"
	_ "github.com/xtls/xray-core/transport/internet/websocket"
	_ "github.com/xtls/xray-core/transport/internet/grpc"
	_ "github.com/xtls/xray-core/transport/internet/httpupgrade"
	_ "github.com/xtls/xray-core/transport/internet/splithttp" // XHTTP
	_ "github.com/xtls/xray-core/transport/internet/kcp"
	_ "github.com/xtls/xray-core/transport/internet/headers/http"
	_ "github.com/xtls/xray-core/transport/internet/headers/noop"
)
```

**M0 必须验证的两步**

1. 用该清单跑通 `LoadConfig` + `StartInstance`；漏注册会在这里立刻报错。
2. 用 `-trimpath -ldflags "-s -w"` 对比裁剪前后体积，确认生效。

**风险**：删多了会产生"某些节点能用、某些不能用"的隐蔽 bug。所以清单宁多勿少，并在 §11 用覆盖各协议的黄金配置做回归——**每次内核升级都必须重跑全部黄金配置**。

### 4.4.0 专题：窗口形态、自绘标题栏、系统托盘与后台运行

> 本节是本产品体验的地基，已在本机（Windows 11 + mygo v0.7.1 + CrychicUI）逐项实测通过。
> 四条要求：**不使用系统标题栏**、**采用自绘标题栏（Windows 为重点）**、**系统托盘**、**后台运行**。

#### （1）结论先行：用 `TitleBarHidden` + `HideWindowButtons`，而不是 `Frameless`

MyGO 提供两种"不要系统标题栏"的方式，**选错了会丢系统窗口能力**：

| 方案 | 配置 | 得到的 | 失去的 | 结论 |
|---|---|---|---|---|
| ❌ `Frameless: true` | 无标题栏、无窗口镶边 | 全自绘 | **Windows 上连窗口阴影都没了**，顶边不能缩放 | 不用 |
| ✅ **`TitleBarStyle: mygo.TitleBarHidden` + `HideWindowButtons: true`** | 隐藏系统标题栏与系统按钮，由视图全权绘制标题栏 | 全自绘标题栏 | 无——**保留窗口阴影、圆角、四边（含顶边）缩放** | **采用（默认）** |
| ⚪ `TitleBarStyle: TitleBarHidden`（不隐藏按钮） | 自绘标题文字，系统按钮悬浮其上 | 半自绘 | —— | 备选（想要系统原味按钮时） |

MyGO 源码对此写得很明确（`window.go`，`HideWindowButtons` 注释）：

> …which keeps the rest of it: the shadow, the rounded corners and the resizing edges, **the top one included, which a Frameless window lacks on Windows**. The page or the view draws its own controls, anywhere, and calls `Minimize`, `Maximize`, `Unmaximize` and `Close`; … `ui.Context.TitleBar` are then **zero**.

**这是 Windows 上"自绘标题栏但不显廉价"的关键**：用 `Frameless` 会得到一个没有阴影、顶边拖不动的窗；用 `TitleBarHidden + HideWindowButtons` 得到的是一个**和系统窗口一样能投影、能圆角、能四边缩放**、但标题栏完全由我们画的窗。

#### （2）默认配置

```go
win = mygo.NewWindow(mygo.WindowOptions{
    Title:             "vRay",
    Width:             960,
    Height:            640,
    MinWidth:          760,
    MinHeight:         520,
    TitleBarStyle:     mygo.TitleBarHidden, // 不要系统标题栏
    TitleBarHeight:    36,                  // 自绘标题栏高度（Windows 下系统按钮也按此高度，虽然我们隐藏了它们）
    HideWindowButtons: true,                // 系统按钮也隐藏 → 完全自绘
    Content:           ui.View(root.View),
})
```

**实测输出**：`WINDOW_OK` —— 窗口正常创建。

**注意**：一旦 `HideWindowButtons: true`，`c.TitleBar()` 返回全零（MyGO 明文说明）。所以**不能再依赖 `c.TitleBar()` 留白**，最小化/最大化/关闭必须自己画、自己调。这正是"完全自绘"的含义。

#### （3）自绘标题栏：三平台各画成什么样

标题栏组件放在 `internal/ui/titlebar.go`，用 CrychicUI 的按钮与图标，按平台渲染**不同的按钮布局**（这是体现原生观感的关键）：

```
Windows / Linux（按钮在右，Windows 11 风格）：
┌──────────────────────────────────────────────────────────────────┐
│ ▣ vRay                                          ─   □   ✕        │ 36px
├──────────────────────────────────────────────────────────────────┤
   拖拽区=整条（除按钮）        ─ 最小化   □ 最大化/还原   ✕ 关闭
                               悬停：44×36 色块，关闭悬停变红

macOS（红绿灯在左）：
┌──────────────────────────────────────────────────────────────────┐
│ ●●●   vRay                                                       │ 36px
├──────────────────────────────────────────────────────────────────┤
   红黄绿三圆点自绘（12px，间距 8px），禁用时置灰
```

**标题栏内容约定（重要）**：标题栏**只放品牌标识与窗口按钮**。

- **不显示速率**：速率是 1 秒刷新一次的高频数据，放在窗口顶部会让标题栏持续重绘，也分散注意力。速率只在**首页连接卡**（§8.3）与**托盘**（§8.12）呈现。
- **不显示连接状态**：状态属于页面内容（首页大卡片里已有完整的 `● 已连接 · 用时 · 速率`），标题栏重复显示没有增益。窗口标题文字用 `win.SetTitle()` 维护（仅用于任务栏/切换器/辅助技术识别，界面上不渲染系统标题栏，所以用户看不到它）。
- 若将来需要"最小化到托盘时也能一眼看到状态"，用**托盘图标颜色 + `Tray.SetTitle`** 表达，而不是塞回标题栏。

**为什么自绘（相比系统标题栏的收益）**：
- 标题栏与内容同底色、无分割线，整窗一体化——这是系统标题栏做不到的；
- 按钮做成 Windows 11 的 44×36 悬停块、关闭按钮悬停红底；
- 避免 Windows 系统标题栏在高 DPI 下的字体与配色割裂。

**标题栏不承担状态显示，因此它天然是"低频重绘"区域**：只有窗口尺寸变化、主题切换、最大化切换时才会重画。
- 按钮做成 Windows 11 的 44×36 悬停块，关闭按钮悬停红底；
- 双击标题栏最大化、拖动移动、右击弹出系统菜单（`ShowWindowMenu` 若可用，否则自绘菜单）。

**实现要点**（全部用 MyGO 原生能力，不碰 Win32）：

```go
// 标题栏：只放品牌 + 窗口按钮，不含状态与速率（低频重绘）
func (r *Root) titlebar(c *ui.Context) {
    t := c.Theme()
    ui.Row(c).Height(36).FillWidth().
        Padding(0, t.Space(2)).
        AlignItems(ui.Center).
        DragWindow().             // 整条可拖动；双击最大化由系统处理
        Background(t.Background). // 与内容同色 → 整窗一体化
        Children(func() {
            if runtime.GOOS == "darwin" {
                r.trafficLights(c) // 左侧红黄绿，自绘
            }
            ui.Icon(c, icon.Must("shield")).Size(16, 16)
            ui.Text(c, " vRay").Bold()
            ui.Spacer(c) // 中间留空：不放状态、不放速率
            if runtime.GOOS != "darwin" {
                r.windowButtons(c) // 右侧 ─ □ ✕
            }
        })
}

// 状态变化时只更新窗口标题文字，供任务栏/切换器/辅助技术识别；
// 由于系统标题栏不可见，用户不会在界面上看到它。
func (r *Root) onStateChanged(s app.State) {
    r.win.SetTitle("vRay — " + s.ShortStatus()) // 例如 "vRay — 已连接"
}


func (r *Root) windowButtons(c *ui.Context) {
    if button.Ghost(c, "─").Clicked() { r.win.Minimize() }
    label := "□"
    if r.win.Maximized() { label = "❐" }
    if button.Ghost(c, label).Clicked() { r.win.ToggleMaximize() }
    if button.Ghost(c, "✕").Clicked() { r.win.Close() } // 走 §4.4.0(5) 的关闭流程
}
```

窗口相关的 MyGO 方法：`Minimize()`、`Maximize()`、`Unmaximize()`、`ToggleMaximize()`、`Close()`、`SetTitle()`、`Maximized()`（按 v0.7.1 实际存在的方法为准，M0 时核对一次）。

#### （4）系统托盘：用 `mygo.NewTray`，不是 CrychicUI 的组件

**必须澄清**：CrychicUI 的 `desktop.TrayMenu` 只是在窗口里画一个带菜单的按钮，**不创建系统托盘图标**、不调任何 OS API。真托盘只能用 MyGO：

```go
tray, err := mygo.NewTray(mygo.TrayOptions{
    Icon:           trayIcon,
    IconIsTemplate: runtime.GOOS == "darwin", // macOS 用黑/透明模板图
    ToolTip:        "vRay",
    Menu: mygo.NewMenu([]*mygo.MenuItem{
        {Label: "打开主窗口", Click: openMain},
        {Label: "连接 / 断开", Click: toggle},
        mygo.Separator(),
        {Label: "切换节点", Submenu: nodeMenu()},
        mygo.Separator(),
        {Role: mygo.RoleQuit},
    }),
})
tray.SetTitle("2.4 MB/s") // 仅 macOS 显示在图标旁
```

**实测输出**：`TRAY_OK`。

托盘规约：菜单项状态**在下次打开时才刷新**（动态项在重建菜单时取值）；**高频速率只走 `SetTitle`**，不要为刷新数字重建菜单；速率用 figure space（`\u2007`）对齐；macOS 用模板图标，Windows/Linux 用彩色图标并 `Tray.Dark()` 适配。

#### （5）后台运行：关窗即隐藏，托盘保活

MyGO 规则：最后一个窗口关闭时应用退出。所以"关闭 = 收进托盘"必须**拦截并隐藏**：

```go
var quitting bool // 主线程变量

mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })

win.OnClose(func(e *mygo.CloseEvent) {
    if quitting {
        return // 真退出，走 §7.3 断开与还原
    }
    e.PreventDefault()
    win.Hide()
})
```

**实测输出**：

```
WINDOW_OK
TRAY_OK
HIDDEN
ALIVE_AFTER_HIDE      ← 隐藏后进程仍存活，连接与统计采样不中断
```

配套设置：「关闭窗口时隐藏到托盘」（默认开）、「开机自动启动」+「启动后最小化到托盘」（`App.SetOpenAtLogin` / `WasOpenedAtLogin()` → 创建 `Hidden: true` 窗口）。macOS 若要"纯菜单栏应用"可 `SetActivationPolicy(Accessory)`，v1.0 **不做**（保留 Dock 图标更符合预期）。

#### （6）退出路径必须唯一且完整

| 触发 | 处理 |
|---|---|
| 托盘「退出」 | `quitting = true` → `mygo.App.Quit()` |
| 自绘标题栏（若有菜单）/ 应用菜单退出 | 同上 |
| 系统关机 / 注销 / 更新安装前 | `App.OnBeforeQuit` 内同步还原（带 3 s 上限） |

**禁止**在 `OnClose` 里直接 `os.Exit`——会跳过副作用还原，留下错误的系统代理/路由。

#### （7）已知取舍与风险

| 项 | 说明 | 对策 |
|---|---|---|
| 失去系统窗口菜单 | 自绘后，右击标题栏的"还原/移动/大小"系统菜单不再自动出现 | 自绘右键菜单，或调用 MyGO 若提供的等价能力；M0 核对 |
| 失去系统吸附提示（Snap Layouts） | 系统按钮没了，最大化按钮的悬停布局菜单不会出现 | 双击标题栏最大化仍可用；Windows 上可用 `Win+方向键`；在折叠菜单里提供"最大化" |
| Linux 按钮位置与桌面设置不一致 | GTK 的按钮布局（左/右、显示哪些）由桌面决定，我们自绘会忽略它 | 读取 `gsettings org.gnome.desktop.wm.preferences button-layout`（GNOME）尽力适配；不可读则用右侧默认布局 |
| 顶边缩放区域被标题栏覆盖 | `TitleBarHidden` 保留顶边缩放，但标题栏控件会占用该区域 | 标题栏内不要放可点击元素贴到最上边；缩放由系统在边框处理（实测可缩放） |
| 高 DPI / 缩放下按钮尺寸 | 自绘按钮需按 DIP 渲染 | 用 `t.Space()`/`t.Rem()`，不用像素常量 |

### 4.4 关于 `mygo.json` 与 `mygo.config.ts`

MyGO 规定项目二者只能有一。**本项目是纯原生 UI、无前端**，因此使用 `mygo.json`——它不需要 JavaScript 运行时就能读取，也不需要 Bun/Node。

```json
{
  "name": "vRay",
  "slug": "vray",
  "identifier": "dev.sbgayhub.vray",
  "version": "1.0.0",
  "copyright": "© 2026 Example Inc.",
  "resources": ["THIRD_PARTY_NOTICES.md"],
  "urlSchemes": ["vray"],
  "fileAssociations": [
    { "ext": ["json", "txt", "yaml"], "name": "vRay 配置/订阅", "mimeType": "application/x-vray-config" }
  ],
  "i18n": { "dir": "locales", "source": "zh-Hans" },
  "updates": { "publicKey": "…", "github": "sbgayhub/vray", "deltas": 3 },
  "macos": {
    "signingIdentity": "Developer ID Application: Example Inc. (TEAMID)",
    "notarize": { "keychainProfile": "notary" }
  },
  "windows": { "certificate": "certs/vray.pfx" },
  "linux": { "maintainer": "Example Inc. <dev@example.com>", "categories": ["Network", "Utility"], "webview": false }
}
```

**要点**

- `linux.webview: false`：声明不显示网页 → Debian 包只依赖 GTK，**不依赖 WebKitGTK**，`install.sh` 与 `mygo doctor` 也不检查它。这直接减小了 Linux 用户的安装门槛。
- `resources/` 里不再放 `xray` 二进制（内核已编译进主程序），只放 Wintun 的 `wintun.dll` 与 helper。
- 架构相关资源目录（`windows-amd64/`）照常使用，MyGO 会按目标平台合并与签名。
- 无 `devUrl`/`devCommand`/`frontendDist`/`bindings`：`mygo dev` 直接编译并运行原生 UI，改 `.go` 文件即重建重启。
### 5.1 `internal/suburl` —— 分享链接与订阅解析

**职责**：把字符串变成 `Profile`（结构化节点），并把 `Profile` 变回链接（导出/二维码）。

```go
type Profile struct {
    ID       string            // ULID
    Name     string
    Protocol Protocol          // vless|vmess|trojan|ss|ss2022|hysteria2|socks|http|wireguard
    Address  string            // host 或 IP
    Port     uint16
    UUID     string
    Password string            // 存 Secrets，DB 只存引用
    Flow     string            // xtls-rprx-vision
    Transport Transport        // network + 路径/服务名/host
    Security  Security         // none|tls|reality + sni/fp/alpn/pbk/sid/spx/allowInsecure
    Mux      *Mux
    Raw      json.RawMessage   // 完整 outbound JSON（高级用户直接编辑）
    SourceID string            // 来自哪个订阅
}
```

**功能说明**

| 输入 | 解析策略 |
|---|---|
| `vless://` | 按 query 表映射到 §3.3；`type` 缺省 `tcp`；`security=reality` 时强制要求 `pbk`，缺失则报错并高亮字段 |
| `vmess://` | base64(JSON) → `v2rayN` 兼容字段（`add/port/id/aid/scy/net/type/host/path/tls/sni/alpn/fp`） |
| `trojan://` | userinfo=password，query 映射 TLS 参数 |
| `ss://` | 两种形态：`base64(method:pass)@host:port` 与 SIP002 的 `plugin=`；SS-2022 识别 `2022-blake3-*` method |
| `hysteria2://` | `auth`/`password`，`sni`、`insecure`；映射到 `proxy/hysteria` 客户端配置 |
| 订阅正文 | 若整段是 base64 → 解码；按行切分，逐行 `suburl`；兼容 `#备注`、`?remark=` |
| `subscription-userinfo` 头 | `upload;download;total;expire` 解析为流量/到期信息 |
| Clash/YAML 列表 | v1.1 支持；仅取 `proxies` 支持的协议子集，其余标记 "不支持" |

**错误契约**：解析返回 `[]Diagnostic{{Line, Field, Message}}`，前端逐条展示，**不整体失败**（批量导入时好的导入、坏的列出）。

**测试**：`testdata/*.txt` 黄金文件，输入→`Profile` JSON 快照比对。

### 5.2 `internal/store` —— 持久化

**存储后端的修正（2026-10-27）**

原设计用 SQLite，实测后改为 **JSON 单文件**，理由：

| 方案 | 问题 |
|---|---|
| mygo `plugins/sqlite` | 通过 purego 加载 C 库，需随包分发 sqlite 动态库 |
| `mattn/go-sqlite3` | 需 cgo，违反 `CGO_ENABLED=0` |
| `modernc.org/sqlite` | 纯 Go 但 +4 MB |
| **`encoding/json` 单文件（采用）** | 零依赖、零体积；目标用户节点数 < 500，全量入内存足够 |

`internal/store` 以**接口**暴露（`Store`），实现可替换，v1.1 若有查询需求再换 SQLite。下面的表结构保留为**逻辑模型**（JSON 里的等价结构）。

**逻辑模型**（JSON 落盘时一一对应）

```sql
CREATE TABLE schema_meta (key TEXT PRIMARY KEY, value TEXT);           -- schemaVersion
CREATE TABLE profiles (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, protocol TEXT NOT NULL,
  address TEXT NOT NULL, port INTEGER NOT NULL,
  group_id TEXT, source_id TEXT, raw_outbound TEXT NOT NULL,
  secret_ref TEXT,              -- 指向 Secrets 的 key
  sort INTEGER DEFAULT 0, favorite INTEGER DEFAULT 0,
  updated_at INTEGER NOT NULL
);
CREATE TABLE groups   (id TEXT PRIMARY KEY, name TEXT, kind TEXT);      -- manual|subscription|auto
CREATE TABLE sources (                                                  -- 订阅
  id TEXT PRIMARY KEY, url TEXT NOT NULL, name TEXT, enabled INTEGER,
  user_agent TEXT, interval_minutes INTEGER DEFAULT 720,
  upload INTEGER DEFAULT 0, download INTEGER DEFAULT 0, total INTEGER DEFAULT 0,
  expire_at INTEGER, last_fetch_at INTEGER, last_error TEXT
);
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT);               -- JSON
CREATE TABLE probe_results (profile_id TEXT, delay_ms INTEGER, loss REAL,
  jitter_ms INTEGER, ok INTEGER, at INTEGER, PRIMARY KEY (profile_id, at));
CREATE TABLE logs_meta (...);                                          -- 仅索引最近会话，正文落文件
```

- **迁移**：`internal/store/migrations/000X_*.sql`，启动时按 `schemaVersion` 顺序执行，失败则回滚并备份原库到 `PathUserData/backup/`。
- **凭据**：`secret_ref` 形如 `profile/<id>/password`；实际值在 `Secrets`。写入失败（无钥匙串，如极简 Linux）→ 降级为 AES-GCM 加密的 `secrets.enc`，密钥由用户口令派生（Argon2id）或随机并存入 `Secrets`（若可用）。

### 5.3 `internal/core/configgen` —— 配置生成器（最核心）

见 §6.2 的完整说明与示例。

### 5.4 `internal/core/engine` —— 内核实例管理（进程内）

**职责**：唯一有权创建/关闭 `xray.Instance` 的组件。对外 `Start(ctx, cfgBytes) / Stop(ctx) / Stats() / State()`。

```go
type Engine struct {
    mu       sync.Mutex
    inst     *xray.Instance    // nil 表示未运行
    api      apiclient.Client  // 进程内 bufconn 客户端
    logbuf   *ring.Buffer      // 2000 行，供日志页读取
    effects  *effects.Journal  // §6.4.2
}

type EngineState struct {
    Phase   Phase      // Idle|Preflight|Starting|Running|Stopping|Failed
    Since   time.Time
    Problem *Problem   // 仅 Failed 时非空
}
```

**启动序列（全部在本进程内，无 fork/exec）**

```go
// 1) 校验（等价于 xray -test，但无需子进程）
if _, err := core.LoadConfig("json", bytes.NewReader(cfg)); err != nil { return err }

// 2) 创建并启动
inst, err := core.StartInstance("json", cfg)   // 内部 = LoadConfig + New + Start
if err != nil { return err }

// 3) 建立进程内 API 客户端（bufconn，不走 TCP 回环）
// 4) 等首个 stats 应答作为"就绪"判据

// 5) 写入系统副作用（代理/路由/DNS）—— 必须在就绪之后
```

**关键设计**

| 决策 | 说明 | 理由 |
|---|---|---|
| 用 `core.LoadConfig` 单独做预检 | 启动前先校验，避免半启动状态 | 实测可在进程内跑通，等价 `xray -test` |
| 就绪判定 = 首次 `StatsService` 调用成功 | 不匹配日志文本 | 文本随版本变化；API 通才是真的起来了 |
| 配置直接传 `[]byte`，不落盘 | 无临时文件 | 避免 UUID/密码留痕 |
| 副作用（代理/路由/DNS）在**内核就绪之后**才写入 | 避免内核起不来却已改了系统网络 | 保证"失败不破坏用户网络" |
| 停止顺序：先还原副作用 → 再 `inst.Close()` | 还原期间内核仍可转发流量 | 断开最后一刻仍有网络 |
| **不用** `os.Exit`、不用 `signal.Notify` | 进程生命周期归 MyGO 的 `App.Run` | 避免与框架事件循环冲突 |

**并发约定**：`Start/Stop` 内部 `sync.Mutex` 串行化且幂等（实测 `Close()` 重复调用不 panic）；日志通过 xray 的 handler 注册到我们的 `ring.Buffer`，**不读管道**。

**与旧方案的取舍（已验证）**：`Instance.Close()` 之后同一进程内**可以**再次 `StartInstance`——2026-10-27 实测 3 轮 Start/Close 全部成功，端口每轮释放，goroutine 5 → 3，无泄漏。因此"切节点/换模式"直接走 `Engine.Stop()` → `Engine.Start(新配置)`，不需重建进程。证据见 [notes/s1-baseline.md](./notes/s1-baseline.md)。

### 5.5 `internal/core/apiclient` —— 进程内 API 客户端

```go
type Client interface {
    GetStats(ctx context.Context, pattern string, reset bool) ([]Stat, error)
    GetSysStats(ctx context.Context) (SysStats, error)
    AddOutbound(ctx context.Context, tag string, cfg *OutboundHandlerConfig) error
    AlterOutbound(ctx context.Context, tag string, op *serial.TypedMessage) error
    RemoveOutbound(ctx context.Context, tag string) error
    ListOutbounds(ctx context.Context) ([]string, error)
    BalancerInfo(ctx context.Context, tag string) (BalancerInfo, error)
    OverrideBalancerTarget(ctx context.Context, balancer, target string) error
    RestartLogger(ctx context.Context, level string) error
    GetObservation(ctx context.Context) ([]OutboundStatus, error)
}
```

**要点**

- **传输**：优先 `bufconn`（`google.golang.org/grpc/test/bufconn`）——这是一条纯内存连接，不占端口、不暴露到网络（相比旧版回环明文有实质安全收益）。若 xray 的 `commander` 只支持真实监听，则退化为回环随机端口 + 本地 TLS。
- 每次调用 2 s 超时；连续 3 次失败 → `EngineState` 标记 `Degraded` 并在首页显示黄条。
- 客户端与 `Instance` 同生命周期：`Stop` 时一并关闭。

### 5.6 `internal/core/prober` —— 测速与质量评分

**两种测速**

| 类型 | 实现 | 输出 |
|---|---|---|
| 握手延迟（单节点真实连接） | 进程内**临时实例**：只含该节点 + 本地 socks + 直连 DNS，按 `probeURL` 发一次 `GET`（204 目标），取 TTFB | `delay_ms` |
| 真实带宽（可选，用户触发） | 同上，下载固定 5 MB 或 10 秒 | `mbps` |

批量测速：为每个节点 `AddOutbound(tag=probe:<id>)` 复用**当前运行中**的内核；若未连接则退回"临时实例"路径。

> ⚠️ 进程内临时实例比子进程便宜（无 fork 开销），但**并发受 CPU 与端口限制**：实测 `StartInstance` 完整启动约需数十毫秒。因此 v1.0 并发上限定为 **4**，若 50 节点超 20 s 则把目标放宽到 30 s（见规划 R8）。

**质量评分**（0–100，展示为颜色徽章 + 文字，不只靠颜色）：

```
score = 100
      - clamp(delay/rttCap, 0, 1) * 55
      - loss * 30                      // 最近 N 次探测失败率
      - jitter/rttCap * 15
score = max(0, score)
```

### 5.6 `internal/core/prober` —— 测速与质量评分

**两种测速**

| 类型 | 实现 | 输出 |
|---|---|---|
| 握手延迟（单节点真实连接） | 临时起实例 `xray run` 只含该节点 + 本地 socks 入站 + `freedom` 之外的 DNS 直连，然后按 `probeURL` 发一次 HEAD/GET（204 URL），取 TTFB | `delay_ms` |
| 真实带宽（可选，用户触发） | 同上下载固定 5 MB 或 10 秒，计算速率 | `mbps` |

批量测速时**不启动 N 个进程**，而是复用已运行内核：为每个节点添加**临时 outbound**（`AddOutbound`，tag=`probe:<id>`），用 `stats` + 一次带 `sockopt.dialerProxy` 的测试规则或临时 `loopback` 入站发起请求。若上游不支持定向测试入站，则回退为"一次性实例 + 进程池（并发 4）"，见风险 R8。

**质量评分**（0–100，展示为彩色徽章）：

```
score = 100
      - clamp(delay/rttCap, 0, 1) * 55
      - loss * 30                      // 最近 N 次探测失败率
      - jitter/rttCap * 15
score = max(0, score)
```

`rttCap = 600ms`（可配置）。徽章档位：≥80 绿、60–79 黄、40–59 橙、<40 红。

### 5.7 `internal/core/routesvc` —— 规则模板与编译

**预设模板**（内置，版本化 JSON）

| 模板 | 规则顺序（`app/router`） |
|---|---|
| `bypass-lan` | `geoip:private` → direct；`domain:localhost` → direct |
| `block-ads` | `geosite:category-ads-all` → blackhole |
| `cn-direct` | `geoip:cn` / `geosite:cn` → direct（其余走代理） |
| `proxy-only` | 全部 → proxy（blackhole 私网除外） |
| `custom` | 用户规则优先，其后追加模板 |

**规则数据模型（前端可编辑）**

```json
{
  "id": "rule-1",
  "name": "公司内网直连",
  "enabled": true,
  "match": {
    "domains": ["corp.example.com", "domain:internal.local"],
    "ips": ["10.0.0.0/8", "geoip:private"],
    "ports": "80,443,8000-8100",
    "process": ["chrome.exe", "/Applications/WeChat.app"],
    "networks": ["tcp", "udp"]
  },
  "action": { "outbound": "direct" }
}
```

编译到 Xray：`domains → routers.rules[].domain[]{type,custom|geosite}`，`ips → ip[]`，`ports → portList`，`process → process[]`（仅在支持的平台生效），`action.outbound → outboundTag`。
**诊断**：编译时检查端口串语法、CIDR 合法性、占位 outbound 是否存在，错误回传前端行号。

### 5.8 `internal/core/dnssvc` —— DNS 方案

| 方案 | 生成配置 | 适用 |
|---|---|---|
| `system` | 不配置 Xray `dns`，交给系统解析器（TUN 模式下需自行接管，见 §6.4.3） | 默认（系统代理模式） |
| `doh` | `dns.servers = [{address:"https://1.1.1.1/dns-query", domains:[]}]` + `dns` 出站 + `routing` 把 53 端口导入 `dns` 出站 | 防污染首选 |
| `dot` | `tls://dns.example:853` | 同上 |
| `local-first` | 双上游：`localhost` 处理 `geosite:cn`，其余走 DoH | 兼顾国内速度 |
| `fakedns` | `app/dns/fakedns` 池 + `sniffing.destOverride=["fakedns"]` | 降低 DNS 往返（默认关闭，高级） |

> 必须避免上游文档指出的 DNS 回环：`dns` 上游若用域名 + `localhost` 引导，会 `resolved → TUN → DNS outbound → 系统解析 → resolved` 死循环。我们生成的配置**一律使用 IP 形式的 DoH/DoT 端点**（如 `https://1.1.1.1/dns-query`），并在 §11 的用例里断言启动成功。

### 5.9 `internal/app` + `internal/ui` —— 状态模型与视图契约（替代 IPC）

原生 UI 没有 IPC，**"契约"变成两层**：一层是跨线程的状态结构，一层是视图如何读它、如何触发行为。

#### 5.9.1 状态快照（跨线程唯一共享物）

```go
// internal/app/state.go
type State struct {
    mu      sync.RWMutex
    version uint64          // 每次变更 ++，视图据此判断是否需要重建

    Phase    Phase          // Idle|Connecting|Connected|Reconnecting|Degraded|Failed
    Since    time.Time
    Mode     Mode           // SystemProxy|TUN|Direct
    ActiveID string
    Traffic  Traffic        // 上下行速率 + 累计
    Tun      *TunState      // 网卡名、路由是否已装、DNS 是否接管
    Core     CoreState      // 版本、重启次数、RSS
    Problem  *Problem       // {Code, Message, Hint, Detail}

    Profiles []ProfileView  // 已排序/已筛选的副本
    Sources  []SourceView
    Rules    RuleSet
    Settings Settings
    Probe    ProbeState     // 进行中/完成 + 每节点结果
    Logs     []LogLine      // 环形窗口的最后 N 行
}

func (s *State) Snapshot() State   // 复制（浅拷贝切片头 + 版本号）

// 变更通知：主线程回调，用于触发重绘
func (s *State) OnChange(fn func())
```

**规则**：写入一律在业务 goroutine 持写锁完成；视图每帧 `Snapshot()` 拿一份，**只在 `version` 变化时重建控件树**，否则复用上一帧的元素（`ui` 的元素是显式持久化的，见 5.9.2）。

#### 5.9.2 视图契约（`ui` 包的调用形态）

MyGO 原生 UI 的视图是"状态 → 组件的函数"，每帧被调用；组件通过返回的句柄（handle）询问"这一帧发生了什么"：

```go
// internal/ui/root.go
func (r *Root) View(c *ui.Context) {
    st := r.svc.State().Snapshot()

    ui.Row(c).Fill().Children(func() {
        r.sidebar(c, st)          // 侧边栏
        ui.Divider(c, ui.Vertical)
        ui.Scroll(c).Fill().Children(func() {
            switch r.page {
            case PageHome:     r.home(c, st)
            case PageNodes:    r.nodes(c, st)
            case PageSources:  r.sources(c, st)
            case PageRules:    r.rules(c, st)
            case PageSettings: r.settings(c, st)
            case PageLogs:     r.logs(c, st)
            }
        })
    })
}

// 交互即"问句柄"
func (r *Root) home(c *ui.Context, st app.State) {
    if ui.PrimaryButton(c, labelFor(st.Phase)).Clicked() {
        r.svc.ToggleConnection()      // 内部起 goroutine，立即返回
    }
    if v := ui.Segmented(c, &r.modeIdx, "系统代理", "TUN", "直连").Changed(); v != nil {
        r.svc.SetMode(modeFromIndex(*v))
    }
}
```

**必须遵守的三条**

1. **视图内禁止任何 IO / 阻塞调用**。`Clicked()` 只做"投递意图"，真正的连接在 `app` 的 goroutine 里做。
2. **禁止在视图里分配大对象**（每帧执行）。列表用 `ui.List` 的虚拟化，行高固定；数据集用 `State` 里的切片，不重复 copy。
3. **不手动轮询刷新**。`State.OnChange` → `c.Invalidate()`（或对应窗口的失效调用），由框架决定何时重绘；有动画的用 `ui.Motion`/`Timeline`。

#### 5.9.3 业务方法（视图可调用的全部意图）

```go
// internal/app/service.go
func (s *Service) ToggleConnection()                       // 连接/断开
func (s *Service) Connect(profileID string, mode Mode)
func (s *Service) Disconnect()
func (s *Service) SetMode(m Mode)
func (s *Service) SetActiveProfile(id string)

func (s *Service) ImportText(text string)                  // 链接/订阅/多行，异步
func (s *Service) ImportFromClipboard()
func (s *Service) ImportFile(path string)
func (s *Service) DeleteProfiles(ids []string)
func (s *Service) RenameProfile(id, name string)
func (s *Service) SaveProfile(p ProfileEdit) ([]Diagnostic, error)

func (s *Service) AddSource(url, name string)
func (s *Service) RefreshSource(id string)                  // 异步
func (s *Service) RemoveSource(id string)

func (s *Service) StartProbe(ids []string, opts ProbeOptions)
func (s *Service) CancelProbe()

func (s *Service) SaveRules(rs RuleSet) ([]Diagnostic, error)  // 已连接则热生效
func (s *Service) SaveSettings(set Settings) ([]Diagnostic, error)

func (s *Service) ExportDiagnostics() (string, error)      // 返回 zip 路径
```

**全部方法必须可从任意 goroutine 调用**（MyGO 文档：其每个函数都可从任意 goroutine 安全调用）；方法内部自己起 goroutine 并立刻返回，进度通过 `State` 版本号体现。

#### 5.9.4 与之配套的 UI 可测性

`ui.NewTester` 可在**不开窗口**的情况下构建视图、点击、输入、断言：

```go
func TestHomeShowsConnected(t *testing.T) {
    svc := app.NewFakeService()          // 注入内存版 store 与假 Engine
    svc.State().SetPhase(app.Connected)
    root := ui.NewRoot(svc)
    tr := ui.NewTester(root.View)
    tr.Build()
    tr.Find(ui.ByText("断开连接")).Click()
    if got := svc.Calls(); got[len(got)-1] != "ToggleConnection" {
        t.Fatalf("期望触发 ToggleConnection，实际 %v", got)
    }
}
```

这是把"界面逻辑"纳入常规 `go test` 的关键，也是不再需要前端 E2E 框架的原因。

### 5.10 `internal/shell` —— MyGO 适配层

| 能力 | API | 用途 |
|---|---|---|
| 主窗口（自绘标题栏，默认） | `mygo.NewWindow(mygo.WindowOptions{TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 36, HideWindowButtons: true, Content: ui.View(root.View), Width: 960, Height: 640})` | 不使用系统标题栏；保留阴影/圆角/四边缩放 |
| 窗口按钮 | `win.Minimize()` / `Maximize()` / `Unmaximize()` / `ToggleMaximize()` / `Close()` | 自绘 `─ □ ✕` 调用；关闭走 §4.4.0(5) 拦截流程 |
| 托盘 | `mygo.NewTray` + `mygo.NewMenu` | 状态/速率/快速连接/退出；`IconIsTemplate`（macOS）、`Tray.SetTitle`（`\u2007` 对齐） |
| 通知 | `mygo.NewNotification` | 连接失败、订阅更新失败、内核异常 |
| 开机自启 | `App.SetOpenAtLogin` / `WasOpenedAtLogin` | 登录后静默启动到托盘（`Hidden: true`） |
| 深链接 | `urlSchemes` + `App.OnOpenURL` | `vray://import?url=…` |
| 文件关联 | `fileAssociations` + `App.OnOpenFile` | 双击 `.json`/订阅导入 |
| 网络状态 | `Network.OnChanged` | 断网 → 暂停探测；恢复 → 提示重连 |
| 休眠 | `Power.OnSuspend/OnResume` | 恢复后重建 TUN/路由 |
| 凭据 | `Secrets` | 订阅 URL、节点密码 |
| 全局快捷键 | 全局快捷键 API | `⌘/Ctrl+Shift+V` 显示主窗口 |
| 主题 | `Theme.IsDark` / 强调色 / 对比度 | 深色与高对比度适配 |

> **关键（已实测）**：MyGO 的托盘不会让 App 保活，应用在最后一个窗口关闭时退出。所以"关闭即收进托盘"必须**拦截关闭并隐藏**（`OnClose` → `PreventDefault` + `Hide`），真退出只走托盘菜单的 `RoleQuit`。完整代码与实测输出见 §4.4.0（3）。

**`shell` 与 CrychicUI 的边界**：`shell` 只包 MyGO（系统能力），**不碰任何 CrychicUI 组件**；CrychicUI 的用法集中在 `internal/ui`。这条约束让"换 UI 库"不会波及系统集成代码。

---

## 6. Xray 集成设计

### 6.1 生成配置的整体形状

```jsonc
{
  "log": { "loglevel": "warning" },
  "api":    { "tag": "api", "services": ["HandlerService","LoggerService","StatsService","RoutingService","ObservatoryService"] },
  "stats":  {},
  "policy": { "levels": { "0": { "statsUserUplink": true, "statsUserDownlink": true } },
              "system": { "statsInboundUplink": true, "statsInboundDownlink": true,
                          "statsOutboundUplink": true, "statsOutboundDownlink": true } },
  "inbounds": [ /* §3.1 */ ],
  "outbounds": [ /* 每个节点一个 + freedom + blackhole + dns */ ],
  "routing":  { "domainStrategy": "AsIs", "rules": [ /* §5.7 */ ], "balancers": [ ] },
  "dns":      { /* §5.8 */ },
  "observatory": { "subjectSelector": ["proxy"], "probeUrl": "https://www.gstatic.com/generate_204", "probeInterval": "30s", "enableConcurrency": true }
}
```

**tag 命名规范**（贯穿全部模块，禁止随意命名）

| tag | 含义 |
|---|---|
| `api` | API 入口 |
| `in-socks` / `in-tun` / `in-lan` | 入站 |
| `proxy` | 当前生效节点 outbound（`Snapshot.ActiveID` 对应） |
| `node:<profileID>` | 预置的其它节点（供 `AddOutbound` 变化或 balancer 选择） |
| `direct` | `freedom` |
| `block` | `blackhole` |
| `dns` | `dns` 出站 |
| `balancer:auto` | 自动选优 balancer |

### 6.2 ConfigGen 管线

```mermaid
flowchart LR
    A["Settings + RuleSet + Profile"] --> B["normalize<br/>补默认值/校验端口"]
    B --> C["buildOutbound（节点 → outbound JSON）"]
    C --> D["buildInbound（模式 → socks/tun）"]
    D --> E["buildRouting（模板+自定义 → rules）"]
    E --> F["buildDNS"]
    F --> G["buildObservability（stats/api/log）"]
    G --> H["assemble &<br/>assert tag Ψһ"]
    H --> I["core.LoadConfig 预检（进程内）"]
    I -->|ok| J["交给 Engine.Start"]
    I -->|fail| K["Problem{Code:SELFTEST_FAILED, Detail:stderr}"]
```

**函数签名（纯函数，便于测试）**

```go
type Input struct {
    Profile   Profile
    Settings  Settings
    Rules     RuleSet
    Mode      Mode
    Secrets   SecretReader   // 接口，测试用 fake
    Paths     Paths          // logs/temp/api
    Runtime   RuntimeEnv     // 平台、TUN 名称候选、是否需要 helper 建 fd
}
func Build(in Input) ([]byte, []Diagnostic, error)
```

### 6.3 两种模式生成的差异

| 片段 | 系统代理模式 | TUN 模式 |
|---|---|---|
| `inbounds` | `mixed` @ `127.0.0.1:<port>`（默认 2080，随机回落 20000–30000） | `tun`（`name`=`utunN`/`vraytun`、`mtu`=1500、`autoSystemRoutingTable`、`autoOutboundsInterface`） |
| 系统设置 | 写系统 HTTP/SOCKS 代理（§6.4.2） | 安装路由 + 接管 DNS（§6.4.3） |
| 权限 | 无 | macOS/Linux 需 helper |
| `sniffing` | 开（`destOverride: ["http","tls","quic"]`） | 同左 |
| 额外规则 | 无 | 追加 `in-tun` 的 DNS 拦截规则（`port 53 → dns`） |

**端口冲突处理**：从首选端口开始 `net.Listen("tcp", "127.0.0.1:p")` 试占（随即释放，接受极小竞态），失败则 +1 重试到 100 次；最终值写入 `State` 并驱动重绘。

### 6.4 系统集成

#### 6.4.1 系统代理设置

| 平台 | 写入方式 | 还原 |
|---|---|---|
| macOS | `networksetup -setwebproxy/-setsecurewebproxy/-setsocksfirewallproxy <service> 127.0.0.1 <port>`，先 `-listallnetworkservices` 取全部活动服务 | 记录原值（`-getwebproxy` 等）到 `PathUserData/proxy-backup.json`，退出时逐条恢复 |
| Windows | WinINET 设置：`InternetSetOption(INTERNET_OPTION_PER_CONNECTION_OPTION)`，包一层 `internal/platform/winproxy`（用 `syscall`，不引入 cgo） | 备份注册表键值到 JSON 后还原；崩溃时下次启动按备份还原 |
| Linux | GNOME：`gsettings set org.gnome.system.proxy mode 'manual'` + `host/port`；KDE 走 `kwriteconfig5`/`kwriteconfig6`；两者都没有则仅提示"请手动设置 `127.0.0.1:<port>`" | 备份原 `gsettings` 值后还原 |

#### 6.4.2 为什么需要"备份/还原"文件

任何退出路径（正常、崩溃、强杀、断电）都可能留下错误的系统代理或路由。设计三层补偿：
1. **进程内**：`defer` 还原（正常退出）。
2. **退出钩子**：`App.OnBeforeQuit`（MyGO：退出在关闭窗口前开始，可在此同步还原）。
3. **启动自检**：每次启动读取 `state/effects.json`（记录"我改了什么"），若存在则说明上次异常退出 → 先还原再继续，并记录一条 `RECOVERED_FROM_CRASH` 通知。

`effects.json` 结构：

```json
{ "proxy": {"platform":"darwin","backup":{...}}, "routes": [{"dst":"0.0.0.0/0","dev":"utun7"}],
  "dns": {"platform":"linux","restore":["resolvectl revert utun7"]}, "tun": {"mac":"utun7","linux":"xray0"} }
```

#### 6.4.3 TUN 模式的三件事

1. **建设备**：`vray-helper` 创建 utun/tun，把 fd 通过 `SCM_RIGHTS`（unix socket）交回主进程，主进程设置环境变量 `XRAY_TUN_FD=<fd>` 后再 `StartInstance`（与上游 Android/iOS 的注入方式一致）。Windows 由内核直接用 Wintun（无需 helper）。
2. **装路由**：优先使用内核 `autoSystemRoutingTable`；若目标平台行为不符预期，由 helper 补装：
   - 记录默认网关（`route -n get default` / `ip route show default`）；
   - 为节点服务器地址（解析成 IP 后）加**主机路由**指向原网关（防回环核心）；
   - 加 `0.0.0.0/0`、`::/0` 指 `utun`/`xray0`；
   - 保留私网段直连（`10/8`、`172.16/12`、`192.168/16`、`100.64/10`、`::1/128`、`fe80::/10`）。
3. **接管 DNS**：
   - macOS：`vray-helper` 用 `SystemConfiguration`/`networksetup -setdnsservers <service> 127.0.0.1`（或 utun 网关地址，取决于我们的 DNS 监听方式），并保存原值；
   - Linux：默认通过 `resolvectl dns <iface> 127.0.0.1` + `resolvectl domain <iface> '~.'`；若检测到没有 `systemd-resolved`，改为临时改写 `/etc/resolv.conf` 并备份；两者都不可用 → 界面提示"DNS 未接管（可能泄漏）"，并提供一键修护指引；
   - Windows：`netsh interface ip set dns "vRay" static 127.0.0.1`；同时启用 `autoSystemWfpBlockLeak: ["dns"]`（需与 `autoSystemRoutingTable` 同时配置，否则上游拒绝）。

**DNS 监听实现**：客户端在 `127.0.0.1:53` 起一个极小的 DNS 转发器（`internal/core/dnssvc/local.go`，纯 Go，`miekg/dns` 风格自实现或最小实现），把它转发到 Xray 的 `dns` 出站（经 `dokodemo-door` 入站），从而实现"系统 DNS → 我们 → 代理内解析"。这样避免直接依赖上游 `autoSystemDnsToGateway` 的严格前置条件（风险 R3）。

### 6.5 内核实例生命周期（进程内 Engine）

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Preflight: Start(cfg)
    Preflight --> Failed: LoadConfig 失败（配置错误，不重试）
    Preflight --> Starting: 校验通过
    Starting --> Running: StartInstance 成功 + 首次 Stats 成功
    Starting --> Failed: StartInstance 返回错误
    Running --> Stopping: Stop() / 用户断开
    Running --> Interrupted: 用户切节点/切模式
    Interrupted --> Stopping: 先 Close 再按新配置重建
    Stopping --> Idle: Close() 完成 + 副作用已还原
    Failed --> Idle: 用户关闭错误提示
```

**启动细节（全部进程内）**

- **预检**：`core.LoadConfig("json", bytes.NewReader(cfg))`。失败即 `Problem{Code: CONFIG_INVALID}`，**不进入 Starting**。
- **启动**：`core.StartInstance("json", cfg)`（= `LoadConfig` + `New` + `Start`，实测一次成功）。
- **就绪**：`apiclient.GetSysStats(ctx)` 成功且返回 `Uptime > 0`。
- **日志**：把 Xray 的 handler 接到 `internal/core/logs`（环形 5000 行）并落盘 `logs/vray.log`；文件超过上限后轮转为 `vray.log.1`。注意上游用的是 `common/log` 而非标准库，需按其注册方式接入。
- **Windows Wintun**：`wintun.dll` 必须与**被内嵌内核的目标架构**一致，并放在可被 DLL 搜索路径找到的位置（`mygo` 会把资源放在可执行文件旁，满足要求）。
- **副作用**：任一成功路径之后才写系统代理/路由/DNS（§6.4.2）。

### 6.5.3 内嵌方案的独有风险与对策（重要）

子进程方案里，"内核崩溃"和"UI 崩溃"是两件事；内嵌后它们合并了。这是本方案**唯一实质性的架构代价**，必须正面处理。

| 风险 | 触发场景 | 对策 |
|---|---|---|
| **内核 panic 带走整个应用** | 上游 bug、畸形配置、异常网络包 | ① 所有 `StartInstance`/`Stats`/`AddOutbound` 调用外层包 `recover()`，panic 转成 `Problem{Code: CORE_PANIC}` 并提示"可切换到系统代理模式继续使用"；② 启用 `debug.SetPanicOnFault` 关闭（保持默认 false），避免内存访问错误直接崩；③ 崩溃时把最小诊断信息写盘（`PathLogs/last-panic.log`），下次启动提示上报 |
| **goroutine 泄漏** | 反复 Start/Stop | 每次 Stop 后记录 `runtime.NumGoroutine()`；连续 3 次 Stop 后 goroutine 净增 > 50 → 记录告警并在诊断包里体现 |
| **内存峰值** | 内嵌内核 + UI 共享堆 | 目标"已连接空闲"≤ 120 MB（实测 MyGO 原生空窗口 79 MB、内嵌内核 demo 未测 UI）；在 §11 增加长期内存回归 |
| **体积** | 见 §1.3 | 用 `-s -w` + 最小注册集，目标净增 ≤ 26 MB |
| **无法像子进程那样"重启内核"** | 需要彻底重置状态 | M0 验证同进程 `Close → StartInstance` 是否干净；若否，退路是"提示用户重启应用"或进程自我重启 |

> 这个权衡是值得的：换来的是**零 IPC、零端口暴露、配置不落盘、单二进制分发**，以及把"进程守护/孤儿回收/信号处理"整套复杂度删掉。对个人版代理工具，内核 panic 的概率远低于收益。

### 6.6 特权辅助程序 `vray-helper`

**为什么仍然需要独立进程**：TUN 设备与系统路由的创建需要 root，而我们的主进程是普通用户权限的 GUI。helper 的逻辑面越小越可审计。

**接口**（unix socket，`/var/run/vray/helper.sock` 或 `~/Library/Application Support/vRay/helper.sock`＋XPC）

```go
type Request struct {
    Op      Op     // CreateTun | AddRoutes | RemoveRoutes | SetDNS | RestoreDNS | Status
    TunName string
    MTU     int
    Routes  []Route // {Dst, Dev, Via}
    DNS     []string
    SID     string  // socket 对端 PID + 代码签名校验通过后生成
}
type Response struct {
    FD    int    // 仅 CreateTun
    Error string // 空表示成功
}
```

**安全要求**
- 只接受**通过代码签名校验**的客户端（macOS：校验 `SecCodeCopyGuestWithAttributes` 与 Team ID；Linux：校验调用方二进制路径属于 vRay 安装目录且 owner=root）。
- 白名单：`Op` 仅 6 个；`TunName` 必须匹配 `^(utun|tun)[0-9]+$|^vraytun[0-9]*$`；`Routes.Dst` 必须是合法 CIDR 且不允许 `dev` 覆盖非我们自己创建的接口。
- 所有操作幂等，且 `RestoreDNS` 无需额外鉴权（安全动作）。
- 审计日志：`/var/log/vray-helper.log`（macOS 走 unified logging）。

**安装（Linux）**：`.deb` 安装 `vray-helper` 到 `/usr/libexec/vray/vray-helper`，polkit 策略：

```xml
<action id="dev.sbgayhub.vray.helper">
  <description>vRay 网络辅助</description>
  <message>vRay 需要创建虚拟网卡并修改路由以启用全局代理</message>
  <defaults><allow_any>auth_admin</allow_any><allow_inactive>no</allow_inactive><allow_active>auth_admin_keep</allow_active></defaults>
  <annotate key="org.freedesktop.policykit.exec.path">/usr/libexec/vray/vray-helper</annotate>
</action>
```

**安装（macOS）**：`vray-helper` 作为 `Contents/Library/LaunchServices/` 里的登录项（`SMAppService` 注册），通过 XPC Mach service 通信；失败则降级提示仅系统代理模式可用。

### 6.7 签名、公证与 entitlements

| 项 | 设置 | 原因 |
|---|---|---|
| `macos.helperEntitlements["bin/xray"]` | `com.apple.security.network.client`、`com.apple.security.network.server`；**不**加 `allow-jit`（Go 不需要） | 在 hardened runtime 下让内核能监听本地端口与外连 |
| helper entitlements | 若使用 `SystemConfiguration` 修改 DNS，需要相应 entitlement 或改走 `networksetup`（shell 调用无需 entitlement） | 降低公证风险 → **v1.0 选 `networksetup` 方式** |
| `macos.notarize` | `{ keychainProfile: "notary" }` | 首次启动不触发 Gatekeeper 阻断 |
| Windows `certificate` | 签名 `vray.exe`、`xray.exe`、`wintun.dll`（后者已是官方签名，MyGO 只签未签名文件） | SmartScreen 不拦截 |
| 内核来源声明 | 打包 `../THIRD_PARTY_NOTICES.md`（Xray-core MPL-2.0 全文 + 版本 + commit）+ About 页链接 | 合规 |

### 6.8 观测数据管道（进程内）

```mermaid
flowchart LR
    XR["xray 实例（同进程）"] -- "stats: outbound>>>proxy>>>traffic>>>uplink/downlink" --> API["apiclient（bufconn 内存连接）"]
    XR -- "log handler 回调" --> PIPE["logbuf 环形缓冲"]
    XR -- "ObservatoryService" --> OBS["健康探测结果"]
    API --> AGG["Aggregator：500ms 采样 → 速率/累计"]
    PIPE --> PARSE["LogParser：规则命中/连接建立关闭/错误码"]
    OBS --> SCORE["QualityScorer"]
    AGG --> ST["app.State（版本号++）"]
    PARSE --> ST
    SCORE --> ST
    ST -- "OnChange → Invalidate" --> UI["原生 UI（ui 包重绘）"]
    ST --> TRAY["托盘（SetTitle 显示速率）"]
```

- **采样**：窗口可见 500 ms/次（曲线的 60 s 窗口更平滑）；窗口隐藏且托盘不显示速率时 3 s/次；托盘显示速率时 1 s/次（只取一个累计量）。
- **计数公式**：`rate = (cum_now - cum_prev) / Δt`；切节点/换模式后**重置基线**（累计值会归零/跳变，否则出现尖峰）。
- **连接列表**：xray 的日志 handler 直接回调到我们的 goroutine（不用读文件），解析 `accepted`/`closed` 行配对得到活动连接；规则 tag 在生成配置时按 `rule-<id>` 写入，再映射回人类可读名称。
- **重要**：日志 handler 在 xray 的写路径上执行，**必须极快且不可阻塞**——只做"格式化 + 投递到 channel"，解析在独立 goroutine。

---

## 7. 流程图

### 7.1 首次启动与引导

```mermaid
flowchart TD
    A([启动 vRay]) --> B{state/effects.json 存在?}
    B -->|是| B1[执行残留还原<br/>代理/路由/DNS] --> B2[通知：已从异常退出恢复]
    B -->|否| C
    B2 --> C{数据库存在?}
    C -->|否| D[创建库 + 迁移 + 默认设置]
    C -->|是| E[打开库 + 校验 schemaVersion]
    D --> F{有可用节点?}
    E --> F
    F -->|否| G[首屏引导：粘贴链接 / 扫码 / 订阅 / 稍后]
    G --> H[解析 → 校验 → 保存 → 自动测速]
    F -->|是| I[加载快照 → 显示主页]
    H --> I
    I --> J{WasOpenedAtLogin?}
    J -->|是| K[窗口 Hidden，仅托盘]
    J -->|否| L[显示主窗口]
```

### 7.2 连接（含 TUN 授权）

```mermaid
flowchart TD
    S([用户点击连接]) --> A[State.Phase = Connecting → 重绘]
    A --> B{模式}
    B -->|系统代理| C1[选取空闲端口]
    C1 --> C2[ConfigGen: mixed 入站]
    B -->|TUN| T1{helper 已就绪?}
    T1 -->|否| T2[请求授权：polkit / SMAppService]
    T2 --> T3{授权成功?}
    T3 -->|否| TERM["Problem: PERMISSION_DENIED<br/>建议切到系统代理模式"]
    T3 -->|是| T4[helper 创建 TUN 并回传 fd]
    T4 --> T5[ConfigGen: tun 入站 + XRAY_TUN_FD]
    C2 --> V["core.LoadConfig 预检（进程内）"]
    T5 --> V
    V -->|失败| V1["Problem: CONFIG_INVALID + 定位到字段"]
    V -->|通过| SP["core.StartInstance（同进程内启动）"]
    SP -->|返回 error| W1["Problem: CORE_START_FAILED + 日志摘要"]
    SP --> W{"首次 GetSysStats 成功?"}
    W -->|否| W2["Problem: CORE_NOT_READY"]
    W -->|是| E1[写入系统代理 或 安装路由/DNS]
    E1 --> E2[记录 effects.json]
    E2 --> OK[Phase=Connected<br/>托盘图标变色 + 通知]
    OK --> MON[启动 500ms 统计采样 + 日志解析]
    TERM --> END([Phase=Failed])
    V1 --> END
    W1 --> END
    W2 --> END
```

### 7.3 断开与还原

```mermaid
flowchart LR
    A([断开 / 退出 App / 休眠]) --> B[Phase=Disconnecting]
    B --> C[停止统计采样]
    C --> D[还原系统代理 或 移除路由 + 还原 DNS]
    D --> E[删除 effects.json]
    E --> F["apiclient.Close() + Instance.Close()"]
    F --> G[写 last-stop 记录<br/>goroutine 数 / 内存基线]
    G --> H[Phase=Idle + 托盘恢复]
```

> 没有 SIGTERM/等待/强杀这三步了：`Instance.Close()` 实测同步完成且幂等。**顺序仍是"先还原系统副作用，再关内核"**——保证断开的最后一刻网络仍通。

### 7.4 节点切换与模式切换

```mermaid
flowchart TD
    A([选择新节点 / 切换模式]) --> B{已连接?}
    B -->|否| C[仅更新 activeID / mode → 写库]
    B -->|是| D{配置变化是否需要重启内核?}
    D -->|仅换 outbound 且 API 支持| E["AddOutbound(tag=proxy2)"]
    E --> F{成功?}
    F -->|是| G["更新路由指向 → RemoveOutbound(proxy)"]
    G --> H[重置流量基线 → State 更新]
    F -->|否| I[走重建路径]
    D -->|换模式/改端口/改入站| I
    I --> J["还原副作用 → Instance.Close()"]
    J --> K["用新配置 StartInstance"]
    K --> L[重新写入副作用 → State 更新]
    H --> Z([完成])
    L --> Z
```

> **已验证（2026-10-27）**：同进程内 `Close()` 后再次 `StartInstance` 是干净的（端口释放、goroutine 不累积）。因此 v1.0 **直接支持热重建切节点**，不需要"切换需重启应用"的降级，也无须重启进程。证据见 [notes/s1-baseline.md](./notes/s1-baseline.md)。

### 7.5 订阅更新

```mermaid
flowchart TD
    A([定时器 / 手动刷新]) --> B[GET 订阅 URL<br/>UA 可配 + 超时 15s]
    B --> C{HTTP 200?}
    C -->|否| E[记录 last_error + 通知（不删除旧节点）]
    C -->|是| D[解析 subscription-userinfo]
    D --> F[解码 base64 → 逐行解析]
    F --> G{任一节点解析失败?}
    G -->|是| G1[保留旧节点，新增可解析节点，列出失败行]
    G -->|否| H[差异计算：新增/更新/删除]
    H --> I[事务写库 + 保留用户自定义别名/收藏]
    I --> J[触发测速（仅新节点）]
    J --> K[推送刷新报告]
    G1 --> K
```

### 7.6 规则保存并生效

```mermaid
flowchart LR
    A([保存规则]) --> B[Validate：CIDR/端口/域名语法]
    B -->|失败| A1[返回 Diagnostic，UI 定位到字段并标红]
    B -->|通过| C[编译为 routing.rules]
    C --> D{已连接?}
    D -->|否| E[写库，下次连接生效]
    D -->|是| F{路由热更新可用?}
    F -->|是| G["RoutingService 增删规则"]
    F -->|否| H[重建内核（§7.4 路径）]
    G --> I[写库 + Toast "已生效"]
    H --> I
```

### 7.7 内核异常的处置（内嵌方案）

由于内核与 UI 同进程，不存在"子进程崩溃后重启"这条路径。改为**就地降级 + 用户可见**：

```mermaid
stateDiagram-v2
    [*] --> Running
    Running --> Panicked: 内核 goroutine panic（被 recover 捕获）
    Running --> ApiBroken: 连续 3 次 API 调用失败
    Panicked --> Degraded: 记录 last-panic.log / 释放副作用
    ApiBroken --> Degraded: 标记 Degraded
    Degraded --> OfferRecovery: UI 顶部黄条 + "重新连接"按钮
    OfferRecovery --> Running: 重建 Engine（Close → Start）
    OfferRecovery --> Offline: 用户选择"仅用直连/系统代理"
    Offline --> [*]
    Degraded --> Notify: 托盘红色图标 + 系统通知
```

**为什么这样设计**：内嵌后"崩溃自愈"从"进程级重启"退化为"实例级重建"。只要 `recover()` 包住了所有进入内核的调用点，UI 线程不会死，用户能在同一个窗口里看到发生了什么并一键恢复——体验上并不比"后台进程重启"差，且没有孤儿进程风险。

---
> **本章原则**：界面由 **CrychicUI 组件**在 MyGo 的 `ui` 之上绘制（GPU，原生控件），**没有 HTML/CSS/JS**。每个线框图后附两张映射：`ui` 原子控件（地基）与 CrychicUI 组件（直接用）。
>
> 边界：**画界面 = CrychicUI**；**操作系统 = MyGO**（窗口/标题栏/托盘/菜单/通知）。CrychicUI 的 `desktop.*` 是演示组件，不可当作真窗口/真托盘（见 §4.1.1）。
## 8. UI 设计

> **本章原则**：界面全部由 MyGO 的 `ui` 包绘制（GPU，原生控件），**没有 HTML/CSS/JS**。因此每个线框图后面都附有 `ui` 控件映射表——那是可以直接照着写代码的规格。

### 8.1 信息架构

```mermaid
flowchart LR
    ROOT["主窗口（ui.View）"] --> A[首页 / 连接]
    ROOT --> B[节点]
    ROOT --> C[订阅]
    ROOT --> D[规则 / 分流]
    ROOT --> E[设置]
    ROOT --> F[日志与诊断]
    B --> B1[分组 Sidebar]
    B --> B2[节点编辑 Dialog]
    B --> B3[测速面板]
    D --> D1[模式 Segmented]
    D --> D2[规则 List + 编辑器]
    D --> D3[DNS Dialog]
    TRAY["托盘菜单（原生 Menu）"] --> A
    TRAY --> G[快速切换节点 子菜单]
    TRAY --> H[模式切换 子菜单]
    TRAY --> I[退出]
```

### 8.2 全局布局

```
┌────────────────────────────────────────────────────────────────────────────┐
│ ▣ vRay                                                     ─   □   ✕      │ 36px 自绘标题栏
├───────────────┬────────────────────────────────────────────────────────────┤
│               │                                                            │
│  ◉ 首页       │                                                            │
│  ☰ 节点       │                        内容区（Scroll）                      │
│  ⭳ 订阅       │                                                            │
│  ⇄ 规则       │                                                            │
│  ⚙ 设置       │                                                            │
│  ⌗ 日志       │                                                            │
│               │                                                            │
│  ─────────    │                                                            │
│  内核 26.3.27 │                                                            │
│  ● 已连接     │                                                            │
└───────────────┴────────────────────────────────────────────────────────────┘
   侧边栏 200px                     主区域（最小内容宽 720px）
```

**标题栏与内容**：标题栏与内容区**同底色、无分割线**（整窗一体化），这是自绘标题栏的主要视觉收益。窗口外缘仍有系统阴影与圆角（`TitleBarHidden + HideWindowButtons` 保留），四边可缩放。

| 区域 | 控件 | 关键属性 |
|---|---|---|
| 标题栏 | `ui.Row` + `.Height(36)` + `.DragWindow()` + `.Background(t.Background)` | 整条可拖动；双击最大化；与内容同色 |
| 标题栏左侧 | `ui.Icon` + `ui.Text("vRay")` | CrychicUI `icon`（Lucide） |
| 标题栏中间 | **留空** | 不放状态、不放速率（§4.4.0(3)）。窗口标题文字由 `win.SetTitle()` 维护，仅供任务栏/辅助技术识别 |
| 标题栏右侧（Win/Linux） | `button.Ghost("─")` / `("□"|"❐")` / `("✕")` | 44×36 悬停块；`✕` 悬停红底；调 `win.Minimize/ToggleMaximize/Close` |
| 标题栏左侧（macOS） | 自绘红黄绿圆点 | 12px，间距 8px，禁用置灰 |
| 根容器 | `ui.Row(c).Fill()` + `ui.Sidebar` + `ui.Scroll` | Sidebar 固定 `Width(200)` |
| 导航项 | `navigation` 包（侧边栏组件） | 选中态与计数徽章 |
| 底部状态胶囊 | `ui.Row` + `ui.Tooltip` | 点击切到"日志"页 |
| 窗口 | `mygo.WindowOptions{TitleBarStyle: TitleBarHidden, TitleBarHeight: 36, HideWindowButtons: true}` | 尺寸记忆由 MyGO 负责 |

### 8.2.1 CrychicUI 包对照表（哪个界面元素用哪个包）

CrychicUI 每类一个包，共 38 类。下表把我们的界面需求映射到具体包——实现时按这张表选包，**不要**自己用 `ui.*` 从头拼（除非表里没有）。

| 我们的界面元素 | CrychicUI 包 | 说明 |
|---|---|---|
| 应用外框（顶栏 + 内容 + 状态栏） | `layout`（`AppFrame`） | 顶栏/状态栏带滑入动效 |
| 侧边栏导航 | `navigation` | 侧边栏、分区、选中态 |
| 按钮（主/次/危险/拆分/图标） | `button` | `Solid`/`SplitButton` 等；自带音效 |
| 文本、标题、说明、代码 | `typography` | 统一字号/行高 |
| 状态胶囊、徽章、头像、进度环 | `display` | 连接状态、质量徽章 |
| 输入框、搜索、标签令牌、开关 | `input` | 域名/IP/进程的"可增删列表"用 `TokenField` |
| 单选、复选、分段、下拉、组合框 | `choice` | 模式切换用分段控件 |
| 表单（label + 控件 + 错误） | `form` | 节点编辑、设置页 |
| Toast、进度、骨架、空状态、连接状态 | `feedback` | 订阅失败、内核异常提示 |
| 弹窗、弹出层、抽屉、确认框 | `overlay` | 节点编辑、DNS 设置、危险操作确认 |
| 列表、表格、树、键值网格 | `data` | 节点列表（虚拟化）、测速结果表、连接表 |
| 速率曲线、质量分布 | `chart` | 60 秒上下行面积图 |
| 日期时间（订阅到期） | `datetime` | 到期时间、更新间隔 |
| 图标 | `icon`（Lucide） | 16 DIP，取文本色 |
| 动效（入场、过渡、脉冲） | `motion` / `fx` | 状态切换、连接中脉冲 |
| 音效开关 | `sound` | `sound.SetEnabled(false)` 全局静音 |

**明确不用的包**：`desktop`（演示用的 `WindowFrame`/`TrayMenu`，见 §4.1.1）、`shop`/`finance`/`marketing`/`health`/`game`/`learn` 等业务向分类。

**主题**：CrychicUI 只用 `c.Theme()` 取色、`t.Space(n)`/`t.Rem(n)`/`t.Radius` 取尺寸，组件内无硬编码色值。因此我们只需定制一份 `ui.Theme`（zinc 底色 + 跟随系统强调色 + 6 DIP 圆角 + 4 DIP 间距），全库外观随之统一。

### 8.3 首页 / 连接页

```
┌────────────────────────────────────────────────────────────────────────────┐
│  首页                                                                      │
│   ┌──────────────────────────────────────────────────────────────────────┐ │
│   │  ● 已连接 · 03:12:45                    上 2.4 MB/s  ↓ 18.6 MB/s     │ │
│   │  ─────────────────────────────────────────────────────────────────   │ │
│   │  当前节点   🇯🇵 东京-Reality-01          [ 切换 ▾ ]                   │ │
│   │  出口 IP    203.0.113.7 (JP)   延迟 42 ms   质量 ████████░░ 82        │ │
│   │  模式      [ 系统代理 │ ●TUN ]   DNS 1.1.1.1(DoH)   端口 2080          │ │
│   │                                                                      │ │
│   │   ┌──────────────────┐      ╱╲    ╱╲                                 │ │
│   │   │   断 开 连 接     │     ╱  ╲__╱  ╲__   ← ui/chart 面积图（60s）    │ │
│   │   └──────────────────┘                                              │ │
│   └──────────────────────────────────────────────────────────────────────┘ │
│   快速操作                                                                 │
│   [ ⚡ 全部测速 ] [ ⭳ 更新订阅 ] [ ⇄ 分流模式 ] [ ⚙ 规则设置 ]              │
│   最近使用                                                                 │
│   ┌──────────────────────────────────────────────────────────────────────┐ │
│   │ 🇺🇸 洛杉矶-01      42ms  ████████░░  [连接]                           │ │
│   │ 🇸🇬 新加坡-WS       88ms  ██████░░░░  [连接]                           │ │
│   └──────────────────────────────────────────────────────────────────────┘ │
└────────────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 | 交互/状态 |
|---|---|---|
| 状态卡 | `ui.Column` + `ui.Form`（label→value 行）+ `ui.Badge` | `Badge` 文字+颜色双重编码 |
| 主按钮 | `ui.PrimaryButton(c, label)` | `label` 随 `Phase` 变化：连接 / 断开连接 / 连接中… |
| 模式切换 | `ui.Segmented(c, &idx, "系统代理","TUN","直连")` | `.Changed()` 非 nil 才提交 |
| 速率曲线 | `ui/chart`：`chart.NewTime` + `chart.Area`/`Line` + `chart.Plot` | 数据源是 `State.Traffic` 的 120 点环形缓冲 |
| 质量条 | `ui.Meter(c, value, max)` + `ui.Text` | 同时显示数字与文字档位（"可用/较差"） |
| 最近使用行 | `ui.List` 固定行高模板 | 行内 `Button` 的 `.Clicked()` 触发连接 |
| 连接中反馈 | `ui.Spinner` + 阶段文案（校验/启动/接管网络） | 阶段来自 `State.Phase` |

### 8.4 节点列表页

```
┌────────────────────────────────────────────────────────────────────────────┐
│  节点                     [🔍 搜索        ]  [全部 ▾]  [全部测速]  [＋导入] │
│  ┌──────────────┐                                                          │
│  │ ▸ 全部 (42)  │  ★  🇯🇵 东京-Reality-01   VLESS·REALITY   42ms  ████████░░│
│  │ ▸ 自建 (6)   │     已用 12.4 GB / 200 GB · 到期 2026-12-31              │
│  │ ▸ 订阅 A (24)│     [连接] [测速] [编辑] [⋯]                             │
│  │ ▸ 订阅 B (12)│  ──────────────────────────────────────────────────────  │
│  │ ─────────    │     🇺🇸 洛杉矶-01         VLESS·WS          188ms ██████░░░│
│  │ 排序：延迟 ▾ │     [连接] [测速] [编辑] [⋯]                             │
│  │ ☑ 仅显示可用 │  ──────────────────────────────────────────────────────  │
│  │              │     🇸🇬 新加坡-Vision    VLESS·Vision       88ms ██████░░░│
│  │              │     ⚠ 上次握手失败（TLS handshake timeout）               │
│  └──────────────┘                                                          │
└────────────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 | 说明 |
|---|---|---|
| 分组 | `ui.Sidebar`（`SidebarSection` + `SidebarItem`） | 显示计数 |
| 搜索 | `ui.SearchField(c, &query)` | 输入去抖 150 ms 后过滤 |
| 排序/筛选 | `ui.Select` / `ui.Checkbox` | 排序：延迟/质量/名称/使用频次 |
| 节点列表 | `ui.List`（虚拟化，固定行高 64）+ 行模板 | 1000 行不掉帧；自带键盘导航 |
| 多选 | `ui.List` 多选 + `ui.Toolbar` 底部操作条 | 选中后浮出工具条 |
| 行内按钮 | `ui.Button` / `ui.MenuButton("⋯")` | `⋯` = 复制链接 / 导出二维码 / 设为默认 / 删除 |
| 国旗/图标 | `ui.Icon`（`ui.ParseSVG`）+ `ui.Image` | 内置区域图标集 |
| 空状态 | `ui.Column` 居中 + 三个 `PrimaryButton` | 见 §8.14 |

### 8.5 节点编辑（Dialog）

```
┌──────────────────────────────────────────────────────────────────────┐
│  编辑节点                                                     [×]    │
├──────────────────────────────────────────────────────────────────────┤
│  名称  [ 东京-Reality-01                        ]                     │
│  地址  [ jp1.example.com        ]   端口 [ 443 ]                      │
│  协议  [ VLESS ▾ ]   UUID [ 8b3f…-…-… ] [生成]                        │
│  Flow  ( • 无 )  ( xtls-rprx-vision )                                 │
│  ── 传输 ──────────────────────────────────────────────────────────   │
│  网络  [ tcp ▾ ]                                                      │
│  ── 安全 ──────────────────────────────────────────────────────────   │
│  安全  [ REALITY ▾ ]                                                  │
│  SNI   [ www.microsoft.com       ]   指纹 [ chrome ▾ ]                │
│  公钥  [ xxxxxx…（base64）       ]   ShortId [ abcd ]   SpiderX [ / ] │
│  ☐ 允许不安全 TLS（跳过证书校验）                                      │
│  ── 高级 ──────────────────────────────────────────────────────────   │
│  ☑ 启用 Mux   并发 [ 8 ]  XUDP [ 8 ]  UDP443 [ reject ▾ ]             │
│  [ 直接编辑 JSON ]                                                    │
├──────────────────────────────────────────────────────────────────────┤
│                                  [ 取消 ]  [ 测试连接 ]  [ 保存 ]     │
└──────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 |
|---|---|
| 弹窗容器 | `ui.Dialog`（模态 + 焦点陷阱 + Esc 关闭） |
| 分组 | `ui.Fieldset` / `ui.Field`（label + 控件 + 错误槽） |
| 文本/数字 | `ui.TextInput(c, &s)` / `ui.NumberInput(c, &n)` |
| 单选（Flow） | `ui.RadioGroup` |
| 下拉（协议/网络/安全/指纹） | `ui.Select` |
| 开关（Mux/allowInsecure） | `ui.Switch` / `ui.Checkbox` |
| 校验错误 | `ui.Field` 错误槽 + 描边变红（**不用 Toast 兜底**） |
| 条件字段 | 视图内按当前枚举值决定是否渲染（Go 的 if） |
| 高级 JSON | `ui.TextAreaBuffer` 或 `ui/editor`（语法高亮） |

### 8.6 测速面板

```
┌────────────────────────────────────────────────────────────────────────────┐
│  测速                                          进行中 18/42   [取消]        │
│  ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓░░░░░░░░░░░░░░░░░░░░  43%  ← ui.Progress                   │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 节点             延迟   抖动   丢包   质量     结果                   │ │
│  │ 东京-Reality-01   42ms   3ms    0%   ████████░  可用                 │ │
│  │ 香港-XHTTP        31ms   8ms    0%   █████████  可用                 │ │
│  │ 新加坡-Vision     88ms  22ms    5%   ██████░░░  可用（抖动大）        │ │
│  │ 法兰克福-01       超时     —   100%  ░░░░░░░░░  不可用               │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│  方法 ( • 真实请求 204 ) ( 握手延迟 )    并发 [ 4 ▾ ]   超时 [ 5s ▾ ]      │
└────────────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 |
|---|---|
| 进度 | `ui.Progress`（确定进度） |
| 结果表 | `ui.Table`（可排序、可选中） |
| 实时更新 | 每行结果到达时更新 `State.Probe`，仅重绘变化部分 |
| 完成后操作 | `ui.MenuButton("按质量排序并连接")` |

### 8.7 订阅页

```
┌────────────────────────────────────────────────────────────────────────────┐
│  订阅                                               [＋ 添加订阅]           │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 订阅 A                                    24 节点   每 12h 更新       │ │
│  │ 已用 12.4 / 200 GB  ▓▓▓░░░░░░░░░░░░░░  到期 2026-12-31               │ │
│  │ 上次更新 2 小时前                    [立即更新] [编辑] [删除]         │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │ 订阅 B                                    12 节点   更新失败 ⚠         │ │
│  │ 错误：HTTP 403（可能是 UA 被拦截）                                   │ │
│  │                                     [重试] [编辑] [删除]             │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│  ☑ 启动时更新   ☑ 定时更新  间隔 [720] 分钟   UA [ v2rayN/6.x ▾ ]          │
│  ☐ 更新后自动切换最优节点                                                  │
└────────────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 |
|---|---|
| 订阅卡 | `ui.Column` + `ui.Divider`，或 `ui.Accordion` 折叠详情 |
| 流量条 | `ui.Meter` + `ui.Text` |
| 添加/编辑 | `ui.Dialog` + `ui.TextInput` + "从剪贴板粘贴" `Button` |
| 失败提示 | 行内 `ui.Badge("失败")` + `ui.Popover` 展开详情（**不只靠 Toast**） |
| 数字设置 | `ui.NumberInput`（间隔） |

### 8.8 规则 / 分流页

```
┌────────────────────────────────────────────────────────────────────────────┐
│  分流                                                                      │
│  模式 [ 全局 │ ●规则 │ 直连 ]    模板 [ 国内直连 (cn-direct) ▾ ]           │
│  规则（自上而下匹配，首条命中生效）                        [＋ 添加规则]    │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ ≡ 1 ☑ 私网直连        ip: private, 127.0.0.0/8     → 直连            │ │
│  │ ≡ 2 ☑ 广告拦截        geosite: category-ads-all    → 拦截            │ │
│  │ ≡ 3 ☑ 公司内网        domain: corp.example.com     → 直连            │ │
│  │ ≡ 4 ☑ 国内站点直连    geosite: cn / geoip: cn      → 直连            │ │
│  │ ≡ 5 ☑ 例外应用进程    process: WeChat              → 直连            │ │
│  │       其余流量                                     → 代理            │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│  规则编辑器（选中第 3 条）                                                 │
│  名称 [ 公司内网 ]  ☑ 启用                                                │
│  域名 [ corp.example.com × ] [ domain:internal.local × ] [＋]             │
│  IP   [ 10.0.0.0/8 × ] [ geoip:private × ] [＋]                           │
│  端口 [ 80,443,8000-8100 ]   网络 ☑TCP ☑UDP                               │
│  进程 [ chrome.exe × ]（仅 Win/macOS 支持）   动作 [ 直连 ▾ ]              │
│  ────────────────────────────────────────────────────────────────────     │
│  DNS 当前 DoH 1.1.1.1   [ 修改 ]     ☑ 无 IPv6 时拦截 IPv6                │
│                                                  [ 保存并生效 ]            │
└────────────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 |
|---|---|
| 模式 | `ui.Segmented` |
| 模板 | `ui.Select` |
| 规则列表 + 拖动排序 | `ui.List`（自带 reorder 能力） |
| 启用开关 | `ui.Checkbox`（行内） |
| 令牌输入（域名/IP/进程） | `ui.TokenField` —— **正好用于"可增删的标签集合"** |
| 端口串 | `ui.TextInput` + 即时校验错误 |
| 动作 | `ui.Select`（直连/代理/拦截） |

> `ui.TokenField` 是本页的关键控件：域名、IP、进程名都是"可增删列表"，用它比自建输入组更贴合框架能力。

### 8.9 设置页

```
┌────────────────────────────────────────────────────────────────────────────┐
│  设置                                                                      │
│  ┌ 常规 ────────────────────────────────────────────────────────────────┐  │
│  │  ☑ 开机自动启动      ☑ 启动后最小化到托盘    ☑ 关闭窗口时隐藏到托盘  │  │
│  │  语言 [ 简体中文 ▾ ]      外观 [ 跟随系统 ▾ ]                        │  │
│  │  ☑ 检查更新（当前 1.0.0）              [ 立即检查 ]                   │  │
│  └──────────────────────────────────────────────────────────────────────┘  │
│  ┌ 代理 ────────────────────────────────────────────────────────────────┐  │
│  │  默认模式 [ 系统代理 ▾ ]    本地端口 [ 2080 ]（自动避让冲突）         │  │
│  │  TUN MTU [ 1500 ]   ☐ 启用 WFP 防泄漏（Windows）                     │  │
│  │  ☐ 允许来自局域网的连接                                              │  │
│  │  ☑ 断线自动重连（3 次）  ☑ 系统休眠后自动恢复                         │  │
│  └──────────────────────────────────────────────────────────────────────┘  │
│  ┌ 内核 ────────────────────────────────────────────────────────────────┐  │
│  │  内核 26.3.27（内嵌）   日志级别 [ warning ▾ ]                        │  │
│  │  [ 打开配置目录 ] [ 查看内核日志 ] [ 环境自检 ]                       │  │
│  └──────────────────────────────────────────────────────────────────────┘  │
│  ┌ 关于 ────────────────────────────────────────────────────────────────┐  │
│  │  vRay 1.0.0 · MyGO v0.7.1 · Xray-core MPL-2.0                         │  │
│  │  [ 第三方许可 ] [ 导出诊断包 ] [ 官网/文档 ]                          │  │
│  └──────────────────────────────────────────────────────────────────────┘  │
└────────────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 |
|---|---|
| 分组 | `ui.Fieldset` + `ui.Form`（label 与控件对齐） |
| 开关类 | `ui.Switch` / `ui.Checkbox` |
| 下拉 | `ui.Select` |
| 数值 | `ui.NumberInput`（MTU/端口） |
| 环境自检 | 点按钮 → 异步结果用 `ui.List` 呈现（检查项 / 结果 / 修复建议） |
| 关于 | `ui.Text` + `ui.Link`（外部链接交给系统浏览器） |

### 8.10 日志与诊断页

```
┌────────────────────────────────────────────────────────────────────────────┐
│  日志   级别 [ warning ▾ ]   [🔍 过滤      ]   ☐ 自动滚动  [导出诊断]      │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 12:01:03 INFO  core started v26.3.27（进程内）                        │ │
│  │ 12:01:03 INFO  tun: utun7 up, mtu 1500, routes installed             │ │
│  │ 12:01:04 WARN  dns: upstream 1.1.1.1 slow (312ms)                    │ │
│  │ 12:01:12 INFO  [rule-4] www.baidu.com → direct                       │ │
│  │ 12:01:15 ERROR outbound proxy: TLS handshake timeout (5s)            │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│  连接（v1.1）                                          [清空] [暂停]       │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 目标              进程      规则     出口    上/下行    时长         │ │
│  │ github.com:443    Code.exe  rule-10  proxy   12K/84K    01:12        │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
└────────────────────────────────────────────────────────────────────────────┘
```

| 组件 | `ui` 控件 |
|---|---|
| 日志区 | `ui.TextAreaBuffer`（只读可选中）或 `ui.List`（每行一项，便于着色） |
| 过滤 | `ui.SearchField` + `ui.Select`（级别） |
| 自动滚动 | `ui.Checkbox` + `Scroll`/`List` 的 `ScrollTo` |
| 连接表 | `ui.Table`（列可排序：目标/进程/规则/出口/流量/时长） |
| 导出 | `mygo.Dialog.Save` 选路径 + 后台打包 |

### 8.11 弹窗与提示规范（`ui` 对应）

| 场景 | 形式 | `ui` 控件 |
|---|---|---|
| TUN 授权前置说明 | 模态对话框 + 系统授权 | `ui.Dialog` → 触发 polkit/SMAppService |
| 授权被拒 | 对话框（重试 / 改用系统代理） | `ui.AlertDialog` |
| 配置校验失败 | 对话框，可展开详情、一键复制 | `ui.Dialog` + `ui.Collapsible` |
| 内核异常 | 顶部黄条 + 托盘红点 + 通知 | 页内 banner + `mygo.NewNotification` |
| 订阅更新失败 | 行内徽章 + Toast（非阻塞） | `ui.Badge` + `ui.ToastBase` / `ToastViewportBase` |
| 连接成功/断开 | 系统通知（可关） | `mygo.NewNotification` |
| 危险操作 | 确认（含数量） | `ui.AlertDialog`（Esc 取消、默认按钮非危险项） |

### 8.12 托盘（原生 Menu）

```
macOS 菜单栏：  ▏vRay   2.4 MB/s        ← 图标 + SetTitle（\u2007 对齐数字）
点击后：
  ┌─────────────────────────────────────────┐
  │  ● 已连接 · 东京-Reality-01             │
  │  上 2.4 MB/s  下 18.6 MB/s              │
  ├─────────────────────────────────────────┤
  │  断开连接                       ⌘D       │
  │  打开主窗口                     ⌘O       │
  ├─────────────────────────────────────────┤
  │  模式  ▸  [系统代理] [TUN ✓] [直连]     │
  │  切换节点 ▸ 🇯🇵 东京-Reality-01  ✓       │
  │             🇭🇰 香港-XHTTP      31ms     │
  │             🇸🇬 新加坡-Vision   88ms     │
  │             ───────────                 │
  │             全部节点（42）…              │
  ├─────────────────────────────────────────┤
  │  全部测速                                │
  │  更新订阅                                │
  ├─────────────────────────────────────────┤
  │  设置                                    │
  │  退出 vRay                    ⌘Q        │
  └─────────────────────────────────────────┘
```

- 用 `mygo.NewTray(mygo.TrayOptions{Icon, IconIsTemplate: true, Menu})`；状态变化后 `SetMenu(...)` 重建菜单（**菜单状态在下次打开时刷新**）。
- 速率只通过 `Tray.SetTitle` 高频更新，避免频繁重建菜单（重建是重量级操作）。
- 图标四态：灰（未连接）/ 强调色（已连接）/ 黄（重连中）/ 红（异常）；`Tray.Dark()` 适配深浅菜单栏。

### 8.13 更新窗口（原生）

```
┌──────────────────────────────────────────────┐
│  vRay 更新                                    │
│  新版本 1.0.2（当前 1.0.0）                   │
│  ──────────────────────────────────────      │
│  · 修复 TUN 模式下 DNS 偶发超时                │
│  · 新增 XHTTP mode=packet-up 支持             │
│  下载 12.4 MB（增量 1.8 MB）                  │
│  ▓▓▓▓▓▓▓▓▓▓░░░░░░░░  58%                     │
│              [ 稍后 ]   [ 重启并安装 ]        │
└──────────────────────────────────────────────┘
```

用 MyGO 的 updater 插件（其自带的更新窗口就是用原生 UI 画的）。安装前必须先走一遍 §7.3 的断开与还原流程，否则会留下残留的代理/路由设置。

### 8.14 空状态与加载状态

| 状态 | 设计 | `ui` 控件 |
|---|---|---|
| 首次无节点 | 居中卡片：粘贴链接 / 扫码 / 添加订阅 + "什么是分享链接？" | `ui.Column` + 3×`PrimaryButton` + `ui.Link` |
| 搜索无结果 | 文案 + "清除筛选" | `ui.Text` + `ui.Button` |
| 订阅刷新中 | 卡片内 `Spinner` + 顶部细进度条 | `ui.Spinner` / `ui.Progress` |
| 测速中 | 行内闪烁占位 + 可取消 | `ui.Spinner`（行内小尺寸） |
| 内核启动中 | 主按钮 loading + 阶段文案 | `ui.Spinner` + `ui.Text` |

### 8.15 响应式、主题与动效

- **2026-10-28 用户反馈重做**：采用参考图的侧栏、主内容与右侧详情层次，深浅中性色、12–18 DIP 圆角及更宽松的留白。强调色默认使用系统颜色；允许从标题栏外观弹窗选择自定义颜色，替代上一轮固定紫色。CrychicUI `navigation.SideNav`、`button`、`layout.Card`、`chart.Line` 与既有 `form` / `data` / `overlay` 统一读取主题令牌。
- **布局**：保留六个页面和 36 DIP 自绘标题栏。默认窗口 1120×760，最小 760×520；172 DIP 文字侧栏便于识别页面。首页是连接卡、实时速度曲线和右侧流量统计；节点页是随窗口高度伸展的虚拟列表与独立滚动的详情栏。移除全局右上角导入节点按钮，导入仅在订阅页提供。网络设置的保存/取消继续固定在滚动区外。
- **主题**：标题栏新增外观按钮，通过原生 `NewFlyout` 从按钮处打开材质面板；包含深/浅/系统、五种材质、系统强调色与颜色选择。改动即时生效并自动保存。`mygo.Theme.SetSource` 同步原生外观，系统颜色变化触发重绘。高对比度设置使用框架主题；常规网络设置保存不覆盖外观偏好。无原生窗口的布局测试使用 `ui.PopoverBase`。
- **材质**：`Settings.Material` 持久化 `none` / `mica` / `micaAlt` / `acrylic` / `liquidGlass`，分别调用 `VibrancyNone` / `Mica` / `Tabbed` / `Acrylic` / `Glass`。窗口创建时预留材质能力，实际启用后仅在 `c.Vibrancy()` 为真时透出背景；纯色、不支持的系统或降低透明度偏好均保持不透明背景。Windows 的 Liquid Glass 映射到 Acrylic，macOS 26 使用原生 Glass，旧版 macOS 使用框架的近似材质，Linux 使用纯色。
- **材质表面**：启用材质时根背景透明，侧栏、卡片和列表使用约 28% 不透明度的主题表面，不再用纯白/纯黑卡片盖住系统材质。用渲染像素 alpha 检查侧栏与主卡片；仅检查 DWM 枚举不足以验收这一项。
- **节点详情**：列表显示名称、协议、所属订阅、出口 IP 与延迟；窄窗口使用多行布局。单击选中更新右侧信息，不直接连接。连接动作在详情栏，编辑/删除位于“更多”弹窗；正在连接的节点需先断开才能删除。详情单独显示服务器地址/服务器 IP，并展示累计上传/下载、实测出口 IP 的地区、ASN、提供商、网络类型及数据源提供的信誉评分。
- **下载测速**：页面标题区区分延迟测速与当前所选节点的下载测速；列表和详情显示上次下载速度，进行中可看进度并停止。经指定节点访问 Cloudflare 下载源，单连接、正文阶段最多 8 秒 / 32 MiB，总超时 25 秒。最后成功速度、下载量、时长和时间持久化，重启直接读取，仅手动重测成功替换，失败保留旧记录；正文负载计入节点下载用量。详见 [下载测速实现与验证](./notes/node-download-speed-2026-10-28.md)。
- **数据真实性**：折线取自真实 Xray 采样，保留最近 60 秒、最多 120 点，以分组均值绘制概览；每节点累计字节跨会话保存，后台每分钟及断开/退出时落盘。出口 IP 由经指定节点的 HTTP 请求远端观测，固定调度到该节点，不受普通分流规则或环境代理影响，不重启或切换主连接。首次成功查询将 IP 和全部元数据按节点 ID 持久化，不自动过期；重启、同节点编辑和订阅刷新均复用，用户手动查询成功才完整替换。刷新或保存失败保留原记录，删除节点时清理。缺失字段不生成评分。API 密钥使用凭据存储，不放入普通配置。详见 [出口查询、持久化与真实代理测试](./notes/node-exit-ip-2026-10-28.md)。
- **订阅管理**：卡片显示配额、上下载、到期、更新状态；可编辑名称、链接、User-Agent、启用状态和自动更新间隔，也可删除来源并选择保留或删除节点。更新在后台执行，失败保留原节点；相同节点保留 ID/别名/收藏/流量，编辑或删除后旧响应不得覆盖新数据。
- **页面标题操作**：节点数量与测速、订阅数量与添加订阅位于各自页面标题行。添加订阅使用模态弹窗；空页面也不展开内嵌输入框。应用标题栏不承载这些页面操作。
- **弹窗材质**：实际应用的外观/菜单使用原生 Flyout，编辑/确认使用原生模态子窗口，每个窗口独立设置与主窗口一致的 Vibrancy。内容先设置主题，再清除根背景，透出 DWM / AppKit 材质；纯色或材质不可用时填充不透明表面。弹窗从自己的 UI Context 和快照渲染，关闭/隐藏父窗口时清理，订阅草稿链接在关闭时清空。无原生窗口的布局测试保留 28 DIP 模糊和约 94% / 96% 着色的后备，不能将该后备预览等同于系统材质。
- **弹窗期间父窗口材质**：Windows 在应用弹窗获焦期间临时子类化父窗口的 `WM_NCACTIVATE`，保留 DWM 激活外观；不改动 `WM_ACTIVATE` 或键盘焦点。弹窗失焦/关闭、关闭材质或父窗口销毁时释放。使用真实可见窗口和桌面合成截图比较验证，DWM 枚举与 API 返回成功不能替代视觉验收。详见 [复现与修复记录](./notes/ui-popup-activation-2026-10-28.md)。
- **弹窗尺寸**：按完成布局后的自然高度测量并调整原生内容区，只保留 16 / 20 DIP 内边距，消除固定高度造成的底部空白。异步读取和校验信息均可触发增高或收缩。长表单以父窗口可用空间为上限滚动，大窗口显示更多字段；模态窗保持中心，Flyout 保持按钮锚点。
- **主题令牌统一**：主窗口与弹窗共用中性深浅表面、悬停/按下态、边框、状态色、焦点、选区和滚动条。卡片采用 16 DIP 圆角、20 DIP 标准内边距，普通控件采用 10 DIP 圆角。强调色填色保留系统或用户选择，按钮前景与交互态一并检查可读性；自检与日志筛选不再单独使用固定颜色或另一套选择样式。
- **Geo 入口**：规则页显示规则库状态和内置路由，提供可编辑模板。局域网直连优先，自定义规则先于内置国内域名直连；缺少规则库时跳过含 Geo 条件的整条规则并标注等待。改变路由后重新连接生效。
- **日志一致性**：设置中的级别控制实际采集，保存后立即生效，日志页只进一步收窄。默认显示常见事件的中文说明，提供原文开关和双语搜索；文件与诊断保留原文。
- **动效**：页面切换用 `ui.Transition`，进度用 `ui.Motion`；必须尊重系统"减弱动态"设置（`ui` 已内建）。
- **数字排版**：延迟/速率用等宽字体避免跳动（`ui.RegisterFont` / 系统字体栈）。

反馈与验证见 [页面标题、Geo、日志与弹窗材质](./notes/ui-followup-2026-10-28.md) 和 [八项 UI 反馈处理](./notes/ui-feedback-2026-10-28.md)；上一轮历史记录见 [UI 重设计与代码 review](./notes/ui-review-2026-10-28.md)。本节替代早期布局、固定紫色和设置页外观入口的描述。

### 8.16 可访问性

- `ui` 内置无障碍树（`access.go`、`accessNode`、`accessibleRole`），所有控件自动进入树；我们只需保证**标签有意义**（`Field` 的 label、`Button` 文案、`Icon` 的替代文本）。
- 键盘：`ui` 自带焦点环、Tab 顺序、列表/表格方向键导航；快捷键用 `ui.Accelerator`（`⌘D`/`⌘O`/`⌘Q`）。
- 不使用颜色作为唯一信息：质量、状态、错误都同时有文字。
- 对比度：在 `ui.Theme` 令牌阶段校验（>= 4.5:1），并跟随系统"提高对比度"设置。

---

## 9. 数据与存储

### 9.1 数据目录：平台默认位置与用户自定义

**决定（2026-10-30，用户指定，取代 2026-10-27 的便携优先方案）**：应用产生的所有数据、以及 `geoip.dat` / `geosite.dat` 等运行时数据文件，**默认放在当前用户的标准数据目录**，不再依赖安装目录可写。便携使用仍受支持：在可执行文件旁放置 `portable` 空文件即可切回程序旁 `data/`。
用户也可以在设置页选择其他数据目录。自定义位置记录在**默认目录**的 `location.json` 中，而不是记录在数据目录自身，避免启动时出现“先读定位文件、再找数据目录”的循环依赖。

```
Windows: %LOCALAPPDATA%\vRay\
Linux:   ~/.config/vRay/
macOS:   ~/Library/Application Support/vRay/
便携:    <vRay 可执行文件所在目录>/data/
定位文件: <平台默认数据目录>/location.json

<数据目录>/
    ├── vray.json          # 节点、订阅、设置（store 的单文件）
    ├── secrets.enc        # 超大机密的密封文件（无钥匙串时）
    ├── effects.json       # 副作用记录，崩溃恢复用（§6.4.2）
    ├── logs/              # 内核与访问日志
    ├── geoip.dat          # 地理数据（geoip:xx 规则用）
    └── geosite.dat        # 域名数据（geosite:xx 规则用）
```

**为什么这样最合适**

1. **安装目录只读也能用**：`Program Files`、`/opt` 等位置无需写入权限。
2. **多用户隔离**：每个用户拥有自己的节点、订阅与凭据，符合平台习惯。
3. **避免漫游大文件**：Windows 使用 `%LOCALAPPDATA%` 而不是 `%APPDATA%`，约 28 MB 的 geo 数据不会被域账户漫游同步。
4. **保留便携能力**：`portable` 标记文件让便携包行为与旧版一致。
5. **解决 geo 数据查找**：启动内核前设**环境变量 `xray.location.asset=<数据目录绝对路径>`**，Xray 即可命中 `geoip.dat`/`geosite.dat`，无需改源码。

**实现约束**

- 路径一律由 `internal/paths` 计算，**其他包不得自己拼路径**。
- 开发态（`go run`）可执行文件在临时目录，此时 `data/` 落到**当前工作目录**，避免写进 `go-build` 缓存。
- 选择优先级从高到低：`VRAY_DATA`、开发态、`portable` 便携标记、`location.json` 自定义目录、平台默认目录。
- `VRAY_DATA` 环境变量可显式覆盖数据目录，优先级最高；开发态、便携模式和 `VRAY_DATA` 下设置页会说明目录已固定。
- 用户数据目录不可写时**回退**到可执行文件旁 `data/`；两者都不可写才报错。
- 首次切换到用户目录时，若旧 `<exe>/data/` 含有数据库、凭据、效果日志或 geo 数据，且新目录尚无数据库，自动合并复制旧目录（已有文件不覆盖、原目录保留），并在启动日志中提示。
- 用户在设置页选择新目录后，先原子写入 `location.json`，再通过 MyGO 的正常退出流程重启应用。下一次启动会在打开数据库、日志与凭据之前复制旧目录中的普通文件；已有文件不覆盖、中断后可重试、原目录始终保留。
- `location.json` 本身不进入数据目录；自定义目标目录不得与当前目录或平台默认目录互相包含，也不得已经含有 `vray.json`、`secrets.enc` 或 `effects.json`，以免递归复制或混合两套真实数据。
- “恢复默认目录”执行同一套待迁移流程。若默认目录仍保留第一次迁出前的旧数据，启动迁移会先把除 `location.json` 外的旧内容移到同级的 `vRay-backup-<时间戳>` 目录，再复制当前自定义目录；迁回完成后删除不再需要的 `location.json`，原自定义目录同样保留。
- `data/` 及子目录首次运行自动创建（`0700`）。

**geo 数据落地（配合 S9）**

- `geoip.dat`、`geosite.dat` 缺失时由应用后台下载并校验；发布包不携带约 28 MB 的运行时数据。
- 文件缺失时 `configgen` **不生成任何 `geoip:`/`geosite:` 规则**，并在诊断里提示"地理数据未安装"——降级而非崩溃。

### 9.2 文件清单（逻辑模型）

| 项 | 位置（数据目录下） | 说明 |
|---|---|---|
| 节点与设置 | `vray.json` | JSON 单文件，原子写；含 `schemaVersion` |
| 加密凭据（降级） | `secrets.enc` | AES-GCM，无系统钥匙串时使用 |
| 应用与内核日志 | `logs/vray.log` | 单个文件达到上限后轮转为 `vray.log.1` |
| 副作用记录 | `effects.json` | 崩溃恢复用（§6.4.2） |
| 地理数据 | `geoip.dat`、`geosite.dat` | 缺失时后台下载；`xray.location.asset` 指向数据目录 |
| 日志缓冲 | 内存环形 2000 行 | 日志页读取，不落盘 |

应用自身日志使用标准库 `log/slog`，控制台采用中文级别、毫秒时间戳和键值属性的单行格式
（例如 `2026-10-30 12:00:00.123 信息 代理已启动 模块=core`）。内核日志由
`internal/core/logs` 收集，内存保留最近 2000 行，文件超过上限后轮转。

**并发**：`store` 用单个 `sync.Mutex` 保护读改写，写入走"临时文件 + rename"的原子替换，避免半写文件。

---

## 10. 安全与隐私

| 面 | 措施 |
|---|---|
| 配置机密 | 生产模式配置通过 stdin 传给内核，不落盘；开发模式临时文件权限 `0600` 并在退出时删除 |
| 凭据存储 | 优先 `mygo.Secrets`（Keychain / Secret Service / Credential Manager）；超出 2560 字节 → 加密落盘；日志与诊断包脱敏 |
| 本机暴露面 | 入站默认仅 `127.0.0.1`；API 仅 `127.0.0.1` 随机端口；局域网共享需显式开启并提示风险 |
| 订阅拉取 | 仅 HTTPS（允许用户显式解除 HTTP 限制）；校验 Content-Length 上限（10 MB）；不执行订阅中的任意脚本/规则表达式 |
| 内核完整性 | 构建时校验 SHA-256 并写入清单，运行时启动前校验 `resources/bin/xray` 哈希（防本地替换，用于自更新后的自检） |
| 更新 | MyGO 签名更新（`publicKey`），失败或签名不符拒绝安装 |
| helper | 代码签名校验 + 命令白名单 + 审计日志（§6.6） |
| 遥测 | 默认零遥测；崩溃上报需用户同意，且只上传脱敏堆栈 |
| 依赖 | 固定内核与 MyGO 版本；`go.sum` 校验；每版本跑许可证扫描，输出 `../THIRD_PARTY_NOTICES.md` |

---

## 11. 测试策略

### 11.1 分层

| 层 | 范围 | 工具 | 门槛（DoD） |
|---|---|---|---|
| 单元 | `suburl` 解析、`configgen`、`routesvc`、`dnssvc`、`prober` 评分、`store` 迁移 | `go test ./...` | 行覆盖 ≥ 80%（`configgen` ≥ 95%），无网络依赖 |
| 黄金测试 | 输入 `Profile+Settings` → 生成的 `config.json` 快照 | `testdata/golden/*.json` + `-update` | 任一生成逻辑改动必须显式更新快照 |
| 进程内集成 | 用 `core.LoadConfig` 校验生成配置（等价 `xray -test`，无需子进程） | `go test -tags integration` | 所有黄金配置校验通过 |
| 视图测试 | **`ui.NewTester`**：无窗口构建视图、点击、输入、断言 | `go test ./internal/ui` | 每个页面的关键交互各一条；CI 可直接跑 |
| E2E（内网） | 本进程内起两级 Xray（server/客户端）跑真实回环流量 | `go test -tags e2e` 或本地脚本 | 连接/断开/切换/断线重连 全绿 |
| 手工矩阵 | 见 §11.3 | — | 每个里程碑执行一次 |

> 原生 UI 的测试成本比 Web 前端低得多：`ui.NewTester` 是纯 Go 的，无需浏览器、无需 Playwright，CI 上直接跑。

### 11.2 关键测试用例（节选）

| ID | 用例 | 断言 |
|---|---|---|
| CG-01 | `vless://` 全参数（REALITY+Vision+XHTTP） | 生成 `outbound` 各字段正确；`LoadConfig` 通过 |
| CG-02 | 缺 `pbk` 的 REALITY 链接 | 返回 Diagnostic（非 panic），不生成配置 |
| CG-03 | TUN 模式 | `in-tun.port == 0`；含 `autoOutboundsInterface`；含私网直连规则；DNS 上游为 IP |
| CG-04 | 系统代理模式 | 仅含 `in-socks`；端口不冲突（重复 Build 两次端口不同） |
| CG-05 | 无 IPv6 环境 | 不生成 IPv6 路由，且 `dns` 不含仅 AAAA 上游 |
| ENG-01 | `StartInstance` 用黄金配置启动 | 成功；`GetSysStats().Uptime > 0`；`Close()` 后端口释放 |
| ENG-02 | **Close 后再次 StartInstance**（M0 必须验证） | 干净启动、无 goroutine 泄漏、无端口占用残留 |
| ENG-03 | 畸形配置 | `LoadConfig` 返回错误 → `Problem.CONFIG_INVALID`，不进入 Starting |
| ENG-04 | 内核调用 panic（注入） | `recover()` 捕获 → `Problem.CORE_PANIC`，UI 仍可交互 |
| ENG-05 | 连续 10 次 Start/Stop | goroutine 净增 ≤ 10，RSS 无单调上升 |
| UI-01 | 首页：点击主按钮 | 视图测试断言调到 `ToggleConnection`；`Phase` 变化后按钮文案随之改变 |
| UI-02 | 节点编辑：REALITY 缺公钥 | 保存被禁用 + 错误文案出现在"公钥"字段 |
| UI-03 | 规则页：TokenField 增删 | 规则数据模型同步；保存后编译结果符合预期 |
| UI-04 | CrychicUI 组件与 mygo 版本混用 | 编译通过 + 窗口测试构建成功（防止升级 mygo 后 CrychicUI 破裂） |
| WIN-01 | 自绘标题栏为默认 | 窗口无系统标题栏；**保留阴影、圆角、四边缩放**；`─ □ ✕` 均可用；双击标题栏最大化 |
| WIN-02 | 标题栏留白与拖动 | 状态文字不被按钮遮挡；拖动标题栏移动窗口；`HideWindowButtons` 时 `c.TitleBar()` 为 0 且不依赖它 |
| TRAY-01 | 托盘创建 + 菜单 | `NewTray` 成功；菜单项"打开主窗口/连接/退出"可点击 |
| TRAY-02 | 托盘速率标题 | `SetTitle` 更新不导致菜单频繁重建；数字宽度稳定（figure space） |
| BG-01 | 关窗后后台运行 | `OnClose` 拦截 + `Hide` 后进程存活 ≥ 3 s，连接与采样不中断（本机已实测通过） |
| BG-02 | 真退出路径 | 托盘"退出"触发 `OnBeforeQuit` → 走 §7.3 还原 → 进程退出；无残留代理/路由 |
| RULE-01 | `geosite:cn` + 自定义优先 | 规则顺序与 `ruleTag` 正确 |
| RULE-02 | 进程规则在 Linux | 明确提示"不支持"而非静默失效 |
| DNS-01 | DoH=`https://1.1.1.1/dns-query` + TUN | 内核启动成功（验证无回环） |
| DNS-02 | 无 systemd-resolved 的 Linux | DNS 接管降级，界面出现"可能泄漏"提示 |
| PROBE-01 | 50 节点并发测速 | 完成 < 20 s（不达标则放宽到 30 s）；取消 500 ms 内停止 |
| SEC-01 | 订阅含超长/畸形行 | 部分成功，失败行逐条报告 |
| SEC-02 | 诊断包 | 不含 UUID/密码/订阅 URL 明文 |

### 11.3 平台手工测试矩阵

| 平台 | 版本 | 架构 | 必测 |
|---|---|---|---|
| macOS | 12 / 13 / 14 / 15 | arm64 + Intel | 授权、公证、utun、DNS 还原、托盘模板图标、**内嵌内核在 hardened runtime 下能否建 utun** |
| Windows | 10 21H2 / 11 | x64 + arm64 | Wintun（`wintun.dll` 架构匹配）、WFP、系统代理还原、NSIS 安装/卸载残留 |
| Linux | Ubuntu 22.04/24.04、Fedora 40、Arch | x64 + arm64 | polkit、resolved/无 resolved、`install.sh`、`.deb` 卸载清理、**无 GTK 依赖时的报错是否清晰** |

### 11.4 每个里程碑的完成定义（DoD）

- M0：ENG-01～ENG-05 全绿（含"Close 后能否重启"这一关键结论）；体积达到目标区间；三平台各一条 PoC 通过（CG-03）。
- M1：单元 + 黄金 + 视图测试全绿；M1 功能项手工矩阵通过；无 P0/P1 缺陷。
- M2：TUN 与 DNS 用例（CG-03/DNS-01/DNS-02/SEC-02）全绿；三平台各完成 1 次"异常后恢复"演练。
- M3：三平台安装→连接→更新→卸载 全链路通过；诊断包内容审计通过。

---

## 12. 构建、分发与更新

### 12.1 构建流水线

```mermaid
flowchart LR
    A[git tag v1.0.0] --> B["fetch-wintun：下载并校验 wintun.dll<br/>（仅 Windows，架构匹配）"]
    B --> C["go vet ./... （三平台交叉）"]
    C --> D["go build -trimpath -ldflags '-s -w'<br/>（内嵌内核，无前端构建步骤）"]
    D --> E["mygo build -platform<br/>darwin/universal,windows/amd64,windows/arm64,linux/amd64,linux/arm64"]
    E --> F[签名 + 公证（macOS）/ 签名（Windows）]
    F --> G[打包 dmg / NSIS / deb + tar.gz]
    G --> H[mygo build -upload（更新清单 + 增量）]
    H --> I[GitHub Release]
```

脚本职责（`scripts/`）：
- `fetch-wintun.sh|ps1`：下载官方预签名 `wintun.dll`，校验 SHA-256，放进 `resources/windows-<arch>/`。
- `verify-notices.sh`：确认 `../THIRD_PARTY_NOTICES.md` 里的 Xray-core 版本与 `PinnedXray` 一致（MPL-2.0 合规）。
- `check-size.sh`：对比上一版本产物体积，增幅 > 3 MB 时在 CI 里告警（防止无意中导入巨型依赖）。

> 与旧流程相比少了三步：`bun install`、`bun run build:web`、`go generate`（生成 TS 客户端）。因为没有前端了。

### 12.2 产物清单

| 平台 | 产物 |
|---|---|
| macOS | `vRay.app`（universal；内核已内嵌，`Contents/Resources/` 只有 `vray-helper` 与图标）、`vray-1.0.0.dmg` |
| Windows | `vRay.exe`（内嵌内核；同目录 `wintun.dll`）+ `vray-setup-1.0.0-amd64.exe`（NSIS） |
| Linux | `vray`（内嵌内核）、`vray.desktop`、`vray.png`、`vray_1.0.0_amd64.deb`（含 polkit 策略与 helper）、`tar.gz` + `install.sh` |

### 12.3 更新

- `updates: { publicKey, github: "sbgayhub/vray", tagPrefix: "v", deltas: 3 }`。
- 更新前钩子：在 updater 的"重启并安装"之前执行 §7.3 的断开与还原流程（保证不留残留代理/路由）。
- 崩溃率护栏：新版本发布 48 h 内若崩溃率 > 1%，通过 `tagPrefix` 回滚指向上一版本。

### 12.4 卸载清理

- macOS：`Scripts` 卸载脚本删除 `~/Library/Application Support/vRay`（询问）。
- Windows：NSIS 卸载时结束进程、清理开始菜单项、可选保留用户数据。
- Linux：`postrm` 移除 polkit 策略与 helper；`purge` 时删除 `~/.config/vRay`。

### 12.5 内核升级流程（内嵌特有）

因为内核是编译进来的，升级内核 = 发布新版本，因此要格外谨慎：

1. `go get github.com/xtls/xray-core@vX.Y.Z` 并更新 `PinnedXray`。
2. 跑**全部**配置黄金测试 + `LoadConfig` 集成测试（上游 schema 可能变动）。
3. 跑 ENG-01～ENG-05（尤其"Close 后重启"是否仍干净）。
4. 记录产物体积变化；超过阈值需说明原因。
5. 发布说明中列出内核版本与变更点；`../THIRD_PARTY_NOTICES.md` 同步更新。

---

## 13. 可观测性与诊断

| 数据 | 采集 | 用途 |
|---|---|---|
| 连接阶段耗时（预检/启动/接管网络/首帧） | 客户端埋点（本地） | 优化 G1 指标 |
| 内核重启次数、内存、GC | `StatsService.GetSysStats` | 稳定性与泄漏监控（本地展示） |
| 失败归因码 | `Problem.Code` | 统计 TOP 失败原因（用户可选上报） |
| 规则命中分布 | 日志解析聚合 | 优化默认模板 |
| 测速历史 | `probe_results` | 质量趋势与自动选优 |

**`Problem.Code` 枚举**（UI 提示文案与帮助链接的键）：`CONFIG_INVALID`、`CORE_START_FAILED`、`CORE_NOT_READY`、`CORE_PANIC`、`CORE_API_BROKEN`、`PERMISSION_DENIED`、`HANDSHAKE_TIMEOUT`、`TLS_ERROR`、`DNS_FAILURE`、`PORT_IN_USE`、`TUN_SETUP_FAILED`、`ROUTE_RESTORE_FAILED`、`SUBSCRIBE_HTTP_ERROR`、`SUBSCRIBE_PARSE_EMPTY`。

---

## 14. 附录：接口契约与配置示例

### 14.1 生成的配置（TUN + REALITY，节选）

```jsonc
{
  "log": { "loglevel": "warning" },
  "api": { "tag": "api", "services": ["HandlerService","LoggerService","StatsService","RoutingService","ObservatoryService"] },
  "stats": {},
  "policy": {
    "levels": { "0": { "statsUserUplink": true, "statsUserDownlink": true } },
    "system": { "statsInboundUplink": true, "statsInboundDownlink": true,
                "statsOutboundUplink": true, "statsOutboundDownlink": true }
  },
  "inbounds": [
    {
      "tag": "in-tun",
      "port": 0,
      "protocol": "tun",
      "settings": {
        "name": "utun7",
        "mtu": 1500,
        "gateway": ["172.19.0.1/30"],
        "autoSystemRoutingTable": ["0.0.0.0/0", "::/0"],
        "autoOutboundsInterface": "en0"
      },
      "sniffing": { "enabled": true, "destOverride": ["http", "tls", "quic"], "routeOnly": false }
    },
    {
      "tag": "api-in",
      "listen": "127.0.0.1",
      "port": 45123,
      "protocol": "dokodemo-door",
      "settings": { "address": "127.0.0.1" }
    },
    {
      "tag": "in-dns",
      "listen": "127.0.0.1",
      "port": 5353,
      "protocol": "dokodemo-door",
      "settings": { "address": "1.1.1.1", "port": 53, "network": "tcp,udp" }
    }
  ],
  "outbounds": [
    {
      "tag": "proxy",
      "protocol": "vless",
      "settings": {
        "vnext": [{
          "address": "jp1.example.com",
          "port": 443,
          "users": [{ "id": "<uuid>", "flow": "xtls-rprx-vision", "encryption": "none" }]
        }]
      },
      "streamSettings": {
        "network": "tcp",
        "security": "reality",
        "realitySettings": {
          "serverName": "www.microsoft.com",
          "fingerprint": "chrome",
          "publicKey": "<pbk>",
          "shortId": "abcd",
          "spiderX": "/"
        }
      },
      "mux": { "enabled": true, "concurrency": 8, "xudpConcurrency": 8, "xudpProxyUDP443": "reject" }
    },
    { "tag": "direct", "protocol": "freedom", "settings": { "domainStrategy": "UseIPv4v6" } },
    { "tag": "block",  "protocol": "blackhole", "settings": {} }
  ],
  "routing": {
    "domainStrategy": "AsIs",
    "rules": [
      { "type": "field", "ruleTag": "rule-1", "ip": ["geoip:private"], "outboundTag": "direct" },
      { "type": "field", "ruleTag": "rule-2", "domain": ["geosite:category-ads-all"], "outboundTag": "block" },
      { "type": "field", "ruleTag": "rule-3", "domain": ["domain:corp.example.com"], "outboundTag": "direct" },
      { "type": "field", "ruleTag": "dns-in", "inboundTag": ["in-dns"], "outboundTag": "direct" }
    ]
  },
  "dns": {
    "servers": [
      { "address": "https://1.1.1.1/dns-query", "domains": [] },
      "1.1.1.1"
    ]
  },
  "observatory": {
    "subjectSelector": ["proxy"],
    "probeUrl": "https://www.gstatic.com/generate_204",
    "probeInterval": "30s",
    "enableConcurrency": true
  }
}
```

> 注：`gateway` 中的 `172.19.0.1/30` 为示例网段；实现时从 `10.0.0.0/8` 等私网里挑一个未占用网段，macOS 上该值决定 utun 的点对点地址，必须与系统已有网段不冲突（`ifconfig`/`netstat -rn` 检查后再定）。

### 14.2 系统代理模式生成的 `inbounds`

```jsonc
"inbounds": [
  {
    "tag": "in-socks",
    "listen": "127.0.0.1",
    "port": 2080,
    "protocol": "mixed",
    "settings": { "auth": "noauth", "udp": true, "ip": "127.0.0.1" },
    "sniffing": { "enabled": true, "destOverride": ["http", "tls", "quic"] }
  }
]
```

### 14.3 `State` 示例（视图渲染输入）

```json
{
  "version": 1042,
  "phase": "connected",
  "mode": "tun",
  "activeId": "01JABCD…",
  "since": "2026-10-20T10:11:12Z",
  "traffic": { "upBps": 2516582, "downBps": 19503513, "totalUp": 123456789, "totalDown": 987654321 },
  "tun": { "name": "utun7", "routesInstalled": true, "dnsHijacked": true, "dnsMode": "doh" },
  "core": { "version": "26.3.27", "embedded": true, "goroutines": 46, "rssBytes": 41943040 },
  "problem": null
}
```

### 14.4 原生视图骨架（可直接开工的最小实现）

```go
package main

import (
    "github.com/egoist/mygo"
    "github.com/egoist/mygo/ui"
    "github.com/sbgayhub/vray/internal/app"
    vui "github.com/sbgayhub/vray/internal/ui"
)

func main() {
    svc, err := app.New()          // 打开 store、读设置、校验残留副作用
    if err != nil { panic(err) }
    root := vui.NewRoot(svc)

    mygo.App.WhenReady(func() {
        w := mygo.NewWindow(mygo.WindowOptions{
            Title:    "vRay",
            Width:    960,
            Height:   640,
            MinWidth: 760, MinHeight: 520,
            Content:  ui.View(root.View),      // ← 原生 UI，无 URL / 无 WebView
        })
        vui.InstallTray(svc, w)                // 托盘图标 + 菜单
    })
    if err := mygo.App.Run(); err != nil { panic(err) }
}
```

### 14.5 术语表

| 术语 | 含义 |
|---|---|
| Profile | 一条节点（= 一个 outbound 的完整描述） |
| Source / 订阅 | 一个 HTTP(S) 地址，返回多条 Profile |
| RuleSet / 规则集 | 某 Profile 关联的分流规则集合 |
| Mode | 系统代理 / TUN / 直连 |
| Effects | 我们对系统做的可逆修改（代理、路由、DNS） |
| Helper | 特权辅助程序 `vray-helper`（仅 TUN 模式，macOS/Linux） |
| Engine | `internal/core` 里的内核实例管理器，持有 `*xray.Instance` |
| State | 跨线程共享的只读快照，驱动原生 UI 重绘 |
| View | `func(c *ui.Context)`，每帧在主线程执行的界面函数 |
