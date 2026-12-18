# S5 / S7-1 实测记录：状态层、服务层与首页

> 对应 [实现计划](../03-implementation-plan.md) S5、S7-1。Windows 11 x64，Go 1.27.3，`CGO_ENABLED=0`，
> xray-core `v1.260327.0`，mygo `v0.7.1`。

## 结果

| 项 | 结果 |
|---|---|
| `internal/app` 测试 | **15 项全绿**（含 1 项端到端真启动内核） |
| `internal/paths` 测试 | 4 项全绿 |
| `internal/ui` 测试 | 5 项全绿（含首页按钮、失败展示、geo 告警） |
| 全项目 `go build` / `go vet` / `go test -count=1` | 通过 |
| 裁剪体积 | **37.06 MB**（未裁剪 52.80 MB） |
| 实跑 | 窗口正常，**73.4 MB**，`data/` 正确创建于应用同目录 |

## 端到端：第一次真正跑通

`TestEndToEndWithRealEngine` 用的是**真实的 `internal/core.Engine`**（不是 fake）：

1. 真 Xray 在进程内启动 → 日志 `Xray 26.3.27 started`
2. 混合入站真的在监听 → 测试用 TCP 连接验证
3. `Disconnect()` 后端口真的释放 → 轮询验证

这是整个项目第一次验证"按钮 → 内核 → 端口"的完整链路。

## 被真实运行抓出的 3 个真 bug（都是配置生成的问题）

| # | 现象 | 根因 | 修正 |
|---|---|---|---|
| 1 | `app/router: this rule has no effective fields` | 末尾生成了**无匹配条件**的兜底规则 `{Type:"field", OutboundTag:"proxy"}` | 删除。Xray 默认就走第一个 outbound，无需兜底规则 |
| 2 | 同上 | 用户规则为空时（无域名/IP/端口）仍生成规则 | 空规则改为**跳过 + warning 诊断**，不再阻断构建 |
| 3 | `listen udp 127.0.0.1:5353: bind: ... forbidden` | DNS 入站端口写死 5353，与已占用端口冲突 | DNS 与 API 端口改为**连接时选空闲端口** |

**这 3 个都只在真启动时暴露**——纯字符串金标准测不出来，因为生成的 JSON 语法完全合法。
这也是为什么 S3 之后必须做这一步：`LoadConfig` 能过，不代表 `Start` 能过。

顺带修复：`Diagnostic` 增加了 `Severity` 字段，区分 `error`（阻止构建）与 `warning`（降级但有可用配置）。

## `data/` 目录（按需求实现）

```
vray.exe
data/
├── vray.json     ← 节点、订阅、设置
├── logs/
└── cache/
```

实测在应用同目录正确创建。`geoip.dat`/`geosite.dat` 也在这里（由 `xray.location.asset` 指向）。

## 并发安全（替代 -race 的约束落实）

按计划 §4 的豁免条款，逐条落实：

| 约束 | 落实情况 |
|---|---|
| State 读写全在锁内 | `sync.RWMutex`，`Update` 写、`Snapshot` 读 |
| `Snapshot()` 返回深拷贝 | 切片 `append` 复制、`Problem` 值复制；**有测试 `TestSnapshotIsACopy` / `TestSnapshotCopiesProblem` 固定** |
| 视图只读 Snapshot | `View` 每帧取一次快照，不碰 Service 内部字段 |
| Engine 串行调用 | `Service.mu` 保护 `connectLocked`，Connect/Disconnect 互斥 |
| 并发包有反复调用用例 | `TestToggle` 连续切换；`TestConnectReturnsImmediately` 验证非阻塞 |

## 已知问题

**体积 37.06 MB**，比 S1 的 10.71 MB 大——因为 S1 的 engine 只是最小实现，现在真正链接了 `xray-core`。
仍接近 30 MB 目标，但已超标。S10 需要重新评估：
- 用 `-gcflags` 或最小注册集进一步裁剪；
- 或接受 35–40 MB（对代理工具仍属正常，v2rayN 同类也要 30 MB+）。

**未做**：统计采样（S5-4）。`Traffic` 字段与展示位已就绪，但尚未接 `StatsService`；
S4 的 apiclient 完成后一并接上。

## 标题栏按钮的两轮返工

### 第一轮：按钮完全看不见

最小化/最大化/关闭**一个都没显示**，但日志证明 `windowButtons` 每帧都在跑、`r.win` 也不是 nil。

根因在 mygo 的 API：

```go
// Label names the element for assistive technology and for finding it in
// tests, when its text does not.
func (e *node) Label(s string) *node { e.label = s; return e }
```

`Label` **只设置无障碍名称，不绘制任何东西**。原来三个按钮是 `ui.ButtonBase(c).Label("─")`，屏幕上就是三个空盒子——有位置、能点、完全看不见。

### 第二轮：改成了字，但比系统自带的还丑

第一轮改成放 `ui.Text(c, "─")` 之后按钮能看见了，但 `─ □ ✕` 是 Unicode 制表符，粗细、基线、字面大小各自为政，三个凑在一起对不齐，比 Windows 原生标题栏差得远。

最终方案：自己画 SVG（见 [captions.go](../../internal/ui/captions.go)）。关键是**尺寸与描边要按像素设计**，不能拿 24×24 的通用图标缩放：

| | CrychicUI / Lucide | 本项目 captions.go |
|---|---|---|
| 画布 | 24×24 | 10×10 |
| 描边宽度 | 2（占画布 1/12） | 1（占画布 1/10）|
| 线帽 | `round` | 方头 |
| 坐标 | 整数 | 落在半像素（`2.5`），渲染后压在单像素上 |

10px 下把 Lucide 图标直接缩小，线会变粗且发虚——这正是自定义标题栏「一眼不像原生」的原因。

### 按钮尺寸也对齐原生

```go
const (
    captionWidth  = 46
    captionHeight = 36
)
```

无圆角、撑满标题栏高度、一直贴到窗口右上角（标题栏 `Padding(0, 0)`，只在品牌那一侧留内边距）。关闭按钮悬停填红 `ui.RGB(196, 43, 28)`，其余按钮填 `t.SurfaceHover`。

### 验证

真机逐个点击：最小化 → `IsIconic=True`；最大化 → `IsZoomed=True`；关闭 → 进程退出。

| 测试 | 锁住什么 |
|---|---|
| `TestCaptionGlyphsRender` | 四个 SVG 都能解析，且**真的画出了像素**（`hasInk` 扫整帧） |
| `TestCaptionButtonKeepsAccessibleName` | `Label` 的无障碍名称仍在 |
| `TestCaptionButtonHoverFills` | 关闭悬停为红、其余为主题 hover 色（颜色从同一 theme 取，不写死浅色值） |

### 教训

1. mygo 里带 `Base` 后缀的组件都不带外观，`Label` 只影响无障碍与测试查找，**可见内容要自己放子元素**。
2. 小尺寸图标不要用通用图标集缩放，要按目标像素尺寸重画描边与坐标。
3. `Tester.Move` 能触发 hover，但 Win32 侧用 `SetCursorPos` 移动的指针不一定产生 hover 事件——**悬停效果靠 Tester 测，点击效果靠真机测**。
