# 弹窗打开时保留主窗口材质（2026-10-28）

原生弹窗获得焦点后，主窗口的 DWM 材质类型并未被清除，但 Windows 会把它显示为非激活外观。MyGO v0.7.1 的 Windows `SetActiveAppearance` 实现为空，无法直接用框架接口保持父窗口外观。

现在每个原生弹窗绑定父窗口的外观保持状态：材质启用且弹窗获得焦点时保持父窗口激活外观；弹窗失焦、关闭，或切换到纯色时释放。键盘焦点仍归弹窗，模态窗口仍阻止操作父窗口。主窗口额外的模态暗色覆盖层也已移除，以免盖住材质。

Windows 现在通过 `SetWindowSubclass` 临时处理父窗口的 `WM_NCACTIVATE`：保持期间只把这条绘制消息的非激活参数改为激活，继续交给原窗口过程处理。`WM_ACTIVATE`、键盘焦点、前台窗口及模态输入限制保持正常；释放时卸载子类过程并按父窗口实际焦点刷新非客户区，父窗口销毁时也清理。回调地址全进程复用，避免每次弹窗分配不可回收的 Windows 回调跳板。macOS 使用框架原有的 `SetActiveAppearance` 接口，本轮只做交叉编译验证。

## 为什么上一版漏测

上一版使用 `WCA_FORCE_ACTIVEWINDOW_APPEARANCE`，属性写入返回成功，但可见窗口实测中 DWM 材质仍回退成纯色。此前检查的是隐藏窗口的 DWM 类型、透明 UI 帧、接口返回值及模拟的 `WM_ACTIVATE`，没有截取桌面合成后的画面。这些检查不能证明材质在真实失焦时仍然显示。该方案已移除。

独立可见窗口复现了用户反馈：真实弹窗位于前台，父窗口确实失焦；即使 DWM 类型未变，主窗口仍失去壁纸色调/模糊。单独向父窗口发送 `WM_NCACTIVATE(TRUE)` 能让效果恢复，确认需处理非客户区激活消息，而非再次设置材质类型。

## 验证

- 状态回归覆盖未获焦、获焦、失焦、再次获焦、关闭材质、关闭弹窗及关闭后迟到的回调。
- 可见 Windows 窗口验证三种主题 × 五种材质 × Flyout/模态窗，共 30 组，使用应用相同的 Root、原生窗口与弹窗代码，服务数据隔离在临时目录，不启动内核、不修改用户配置或代理。
- 实际显示窗口并确认前台和焦点，使用桌面 DC 复制测试窗口范围，捕获 **DWM 合成后的画面**，而非 `CapturePage` 的透明 UI 帧。
- 对比弹窗前后主窗口底部无内容、无遮挡区域（1120×760 窗口的 x=250…649、y=675…714）。30 组平均 RGB 差异均为 **0.000/255**；再发送一次迟到的 `WM_NCACTIVATE(FALSE)`，差异仍为 0.000。回归阈值收紧为 0.5/255。
- 旧实现同一区域的深色复现差异：Mica 1.800，Mica Alt 21.737，Acrylic/Liquid Glass 58.736，均会被新标准拒绝。原始截图位于 `build/material-visible-before/`。
- 焦点转移到独立测试窗口后，非纯色材质取样差异为 1.800…30.705，确认恢复失焦外观；模态窗再次获焦恢复材质，Esc 正常关闭；Flyout 在外部获焦后关闭。
- 实测截图位于 `build/material-visible-regression/`，日志为 `build/material-visible-regression.out.log`。例如 `dark-mica-modal-before.png` 与 `dark-mica-modal-popup.png` 可直接比较主窗口色调。截图保留测试用空订阅列表，不含用户订阅数据。
- 隐藏窗口检查继续用于材质枚举、透明根背景、内容高度、底部间距及 Esc，不能替代上述可见窗口验证。
- `go test ./... -count=1 -timeout=120s`、`go vet ./...` 及 Windows/Linux/macOS 交叉编译。

参考：[Microsoft WM_NCACTIVATE 消息说明](https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-ncactivate)、[Microsoft 窗口子类过程说明](https://learn.microsoft.com/en-us/windows/win32/controls/subclassing-overview)。材质保持效果以上述桌面像素实测为依据。
