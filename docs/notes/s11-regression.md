# S11-3 全量回归记录

日期：2026-10-27 / 28
环境：Windows 11 x64、Go 1.27.3、`CGO_ENABLED=0`、`mygo v0.7.1`、`xray-core v1.260327.0`

本文件记录 `docs/03-implementation-plan.md` S11-3 那条「全量回归」实际跑过的命令与结果。**只记录真跑过的**；没有对应平台的项目明确列为未验证。

## 一、静态与构建

| 检查 | 命令 | 结果 |
|---|---|---|
| 格式 | `gofmt -l .` | 无输出 |
| 静态分析 | `go vet ./...` | 无输出 |
| 编译 | `CGO_ENABLED=0 go build ./...` | 成功 |

## 二、全量测试

`CGO_ENABLED=0 go test ./... -count=1`

```
ok  github.com/sbgayhub/vray/internal/app
ok  github.com/sbgayhub/vray/internal/core
ok  github.com/sbgayhub/vray/internal/core/apiclient
ok  github.com/sbgayhub/vray/internal/core/configgen
ok  github.com/sbgayhub/vray/internal/core/effects
ok  github.com/sbgayhub/vray/internal/core/logs
ok  github.com/sbgayhub/vray/internal/diag
ok  github.com/sbgayhub/vray/internal/dnssvc
ok  github.com/sbgayhub/vray/internal/geo
ok  github.com/sbgayhub/vray/internal/paths
ok  github.com/sbgayhub/vray/internal/secrets
ok  github.com/sbgayhub/vray/internal/shell
ok  github.com/sbgayhub/vray/internal/store
ok  github.com/sbgayhub/vray/internal/suburl
ok  github.com/sbgayhub/vray/internal/sysproxy
ok  github.com/sbgayhub/vray/internal/ui
ok  github.com/sbgayhub/vray/locales
```

17 个包全绿；`internal/core/distro` 与根包无测试文件。

## 三、约束项逐条

| 约束 | 检查方式 | 结果 |
|---|---|---|
| `mygo` 仍为 v0.7.1 | `scripts/check-mygo-version.sh` | `mygo v0.7.1` |
| 标题栏无速率、无连接状态 | `TestTitleBarCarriesNoRates` | PASS |
| 标题栏有品牌 | `TestTitleBarShowsBrand` | PASS |
| 自绘窗口按钮可渲染 | `TestCaptionGlyphsRender` | PASS |
| 不链 `main/distro/all` | `go list -deps .` 过滤该路径 | 未出现 |
| UI 无 WebView/HTML/CSS/JS | `internal/ui` 全文搜索 | 无命中 |
| 体积门禁 | `scripts/check-size.ps1` | 未裁剪 53 MiB（预算 56）、裁剪 37 MiB（预算 40），通过 |
| wintun 哈希固定 | `scripts/fetch-wintun.ps1 -Verify` | amd64 `e5da8447…`、arm64 `f7ba8900…`，通过 |
| 三方声明与依赖一致 | `scripts/check-notices.sh` | `third-party notices match the module graph` |

## 四、真实路径验证（本轮新增，均有真机证据）

| 项 | 验证方式 | 结果 |
|---|---|---|
| REALITY 节点能被真实内核接受 | `TestRealEngineStartsRealityGRPCNode` | 通过；WS+REALITY 被 Xray 本身拒绝，故用 gRPC |
| 规则（含 `process`、端口区间）能被真实内核接受 | `TestRealEngineStartsWithRules` | 通过；停用规则不入配置 |
| 导入保留传输参数 | `TestImportKeepsTransportAndSecurity` 等 3 项 | 通过；修复前 `RawOutbound` 为空 |
| 编辑后仍保留传输参数 | `TestEditedNodeKeepsTransportInGeneratedConfig` | 通过；去掉修复即失败（已实测） |
| 崩溃后启动自检还原 | 构造 `data/effects.json` + 真实 `vray.exe` | 日志 `undid 1 system change(s)`，journal 被删除 |
| 系统代理写入与还原 | `VRAY_LIVE_REGISTRY=1` 对真实注册表 Enable→Restore | 原值 `127.0.0.1:52345 / <local>` 逐字段一致 |
| 诊断包脱敏 | 真实 `Service` 从含真实主机名/token 的 `vray.json` 导出 | 主机名与 token 不在包内，诊断字段仍在 |
| Windows 打包 | `mygo build -platform windows/amd64` | `vRay.exe` 37.5 MB + NSIS `vray-setup-0.1.0-amd64.exe` 10.5 MB，资源 6 个，产物可启动 |

## 五、明确未验证（无对应平台 / 需管理员权限）

| 项 | 原因 |
|---|---|
| macOS `.app` / `.dmg` 打包与签名 | 需要 macOS 与 Developer ID |
| Linux `.deb` / `.tar.gz` | 需要 `dpkg-deb`，本机是 Windows |
| `Tray.Dark()` 深浅任务栏适配 | 无 macOS 环境 |
| macOS `SetTitle` 数字宽度 | 无 macOS 环境 |
| macOS / Linux 系统代理接管 | 本机无对应平台；`sysproxy_other.go` 返回"不支持" |
| macOS / Linux DNS 接管与还原 | 同上；仅决策层与接口就绪 |
| `cmd/vray-helper` 特权辅助 | 需要 Unix socket + 提权安装 |
| TUN 模式实际接管流量 | 需要管理员权限；仅验证了配置能生成、能通过 `core.LoadConfig` |
| 节点列表 1000 行滚动是否掉帧 | 手动观察项；单元测试只保证不 panic |
| 深浅色对比度 | 未做视觉核对 |

## 六、复跑方式

```sh
gofmt -l .
go vet ./...
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 go test ./... -count=1
sh scripts/check-mygo-version.sh
pwsh -NoProfile -File scripts/check-size.ps1
pwsh -NoProfile -File scripts/fetch-wintun.ps1 -Verify
sh scripts/check-notices.sh
```

真机部分另需：

```sh
# 系统代理（会临时改写 HKCU Internet Settings，结束时还原）
$env:VRAY_LIVE_REGISTRY = 1
go test ./internal/sysproxy/ -run TestLiveRegistryRoundTrip -v
Remove-Item Env:\VRAY_LIVE_REGISTRY
```
