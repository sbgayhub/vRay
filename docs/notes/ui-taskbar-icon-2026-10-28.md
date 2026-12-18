# 独立程序的任务栏图标（2026-10-28）

之前只有托盘单独读取图标，主窗口没有设置运行时图标。MyGO 的 Windows 窗口类从 EXE 的图标资源加载默认图标；通过普通 `go build` 输出的独立程序没有 `mygo build` 生成的该资源，因此任务栏显示通用窗口图标。

现在 `resources/embed.go` 内嵌已有的 `resources/icon.png`。主窗口先隐藏创建，通过 `Window.SetIcon` 设置适合当前 DPI 的大小图标，完成窗口/托盘/状态回调接线后再显示。登录启动仍保持隐藏，由托盘打开。图标随二进制携带，不依赖工作目录或旁边的图片文件。

## 验证

- 可见窗口复现中，修复前 `WM_GETICON` 的小图标和大图标均为 0；窗口 owner 为 0，未设置工具窗口样式。
- 修复后两种图标均有效。真实桌面任务栏截图中，通用窗口图标变为应用的蓝色图标。
- 隐藏并恢复窗口后图标句柄保持一致；最小化后任务栏仍显示应用图标。测试服务使用临时目录，不修改用户数据或系统代理。
- 原始截图为 `build/taskbar-before/taskbar.png`；修复后的启动、恢复、最小化截图分别为 `build/taskbar-fixed/taskbar.png`、`taskbar-restored.png`、`taskbar-minimized.png`，日志为 `build/taskbar-fixed.out.log`。
- `go test ./... -count=1 -timeout=120s`、`go vet ./...` 通过；Windows/Linux/macOS 精简构建通过并保持低于 40 MiB。Windows 可见窗口实测，另两平台仅交叉编译。

独立复查命令：`go run ./tools/uismoke -taskbar -out build/taskbar-check`（Windows，会显示隔离测试窗口并保存真实任务栏截图）。
