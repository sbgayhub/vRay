# S1 实测记录：内嵌内核与体积

> 对应 [实现计划](../03-implementation-plan.md) S1。环境：Windows 11 x64，Go 1.27.3，`CGO_ENABLED=0`，
> xray-core `v1.260327.0`（Xray 26.3.27），mygo `v0.7.1`。

## S1-4：`Close()` 之后能否再次 `StartInstance`？——**能**

这是决定"切节点能否热重建"的关键未知（计划里列为阻塞项）。

测试 `TestEngineRestartAcrossInstances`：同一进程内连续 **3 轮** `StartInstance` → 使用 → `Close()`，
每轮换一个端口，每轮都验证端口先能连上、关闭后确实释放。

```
=== RUN   TestEngineRestartAcrossInstances
    engine_test.go:157: 3 start/stop rounds in one process: goroutines 5 -> 3
--- PASS: TestEngineRestartAcrossInstances (0.50s)
```

| 观察项 | 结果 |
|---|---|
| 第 2、3 轮能否启动 | 能，无残留错误 |
| 关闭后端口是否释放 | 是，每轮都断言通过 |
| goroutine 是否累积 | 否，5 → 3（清理后甚至更少） |
| 是否需要重启应用才能换节点 | **不需要** |

**结论**：切节点/换模式可以走"`Stop()` → 用新配置 `Start()`"的路径，不必重启进程。
设计 §7.4 的"退化为需重启应用"分支**不必启用**；风险 R10 可以关闭。

## S1-5：体积

| 构建方式 | 体积 |
|---|---|
| `go build`（默认） | **14.96 MB** |
| `go build -trimpath -ldflags "-s -w"` | **10.71 MB** |
| 对照：`import _ ".../main/distro/all"` 的最小程序（§1.3 实测） | 43.6 MB |
| 计划目标 | ≤ 30 MB |

**裁剪 distro 清单的效果得到证实**：从 43.6 MB 降到 10.71 MB，节省约 33 MB。
当前程序还只有空壳 UI，页面内容加进来后会增长，但余量充足。

## 其他验收结果

| 项 | 结果 |
|---|---|
| `TestEngineStartStop` | PASS — 启动后可连接，停止后端口释放，phase 回到 `idle` |
| `TestEngineRejectsBadConfig` | PASS — 未知协议 → `CONFIG_INVALID`，不进入 Starting |
| `TestEngineIdempotence` | PASS — 运行中重复 Start 被拒；重复 Stop 无错 |
| `go build ./...` / `go vet ./...` / `go test ./...` | 全部通过 |
| `go mod tidy` 后的 mygo 版本 | 仍为 `v0.7.1`（未被 CrychicUI 拉低，P1 未复发） |

## 环境限制（必须如实记录）

**`go test -race` 无法在本机运行**：本机没有 gcc，`-race` 需要 `CGO_ENABLED=1`，而产品构建要求 `CGO_ENABLED=0`。

```
cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in %PATH%
```

所以竞态检测目前**未执行**，不是通过。解决方式二选一：

1. 在装有 gcc 的机器/CI 上单独跑 `CGO_ENABLED=1 go test -race ./internal/...`（不影响发布构建）。
2. 接受"暂无竞态检测"，但必须在 `app.State` 引入（S5）时补上，那一层才是并发重点。

## 复现命令

```sh
CGO_ENABLED=0 go test ./internal/core/... -v -run TestEngine
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /tmp/vray .
```
