# S3 实测记录：配置生成器

> 对应 [实现计划](../03-implementation-plan.md) S3。环境：Windows 11 x64，Go 1.27.3，`CGO_ENABLED=0`，
> xray-core `v1.260327.0`，mygo `v0.7.1`。

## 结果

| 项 | 结果 |
|---|---|
| `go test ./internal/core/configgen/` | 全绿 |
| 覆盖率 | **97.5%**（DoD 要求 ≥ 95%） |
| 黄金文件 | `testdata/golden/system-proxy.json`、`tun.json` |
| 全项目 `go build` / `go vet` / `go test` | 通过 |
| 裁剪体积 | 10.71 MB（不变） |

**最关键的一条**：所有生成的配置都经过真实的 `core.LoadConfig` 校验，
不是只比对字符串。8 种协议/传输组合（VLESS-REALITY / WS-TLS / gRPC / XHTTP /
HTTPUpgrade / TCP 明文 / VMess / Trojan / Shadowsocks）+ 两种模式全部被 Xray 接受。

## 实现过程中被真实校验抓出的 4 个错误

这些只有跑真实 `LoadConfig` 才会暴露，纯字符串金标准测不出来：

| # | 现象 | 根因 | 修正 |
|---|---|---|---|
| 1 | `failed to load GeoIP: private` / `open geoip.dat: no such file` | 规则用了 `geoip:private`、`geosite:...`，Xray 要从 **`geoip.dat` / `geosite.dat` 数据文件**读取 | 见下方"重要发现" |
| 2 | `Listen on specific ip without port in InboundDetour` | 生成了 `in-dns` 入站却**漏了 port** | 补 `DNSPort`（默认 5353） |
| 3 | 同上（API 入站） | `APIPort == 0` 时仍生成了无端口 dokodemo | 端口为 0 时**不生成** API 入站 |
| 4 | `Failed to build REALITY config: invalid "password": PUBKEY` | 测试用了假公钥，Xray 会做 base64 解码校验 | 测试改用合法 base64url 公钥 |

第 2、3 条是**真实的 bug**，不是测试写错——如果没跑 `LoadConfig`，运行时才会炸。

## 重要发现：`geoip.dat` / `geosite.dat` 是运行时硬依赖

Xray 的 `geoip:xx` / `geosite:xx` 规则不在二进制里，而是从**外部数据文件**读取
（`infra/conf/router.go` 调 `loadIP("geoip.dat", ...)`、`loadGeositeWithAttr("geosite.dat", ...)`）。
查找位置由 `common/platform.GetAssetLocation` 决定：`xray.location.asset` 环境变量 → 可执行文件目录。

### 对本项目的影响

内嵌内核后，**不能假定这两个文件存在**。三条路可选：

| 方案 | 说明 | 取舍 |
|---|---|---|
| **A. 生成配置不用 geo 规则**（当前做法） | 只用用户自定义的域名/CIDR | 简单、零依赖；但失去"国内直连"这类开箱即用规则 |
| B. 随包分发 `geoip.dat`/`geosite.dat` | 放进 `resources/`，启动前设 `xray.location.asset` 指向它 | 体积 +10~20 MB；需要跟内核版本同步更新 |
| C. 首次启动时下载 | 从官方源拉取并缓存 | 首次使用需联网；需要校验与失败降级 |

**当前实现走 A**：`configgen` 只接受用户/模板给出的显式域名与 CIDR，
`geoip:private` 这类引用会在 S9（规则模板）阶段决定如何落地。

**S9 必须先决定**：如果产品要提供"国内直连"预设，就必须选 B 或 C。
这不是 S3 的遗漏，而是需要产品决策的依赖项——已记入计划 §6 阻塞项。

> 网络受限导致本次无法下载官方包确认 `geoip.dat` 是否随发布包分发；
> 无论是否随包，**内嵌方案都不会自动拥有它**，因为它按可执行文件路径查找，
> 而我们的"可执行文件"是 vRay 自身。

## 顺带修掉的一个真实缺陷

`dnsHost` 最初用"遇到第一个冒号就截断"的方式剥离端口，
会把 IPv6 端点 `https://[2606:4700::1111]/dns-query` 截成 `[2606` —— 不可用。
已改为识别方括号形式，IPv6 字面量完整保留，并有测试固定该行为。

## 复现命令

```sh
CGO_ENABLED=0 go test ./internal/core/configgen/ -v
CGO_ENABLED=0 go test ./internal/core/configgen/ -cover
UPDATE_GOLDEN=1 CGO_ENABLED=0 go test ./internal/core/configgen/ -run TestGolden
```
