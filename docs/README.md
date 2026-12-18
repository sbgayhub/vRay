# vRay 文档

用 **MyGO**（窗口/托盘/系统集成）+ **CrychicUI**（1500 组件原生 UI 库）+ **内嵌 Xray-core**（Go 库，非子进程）构建的跨平台 Xray 客户端。技术与关键结论均为本机实测。

| 文档 | 读者 | 内容 |
|---|---|---|
| [产品规划](./01-product-plan.md) | 决策者 | 定位、技术选型实测结论（§2.3）、竞品差异、版本功能范围、里程碑、指标、风险 R1–R14 |
| [详细设计](./02-detailed-design.md) | 设计与评审 | 实测记录（§1.3）、单进程架构、CrychicUI 评估（§4.1.1）、`distro/all` 专题（§4.3.1）、自绘标题栏/托盘/后台（§4.4.0）、模块设计、Xray 集成、7 张流程图、16 节 UI 线框 + 组件映射、测试、构建分发 |
| [实现计划](./03-implementation-plan.md) | **实现 agent** | 铁律、环境基线、14 条坑位清单、S0–S11 阶段任务（含验收命令与 DoD）、任务跟踪表、阻塞升级路径 |

## 已确认的技术结论（均经本机实测）

| # | 结论 | 证据 |
|---|---|---|
| 1 | **UI 用原生控件，不用 WebView** | MyGO 原生 UI 示例编译 13.9 MB、窗口正常运行（79 MB） |
| 2 | **UI 库采用 CrychicUI** | `go get` 成功；与 mygo v0.7.1 混编编译通过、运行正常（82.6 MB） |
| 3 | **xray-core 可作为库内嵌** | `core.StartInstance` 在宿主进程内启动（`Xray 26.3.27 started`，pid 一致）；`Close()` 幂等、端口即释 |
| 4 | **自绘标题栏（不用系统标题栏）** | `TitleBarHidden` + `HideWindowButtons: true`：保留阴影/圆角/四边缩放，按钮全自绘（实测 `WINDOW_OK`） |
| 5 | **系统托盘 + 关窗后台运行** | `TRAY_OK` → `HIDDEN` → `ALIVE_AFTER_HIDE` |
| 6 | **不用 `distro/all`** | 它是 48 个包的注册清单；改用自建 `internal/core/distro` 裁剪体积 |

## 快速导读

- **要开始写代码**：先读 [实现计划](./03-implementation-plan.md) 的 §0 铁律与 §2 坑位清单，再从 S0 开始。
- 做什么 / 为什么：规划 §1–§3、§6
- 怎么实现：设计 §2 架构 → §4.1.1 UI 库 → §5 模块 → §6 Xray 集成
- 长什么样：设计 §8（线框图 + CrychicUI 包对照表）
- 风险在哪：规划 §9（R1 特权辅助、R2 TUN 回环、R9 无进程隔离、R13 自绘标题栏取舍、R14 UI 库版本约束）

## 实作笔记（`notes/`）

每个阶段完成后写下的实测结论与取舍。读代码前先读对应的那一篇，能省掉重复踩坑。

| 笔记 | 内容 |
|---|---|
| [home-layout-2026-10-29.md](./notes/home-layout-2026-10-29.md) | 侧栏折叠、首页统一列对齐、卡片标题图标操作与紧凑布局，多宽度及真实持续流验证 |
| [home-controls-2026-10-29.md](./notes/home-controls-2026-10-29.md) | 首页订阅更新、手动 GC、出站/代理方式卡片，节点和连接检索移入页面标题，真实路由与持续流验证 |
| [home-dashboard-2026-10-29.md](./notes/home-dashboard-2026-10-29.md) | 参考 FlClash 重做首页：独立速率曲线、代理控制、订阅额度、节点质量、实际内存与运行统计，按需采样及原生 VLESS 验证 |
| [live-connections-2026-10-29.md](./notes/live-connections-2026-10-29.md) | 实时连接列表、TCP/UDP 筛选搜索、实际出口和流量、生命周期清理与真实 VLESS/MUX/UDP 验证 |
| [memory-2026-10-28.md](./notes/memory-2026-10-28.md) | 代理内存检查：Geo 重复加载、统计连接释放、日志分配与清空、后台采样、真实链路内存采样 |
| [node-download-speed-2026-10-28.md](./notes/node-download-speed-2026-10-28.md) | 经指定节点下载测速、进度与停止、速度持久化及重启复用，真实代理链路和流量统计验证 |
| [node-exit-ip-2026-10-28.md](./notes/node-exit-ip-2026-10-28.md) | 经指定节点查询出口 IP 和元数据，首次成功持久化、重启复用和仅手动更新，真实代理链路验证 |
| [ui-taskbar-icon-2026-10-28.md](./notes/ui-taskbar-icon-2026-10-28.md) | 内嵌应用图标并在主窗口首次显示前设置，真实任务栏启动/恢复/最小化检查 |
| [ui-popup-activation-2026-10-28.md](./notes/ui-popup-activation-2026-10-28.md) | 弹窗获得焦点时保留父窗口材质外观，失焦/关闭释放，移除父窗口暗色覆盖层 |
| [ui-theme-fit-2026-10-28.md](./notes/ui-theme-fit-2026-10-28.md) | 原生弹窗按内容收缩/增高、长表单可用空间、全页面及弹窗主题和交互状态统一 |
| [ui-followup-2026-10-28.md](./notes/ui-followup-2026-10-28.md) | 第二组六项反馈：页面标题操作、订阅模态导入、Geo 模板及优先级、中文日志、统一日志级别和弹窗模糊材质 |
| [ui-feedback-2026-10-28.md](./notes/ui-feedback-2026-10-28.md) | 八项用户反馈：材质真正透出、标题栏外观面板、实时图表、节点详情、订阅编辑删除更新 |
| [ui-review-2026-10-28.md](./notes/ui-review-2026-10-28.md) | 代码审查修复、CrychicUI 重设计、三种主题与五种材质、原生 DWM 验证 |
| [s1-baseline.md](./notes/s1-baseline.md) | 内嵌内核最小闭环、体积基线、`Close` 后可重复启动 |
| [s3-configgen.md](./notes/s3-configgen.md) | 配置生成器：9 协议 × 传输黄金用例、空规则坑、DNS 端口坑 |
| [s3.5-geo.md](./notes/s3.5-geo.md) | geo 数据：源、首次下载、`xray.location.asset`、无数据时的降级规则 |
| [s5-s7-app.md](./notes/s5-s7-app.md) | State/Service 并发规则、UI 骨架、端到端真实内核测试 |
| [s7-nodes-sources.md](./notes/s7-nodes-sources.md) | 节点列表（虚拟化、搜索、空态）与订阅页（导入反馈）的取舍 |
| [s4-s5-stats.md](./notes/s4-s5-stats.md) | 统计 API：为何不用 bufconn、计数器四段名、速率算法、真流量验证 |
