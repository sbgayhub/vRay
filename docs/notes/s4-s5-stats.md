# S4-3 apiclient / S5-4 流量采样

从"计数器全是 0"到"速率能显示"，中间有三个必须打通的环节，缺一个都只会得到 0。

---

## 1. 为什么不用 bufconn

计划原文写的是"bufconn 进程内 gRPC"。读过 Xray 源码后确认**做不到**：

```go
// app/commander/commander.go
type Commander struct {
    sync.Mutex
    server   *grpc.Server   // 私有
    services []Service
    listen   string
}
```

- `server` 是私有字段，`Commander` 没有任何访问器；
- `Register(server *grpc.Server)` 只有 Commander 自己持有的 `services` 能调；
- `listen` 为空时它用 `OutboundListener`（channel），但那是 Xray 内部的 `net.Listener`，
  外部同样拿不到。

**没有可以塞 bufconn listener 的接缝。** 所以走 Xray 文档写的那条路：`127.0.0.1` 上的
`dokodemo-door` inbound + 普通 gRPC 客户端。

代价：一次 loopback 连接（复用），每 500 ms 几个计数器。不出本机，用户无感。

---

## 2. 计数器名字是四段，不是两段

这是最容易写错的地方。Xray 用 `>>>` 拼**四段**：

```
outbound >>> proxy >>> traffic >>> uplink
   ↑          ↑          ↑           ↑
 scope       tag        group     direction
```

第一次我按两段写了 `"user>>>uplink"`，读出来永远是 0——Xray 对不存在的计数器返回 0
而不是报错，所以**写错名字不会失败，只会一直显示 0**。

现在由 `configgen.Name(scope, tag, direction)` 统一构造，
`TestStatNames` 固定四段格式，`TestCounterGrowsWithTraffic` 用真实流量证明对得上。

---

## 3. stats 和 policy 必须同时开

Xray 的 `policy.system.statsOutboundUplink` 等四项**默认是 false**。
只写 `"stats": {}` 而 policy 没开，计数器存在但永远是 0。

configgen 里 `defaultPolicy()` 早就把这四项打开了——这部分之前一直是空转，
S4-3/S5-4 接上之后才真正有用。

---

## 4. 速率的算法

Xray 给的是**累计字节**，不是速率。所以：

```
rate = (本次读数 - 上次读数) / 间隔秒数
```

三个必须处理的边界：

| 情况 | 处理 |
|---|---|
| 第一次读 | **只当基线**，不报速率。否则会显示"从启动到现在的全部流量 / 一个间隔"这种巨峰 |
| 计数器变小（引擎重启） | 视为 0，不报负数 |
| 读失败 | 不报，下一轮再试；保留上一次的值而不是清零（否则界面闪 0） |

总量（`TotalUp`/`TotalDown`）**跨采样累加**，代表"这次连接一共走了多少"，
不是"最近 500 ms 走了多少"。这一条我最初写错了，测试 `TestSamplerTotalsAccumulate`
抓出来才改。

### 速率归零是正确行为

`TestSamplerReportsRate` 一开始断言"最后一个报告的 `DownBps > 0`"总是失败。
原因不是 bug：速率反映**最近一个窗口**，流量停了下一轮就该归零。
测试改成看"曾经出现过正速率"（`peakDownRate`），这才是对的语义。

---

## 5. 只统计代理出站

```go
names := []string{
    configgen.Name(configgen.ScopeOutbound, configgen.TagProxy, configgen.DirUplink),
    configgen.Name(configgen.ScopeOutbound, configgen.TagProxy, configgen.DirDownlink),
}
```

不统计所有出站，因为 API 自己的 loopback 流量也走一个出站（`TagAPI`），
算进去会把"查统计"这个动作本身记成用户流量。

---

## 6. 采样时机

- **连接成功后**才开始采样：API inbound 要等 Xray 起来才监听。
- **断开前**先停采样：否则下一轮读会打到一个已关闭的端口。
- 采样器**每次连接重建**：基线必须从 0 开始，否则重连后会显示上一个节点的累计。
- 间隔：可见 500 ms / 隐藏 3 s（`SampleVisible`/`SampleHidden`，`TestSampleIntervals` 固定）。

---

## 7. 测试环境的一个坑

`NewFake` 造的假引擎**不会真的启动 API inbound**，于是每个连接测试都会花 3 秒
等 gRPC 拨号超时。`internal/app` 整体从 2.4 秒涨到 23 秒。

解决：`NewFake` 设 `noRealStats = true`，连真实客户端的代码路径直接跳过；
要测流量的用例自己 `AttachStats(fakeStats)`。时间回到 2.4 秒。

---

## 8. 界面

速率只放首页内容区，**不进标题栏**（铁律 4）：

```
↑ 2.0 KB/s    ↓ 3.00 MB/s    累计 8.8 KB
```

- 只在 `PhaseConnected` 时显示（未连接时没有意义）
- `TestHomeShowsRatesWhenConnected` / `TestHomeHidesRatesWhenIdle` 固定这两个状态
- `TestTitleBarCarriesNoRates` 扫描标题栏带区内的**所有文本**，只允许品牌和按钮文案——
  这条守的是铁律，不是某个具体实现

---

## 测试

```sh
go test ./internal/core/apiclient/ ./internal/app/ ./internal/ui/
```

| 测试 | 固定什么 |
|---|---|
| `TestReadsStatsFromRealInstance` | 真 Xray + 真 gRPC，读到 0 而不是报错 |
| `TestCounterGrowsWithTraffic` | **真流量让计数从 `0` 涨到 `21 bytes`** |
| `TestStatNames` | 计数器名四段格式 |
| `TestConnectToDeadPort` | 拨号失败要快，不能挂住 |
| `TestSamplerFirstReadIsBaseline` | 第一次读不当速率 |
| `TestSamplerReportsRate` | 有流量时出现正速率 |
| `TestSamplerTotalsAccumulate` | 总量跨窗口累加 |
| `TestSamplerHandlesCounterReset` | 计数器归零不产生负速率 |
| `TestSamplerSurvivesReadErrors` | 读失败不中断、总量不倒退 |
| `TestSamplerStartStopAreIdempotent` | Start/Stop 可重复调用 |
| `TestSamplerStopWaits` | Stop 等 goroutine 退出 |
| `TestServiceStartsAndStopsSampling` | 连接起采样、断停采样、断开清计数 |
| `TestHomeShowsRatesWhenConnected` | 连接时显示速率 |
| `TestTitleBarCarriesNoRates` | 标题栏不含速率 |

`TestCounterGrowsWithTraffic` 是这批里最有说服力的一条：它启动真 Xray、
通过 SOCKS5 发一次真实请求、再用 gRPC 读计数，看到 `0 -> 21`。
数字对得上"hello from the target"的字节数，说明整条链路没有一环是假的。
