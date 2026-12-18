# S4-4 日志管道

Xray 的日志有两条独立的需求，容易混成一条：**写文件**（排查问题）和**给界面看**（实时日志页）。
本模块同时做这两件事，但把两者的失败隔开。

---

## 1. 最大的坑：Xray 会覆盖你的 handler

`common/log` 只有一个全局 handler，注册接口是纯 Set，没有链式：

```go
func RegisterHandler(handler Handler) {
    if handler == nil { panic("Log handler is nil") }
    logHandler.Set(handler)
}
```

而 Xray 的 `app/log` 在构建配置时**自己会调它**：

```go
// app/log/log.go 的 New()
log.RegisterHandler(g)
```

后果：在 `core.StartInstance` **之前**注册的 handler 会被静默替换，一行都收不到。
第一次实现就是这么写的，真机验证时日志全无，测试 `TestCollectorReceivesRealCoreLogs` 才抓出来。

**正确做法**：启动成功之后 `Attach()`。Engine 在 `PhaseRunning` 之后调用，
测试 `TestAttachBeforeStartReceivesNothing` 反向固定这个行为，防止有人改回去。

---

## 2. handler 跑在代理写路径上（P9）

`Handle` 每收到一行日志就被 Xray 同步调用一次。在里面做 IO 会直接拖慢用户的连接。
所以：

```
Handle(msg)                      ← 只做三件事：取级别、取文本、投队列
   └→ buffered chan (4096)
        └→ writer goroutine      ← 真正写环表 + 写文件
```

- 队列满了**丢弃并计数**，绝不阻塞。
- `Dropped()` 让界面能说明「这里少了 N 行」，而不是假装完整。

### 队列容量为什么是 4096

最初设的 512，`TestConcurrentHandle` 用 8 个 goroutine 突写 800 行，丢了 209 行。
真实场景里打开一个网页就是一波 access log，512 明显不够。改成 4096
（几百 KB），同一测试变为 0 丢弃，同时磁盘卡死时内存仍有上界。

---

## 3. 环表与文件是两回事

| | 环表 | 文件 |
|---|---|---|
| 用途 | 界面滚动 | 事后排查 |
| 容量 | 2000 行 | 8 MiB 后滚动 |
| 清空 | `Clear()` 只清环表 | 不动 |

`Clear()` **不删文件**。用户点「清空」想清的是屏幕，不是证据。这一点由
`TestClearOnlyClearsRing` 固定。

---

## 4. 滚动只留一代

文件超过 8 MiB 时改名为 `vray.log.1`，新文件从零开始。
只留一代是刻意的：一代足够看崩溃前的现场，而多代只会让「磁盘被日志吃满」变成新问题。

---

## 5. 关闭时要先排空

`Close()` 先关 `stop` 通道，writer **把队列里剩下的全部写完**再退出。
崩溃前最后几行恰恰是最有价值的，丢掉它们等于丢掉整个日志的意义。
`TestCloseFlushesQueue` 写 50 行立刻 Close，断言文件里正好 50 行。

---

## 6. 文件打不开不能拖垮应用

`main.go` 里：

```go
collector, err := logs.NewCollector(logs.DefaultRing, logPath)
if err != nil {
    // 退化为仅内存：日志页这次仍能用
    collector, _ = logs.NewCollector(logs.DefaultRing, "")
}
```

只读介质、权限不足、路径非法都不该让代理起不来。日志是辅助，不是前提。

---

## 测试

```sh
go test ./internal/core/logs/
```

| 测试 | 固定什么 |
|---|---|
| `TestCollectorKeepsLinesInOrder` | 行的顺序不乱 |
| `TestCollectorRingDropsOldest` | 只保留最新 N 行 |
| `TestCollectorLevelFilter` | 级别过滤，且只滤该滤的 |
| `TestHandleNeverBlocks` | 队列满时丢弃而非阻塞（P9） |
| `TestCollectorWritesFile` | 真文件、含日期与级别 |
| `TestCloseFlushesQueue` | 关闭前排空队列 |
| `TestCloseIsIdempotent` | 重复关闭安全 |
| `TestFileWriterRotates` | 超限滚动，留下 `.1` |
| `TestSnapshotIsACopy` | 界面改不动缓冲 |
| `TestClearOnlyClearsRing` | 清空不删文件 |
| `TestConcurrentHandle` | 8 并发 800 行 0 丢弃 |
| `TestParseLevel` / `TestLevelStringRoundTrip` | 级别名解析与回环 |
| `TestCollectorReceivesRealCoreLogs` | **真实内核**：Attach 后确实收到 |
| `TestAttachBeforeStartReceivesNothing` | **真实内核**：Attach 太早收不到（文档化陷阱）|
| `TestHandleNilMessage` | nil 消息不 panic |
| `TestEngineAttachesLoggerOnStart` | Engine 在成功后 attach |
| `TestEngineDoesNotAttachOnFailedStart` | 失败时不动 handler |

最后两条在 `internal/core/engine_log_test.go`，守的是「Engine 与日志模块的接缝」。
