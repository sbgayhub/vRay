<p align="center">
  <img src="resources/icon.png" width="96" alt="vRay icon">
</p>

<h1 align="center">vRay</h1>

<p align="center">
  基于 MyGO + CrychicUI 构建，并将 Xray-core 直接嵌入进程的桌面客户端。
</p>

<div align="center">

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/vray)

[![CI](https://github.com/sbgayhub/vray/actions/workflows/ci.yml/badge.svg)](https://github.com/sbgayhub/vray/actions/workflows/ci.yml) ![Go 1.27.5](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go) ![Native UI](https://img.shields.io/badge/UI-Native-2563EB) ![Embedded Xray](https://img.shields.io/badge/Xray-Embedded-16A34A) [![License: MIT-NC](https://img.shields.io/badge/License-MIT--NC-blue.svg)](https://github.com/the-shop/mitnc/blob/main/LICENSE)

</div>

## 界面预览

### 首页：主题与窗口材质

<p align="center">
  <a href="docs/images/readme-home-themes.png"><img src="docs/images/readme-home-themes.png" alt="vRay 首页五等分对照：从左到右依次为浅色纯色、云母、深层云母、亚克力与深色纯色"></a>
</p>

<details>
<summary>查看更多界面截图</summary>

<p align="center">
  <a href="docs/images/readme-nodes-list.png"><img src="docs/images/readme-nodes-list.png" alt="vRay 节点页（合成数据）：节点列表、出口地址、最近 10 次延迟迷你图与下载速度"></a>
</p>
<p align="center">
  <a href="docs/images/readme-nodes-detail.png"><img src="docs/images/readme-nodes-detail.png" alt="vRay 节点详情抽屉（合成数据）：出口 IP、国家地区、ASN 与运营商、延迟迷你图与连接参数"></a>
</p>
<p align="center">
  <a href="docs/images/readme-policies.png"><img src="docs/images/readme-policies.png" alt="vRay 策略页（合成数据）：策略组列表、当前出口、成员节点与选路方式"></a>
</p>
<p align="center">
  <a href="docs/images/readme-rules.png"><img src="docs/images/readme-rules.png" alt="vRay 规则页（合成数据）：场景出口分流、Geo 规则库、路由模拟测试与规则列表"></a>
</p>
<p align="center">
  <a href="docs/images/readme-sources.png"><img src="docs/images/readme-sources.png" alt="vRay 订阅页（合成数据）：订阅统计与订阅卡片"></a>
</p>
<p align="center">
  <a href="docs/images/readme-connections.png"><img src="docs/images/readme-connections.png" alt="vRay 连接页（合成数据）：活动连接列表、进程追踪与连接详情"></a>
</p>
<p align="center">
  <a href="docs/images/readme-logs.png"><img src="docs/images/readme-logs.png" alt="vRay 日志页（合成数据）：级别过滤、原始日志开关与日志列表"></a>
</p>
<p align="center">
  <a href="docs/images/readme-settings.png"><img src="docs/images/readme-settings.png" alt="vRay 设置页（合成数据）：设置分类、代理接管与本地监听、桌面窗口与开机启动"></a>
</p>

</details>

## 特性

- **单进程运行**：Xray-core 以内嵌 Go 库方式启动，无需额外内核文件、IPC 或本地管理进程。
- **原生桌面体验**：MyGO 原生窗口、自绘标题栏、系统托盘、深浅主题与多种窗口材质，没有 WebView 和前端构建链。
- **Xray 出站与传输能力**：配置生成和内嵌内核支持 VLESS、VMess、Trojan、Shadowsocks、Hysteria2、MASQUE、WireGuard、SOCKS、HTTP 出站；传输覆盖 TCP/raw、WebSocket、gRPC、HTTPUpgrade、XHTTP、mKCP、Hysteria、MASQUE 等，并支持 REALITY、Vision、uTLS、ECH、ML-DSA-65、Mux/XUDP、链式 `DialerProxy` 与 TCP Fragment、UDP Noise/Hop、Salamander、Sudoku 等选项。
- **导入路径支持不同**：分享链接与纯文本/Base64 订阅支持 VLESS、VMess、Trojan、Shadowsocks、Hysteria2、MASQUE、WireGuard、SOCKS、HTTP；Clash YAML 订阅当前只导入 VLESS、VMess、Trojan、Shadowsocks、Hysteria2 及 `select`、`url-test`、`fallback`、`load-balance` 策略组。订阅支持定时更新、拉取方式、包含/排除正则与刷新后自动测速/查出口；不实现完整 Clash 配置执行器、`proxy-providers`、`rule-providers` 或脚本。
- **策略组与可解释路由**：支持手动选择、最低延迟、最稳负载、故障转移和负载均衡策略组，以及内置场景出口分流；出站支持规则、全局、直连三种方式，规则可按域名、IP、端口、进程、网络与来源地址/网段匹配，内置 Geo 规则与顺序匹配。
- **完整的运行观测**：进程内读取真实流量计数，提供实时上下行速率、历史曲线、活动连接、可配置并发与超时的节点延迟检测（普通节点为 TCP 建连耗时，Hysteria2 为经节点的代理 HTTP TTFB）、下载测速、出口 IP、ASN 与流量统计。
- **日常桌面集成**：系统代理与 TUN、开机自启、关闭到托盘、三语言界面，以及带签名校验的应用更新。
- **本地优先**：节点、订阅、日志和凭据保存在本机；默认零遥测，配置预览默认脱敏，备份不携带明文凭据，诊断包不会包含数据库或凭据。

## 快速开始

### 使用发布包

从 [GitHub Releases](https://github.com/sbgayhub/vray/releases) 下载对应平台（Windows、macOS、Linux）的安装包或便携包。

首次启动会显示免责声明与使用协议；同意前，订阅更新、Geo 数据下载和更新检查都不会启动。

### 从源码运行

需要 Go 1.27.5 或更高版本：

```bash
git clone https://github.com/sbgayhub/vray.git
cd vray
go run .
```

`go run .` 会在当前工作目录下使用 `data` 目录保存数据，不写入系统默认数据目录（详见[数据目录](#数据目录)）。

### 构建安装包

生成平台安装包需要 MyGO CLI v0.11.1（`go.mod` 也通过 `replace` 将 MyGO 固定为该版本）：

```bash
go install github.com/egoist/mygo/cmd/mygo@v0.11.1
mygo build -platform "windows/amd64"
```

其他平台可使用对应的 MyGO 目标，例如 `linux/amd64`、`darwin/arm64`；也可一次指定多个平台，如 `-platform "windows/amd64,windows/arm64"`。发布步骤、Wintun 与 secret 说明见 [发布指南](docs/发布指南.md)。

## 数据目录

vRay 默认使用当前用户的标准数据目录：

| 平台 | 默认位置 |
|---|---|
| Windows | `%LOCALAPPDATA%\vRay` |
| macOS | `~/Library/Application Support/vRay` |
| Linux | `~/.config/vRay` |

可在设置页切换数据目录（重启后复制迁移，旧目录保留），也可以通过环境变量临时覆盖：

```powershell
$env:VRAY_DATA = "D:\vRayData"
go run .
```

便携包可在可执行文件旁放置名为 `portable` 的空文件，数据将保存到程序旁的 `data` 目录。`VRAY_DATA` 的优先级最高。

## 运行要求

- 当前实机验证以 Windows 10/11 为主；macOS 系统代理通过 `networksetup` 管理全部网络服务，遇认证代理会在启用前拒绝。
- Linux 系统代理需 GNOME 兼容桌面与 `gsettings` 代理 schema，单标签主机名绕过取决于客户端；macOS/Linux 系统代理未实机验证。
- **Windows**：系统代理模式与本地混合端口模式无需管理员权限，适合大多数桌面应用；TUN 模式需要管理员权限，并确保 `wintun.dll` 位于程序旁边。
- **macOS / Linux**：TUN 代码路径需要 root 权限，或由外部提供已授权的 `XRAY_TUN_FD`；当前仓库未对其实际接管流量做实机验证。
- **Geo 数据**：规则依赖 `geoip.dat` 与 `geosite.dat`；首次启动同意条款后会在后台下载，下载完成前普通规则仍可使用。
- 交叉编译与打包通过不等于实机支持；各平台职责和限制详见 [架构说明](docs/架构说明.md)。

## 开发

```bash
# 功能回归测试（与 CI 一致，包含真实内嵌内核的集成用例）
go test -shuffle=on -p 1 ./... -count=1 -timeout=180s

# 竞态检查：需要 CGO 工具链。CI 仅对 internal/app、internal/core、internal/ui 之外的包运行 -race；
# 这三个目录及其子包包含真实内嵌 Xray 或集成依赖，且第三方 observatory/router 有已知数据竞争。
CGO_ENABLED=1 go test -race -shuffle=on -p 1 \
  $(go list ./... | grep -Ev '^github\.com/sbgayhub/vray/internal/(app|core|ui)(/|$)') \
  -count=1 -timeout=180s

# 静态检查
go vet ./...
```

CI 还会在 `linux`、`windows`、`darwin` 的 `amd64`/`arm64` 上做 `CGO_ENABLED=0` 交叉编译检查；这只是编译验证，不等同于各平台实机支持。

主要代码结构：

| 目录 | 职责 |
|---|---|
| `main.go` | 进程入口：单实例、数据目录、服务/内核/UI/托盘接线、退出清理 |
| `internal/app` | 应用 facade：状态快照、连接生命周期、持久化编排、订阅/策略/规则/测速/统计/备份/诊断 |
| `internal/app/backup`、`policy`、`prefs`、`probe`、`profiles`、`telemetry`、`updates` | 备份净化与格式、策略与场景解析、设置校验/自检、延迟探测、节点转换、流量采样、更新适配 |
| `internal/core` | 进程内 Xray 生命周期、配置生成与脱敏、精确组件注册、统计读取、日志、证书固定、连接跟踪与副作用日志 |
| `internal/ui` 及 `home`、`nodes`、`policies`、`sources`、`rules`、`connview`、`logview`、`settings` 子包 | 原生窗口外壳、标题栏/导航/弹窗与 8 个页面子包 |
| `internal/ui/widget`、`popup`、`regions` | 通用控件与主题/透明效果、原生弹窗宿主与外观、地区与国旗 |
| `internal/store`、`paths`、`secrets` | JSON 数据与版本迁移、数据目录选择与迁移、系统凭据存储与加密回退 |
| `internal/devnet`、`sysproxy`、`shell` | 开发者网络放行与 DNS 分流编译、系统代理后端（Windows/macOS/Linux）、托盘/生命周期/开机自启 |
| `internal/geo`、`suburl`、`qr`、`stealth`、`diag`、`logging` | Geo 下载、订阅与链接解析、二维码、抗审查伪装、诊断归档、控制台日志 |
| `locales`、`resources`、`tools`、`scripts` | 内嵌语言目录与生成工具、应用图标与 Wintun 资源、开发/冒烟工具、CI 校验脚本 |
| `docs` | [架构说明](docs/架构说明.md)、[发布指南](docs/发布指南.md) 与 `docs/images` 界面示例图 |

## 安全与隐私

- vRay 不内置代理服务器、节点或订阅内容，也不附带遥测或商业导流。
- 节点凭据存放于系统凭据存储（超限值加密保存到本地数据目录）；日志、诊断信息与配置预览会经过脱敏处理，配置备份不读取或导出凭据库。
- 出口 IP 查询会访问 `ipapi.is`，失败时回退到 `ipwho.is`。Geo 数据来自 GitHub 上的 `Loyalsoldier/v2ray-rules-dat`，应用更新会访问 GitHub Releases。
- 系统代理和 TUN 会改变应用或系统的网络路径。vRay 会记录已修改的系统设置，并在正常退出或下次启动时尝试恢复。

## 免责声明

vRay 仅提供本地客户端能力，不提供任何网络服务。使用者需要自行确认节点来源、配置和用途合法可靠，并遵守所在国家或地区的法律法规、网络服务商条款及目标服务的使用规则。软件按现状提供，使用风险由使用者自行承担；完整条款见应用内“免责声明与使用协议”。

## 第三方组件

vRay 项目自身采用 [MITNC-1.0（MIT + NO CLAUDE）许可证](https://github.com/the-shop/mitnc/blob/main/LICENSE)。项目内嵌 Xray-core，并使用 MyGO 与 CrychicUI 构建原生界面；Xray-core 使用 MPL-2.0，Wintun 使用 MIT 许可证，MITNC 不适用于这些第三方组件。完整声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
