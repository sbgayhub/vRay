# 开发者网络 DNS 分流修复设计

状态：已实现并完成隔离验收，未部署到当前运行实例，也未在现有 EasyTier / Astral 远程连接上做实机切换。

## 问题与证据

2026-12-22 20:41:42，Xray 收到 `z-tools.top:443` 的连接请求。国内 DoH 约 28 毫秒就给出可用地址，但 Xray 同时把公网域名交给 EasyTier 的 `100.100.100.101:53`。约 4 秒后组网 DNS 超时，Xray 才选中直连；直连拨号再次解析，又等约 4 秒，最终在 20:41:50 建立连接。同一段调试日志中，该组网 DNS 对 9 个公网域名累计超时 51 次。该次海外 DoH 的取消不等于整次解析失败；OpenIDEA 的 HTTP/2 协议错误没有足够证据归到这一故障，不纳入本次改动。

根因在 [DNS 配置生成](../../internal/core/configgen/build.go#L820)：组网 DNS 和接手本地域名的 `localhost` 都写了 `domains`，但没有写 `skipFallback`。固定版本的 Xray 先放入匹配域名的 DNS，再把未标记 `skipFallback` 的 DNS 加进兜底列表。并行模式不是所有上游谁快用谁：后面的组已经答了，也可能还得等前面的组超时。

## 逐项检查

| 开发者网络 | 现在如何处理 | 是否有同类问题 |
| --- | --- | --- |
| EasyTier / Astral | 检测到组网 DNS 时，`et.net` 及其子域用 `100.100.100.101`；否则将该后缀交给系统 DNS。见 [EasyTier 编译规则](../../internal/devnet/devnet.go#L379)。 | **已在本机复现**：专用 DNS 参与公网查询。未探测到专用 DNS 时，`localhost` 路径也存在同样的兜底问题。 |
| Tailscale / Headscale | 检测到组网 DNS 时，`ts.net` 和 `beta.tailscale.net` 交给专用 DNS（通常是 `100.100.100.100`）；否则现有逻辑把 `ts.net` 交给系统 DNS。见 [Tailscale 编译规则](../../internal/devnet/devnet.go#L353)。 | **配置缺口相同**，两条路径都受影响。本轮未接入真实 Tailscale / Headscale 环境。 |
| ZeroTier | `.zt` 使用系统 DNS；虚拟网段生成直连规则，没有单独注入 ZeroTier DNS 地址。见 [ZeroTier 编译规则](../../internal/devnet/devnet.go#L403)。 | **共用的 localhost 条目受影响**，不是 ZeroTier 专用服务器超时。未做实机验证。 |
| 企业 VPN、手动指定网卡 | 自动探测主要加入非默认路由的专网 CIDR；不会为 VPN 注入独立 DNS。用户在自定义条目中填写的域名后缀走系统 DNS。见 [VPN 和自定义条目](../../internal/devnet/devnet.go#L413)。 | **单独启用 VPN 或只加 CIDR 不产生此问题**。配置了内网后缀时，共用 `localhost` 路径受影响；现有 VPN 分域识别能力不扩大。 |
| 局域网、容器、开发域 | `.lan`、`.corp`、`.svc`、`.test` 等用系统 DNS；`nip.io`、`sslip.io` 等公共回环域名有意通过公共上游解析。见 [本地网络编译规则](../../internal/devnet/devnet.go#L311)。 | **共用的 localhost 条目受影响**。修复后公共回环域名仍走公共 DNS，不改其应用流量直连规则。 |

配置生成器还保留 `MeshDNSServer / MeshDNSDomain` 入口。当前应用用的是 `SplitDNS`，但兼容入口也会生成同类条目，一并修，不借机删除旧入口。

## 建议改法

**只让分流专用的 DNS 回答匹配的域名，不再用它们兜底公网查询。** 复用 Xray 原生 `skipFallback: true`，只加在 `SplitDNS`、兼容的组网 DNS 和按域名生成的 `localhost` 三类条目。保留地址、域名、顺序和路由。公共 DNS 服务的协议、国内/海外地址、Geo 过滤、静态 Hosts、FakeDNS、并行查询和过期缓存策略不调整；明确由用户配置为通用上游的条目也不标记为分流专用。

EasyTier 的配置示例（只展示改变的条目）：

```json
{
  "address": "100.100.100.101",
  "domains": ["domain:et.net"],
  "skipFallback": true
}
```

- **公网域名没命中内网规则**：沿用现有公共候选，不等 EasyTier / Tailscale / 内网系统 DNS。Xray 在候选为空时会选第一个 DNS；应用正常路径本来就会提供默认公共 DoH，生成器还应拒绝「只有分流专用条目、没有可用于公网的通用上游」的异常输入，避免悄悄回到第一个组网 DNS。不额外注入未配置的公共上游。
- **内网域名命中规则**：原来的组网 DNS 或系统 DNS 仍然优先；其他未匹配的分流项不再参与，但保留现有公共上游回退，不增加全局 `disableFallbackIfMatch` 或逐项 `finalQuery`。这两个选项会改变内网命中但上游无响应时的行为，前者还会影响国内 GeoDNS 的回退。单独的 `skipFallback` **不能保证内网域名不会被并行发给公共上游**；若要补齐这项隔离，先确认各组网故障时可用的内网后备，不和本次保连接修复一起上线。
- **现有远程连接**：不改 Astral 进程、虚拟网卡、Windows DNS/路由、子网代理、系统代理绕过、TUN 或节点设置；不强制重连。只读检查时 Astral 网卡处于活动状态，但 Windows 对 `100.100.100.101` 的路由查找命中以太网默认路由。这不否定实际远程连接可用，也不能证明 MagicDNS 自身可达。若隔离验收或后续维护窗口中仅内网域名解析失败，另查该地址的实际出站与系统解析路径，不在本次补硬编码系统路由。

## 文件职责

- `internal/core/configgen/schema.go`：在 Xray 服务器 JSON 结构中加可省略的 `skipFallback` 字段；默认不输出。
- `internal/core/configgen/build.go`：只在 `buildDNS` 的三个分流分支设置该字段；不改路由生成。
- `internal/core/configgen/configgen.go`：在现有配置校验中覆盖只有分流 DNS、没有通用 DNS 的异常输入；FakeDNS 不能单独算真实公网兜底。没有分流条目时保留原有校验行为。
- `internal/core/configgen/dns_split_test.go`（新增）：验证 JSON、真实 Xray 配置加载及查询行为；`internal/devnet/devnet_test.go` 补齐各类网络的编译用例，不修改探测代码。通过后更新 [内核配置生成说明](内核配置生成.md)。

## 验收与上线边界

1. **结构**：分别测 EasyTier、Tailscale、两者同时启用、兼容入口、ZeroTier / 自定义后缀及无专用 DNS 时的系统解析路径。确认只给分流项加字段，国内/海外通用条目不变，`core.LoadConfig` 能加载，无开发者网络的黄金配置保持原样。覆盖智能 DNS、仅海外、FakeDNS 及有/无 Geo 数据；分流项存在但无通用上游时返回明确错误。
2. **行为**：用真实 Xray 加两组回环地址上的 DNS 测试服务，组网侧可返回有效内网地址或不回应。旧配置能观测到公网查询发往组网 DNS；新配置对公网查询的组网请求数为 **0**，组网 DNS 不回应时仍能收到公网应答。`host.et.net`、`host.ts.net` 等匹配项仍命中自己的组网服务器并得到原有结果；用未缓存名称，分别测并行开启和关闭。对系统 DNS 条目，用 Xray 日志验证公网没有选中 `localhost`，再用 `localhost` 或测试机明确配置的本地域名验证匹配路径；CI 不修改宿主机 DNS。
3. **路由及上线**：现有的组网网段、内网域名直连和显式用户规则优先级保持不变；覆盖系统代理、全局/直连策略与 TUN 配置加载。真实 Astral 验收放在另一个实例或测试机上；没有隔离环境就等用户确认维护窗口。验收核对既有连接无中断、已知内网主机名及 IP 均可新连，以及公网 DNS 日志不再出现组网 DNS。若只通过离线测试，明确记录实机未验收，不动当前远程实例。

隔离验收：核心、开发者网络和诊断共 239 项测试通过，应用接线 2 项通过；分流用例连续运行 15 轮通过。编译、`go vet` 和依赖一致性检查通过，黄金配置未变。Windows 本机的 `-race` 运行受 Zig/ThreadSanitizer 分配错误阻塞，未取得竞态检测结论。
