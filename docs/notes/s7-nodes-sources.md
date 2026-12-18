# S7-2 节点列表 / S7-5 订阅页

两页共用一条约定：**用户点了就有反馈，不能有静默的失败。**

---

## S7-2 节点列表

### 为什么用 `data.VirtualList`

CrychicUI 有 `data.VirtualList`（行虚拟化）、`SelectTable`、`GridList`。选前者：

- 节点列表是**一维的行**，没有列宽对齐需求，表格是过度设计。
- `VirtualList` 只构建可见行，1000 行和 20 行的帧时间一样。这是 S7-2 的硬要求。
- 它自带 `ListState`（选中、圆角行、滚动），不用自己管滚动位置。

签名：

```go
data.VirtualList(c, "nodes", len(rows), &r.nodeSel, func(i int) {
    r.nodeRow(c, snap, rows[i])
}, data.VirtualListOptions{})
```

`chosen` 传 `&r.nodeSel` 而不是 `nil`：`nil` 会 panic（源码里显式检查）。选中索引在过滤后会越界，所以 `nodes()` 里先夹紧到 `-1`。

### 搜索

用 `input.SearchInput`（带放大镜图标、清除按钮、Esc 清空）。过滤逻辑抽成纯函数 `filterProfiles`：

- 匹配 `名称 + 地址 + 协议`，全部转小写。
- 空查询返回**副本**，不是原切片——否则视图改一下就把快照改了。
- 结果上限 `nodeSearchMax = 1000`，防止超大订阅让「过滤」本身变慢。

纯函数才好测：`TestFilterProfiles` 7 个用例一次跑完，不需要渲染。

### 两种空态

| 情况 | 文案 |
|---|---|
| 一个节点都没有 | 「还没有节点」+ 去订阅页导入的指引 |
| 搜索无匹配 | 「没有匹配的节点」+ 换个关键词的指引 |

分开写是因为**下一步动作不同**：前者要去导入，后者只需改查询。

### 当前节点

行首 `✓` 图标 + 行尾「当前」文字，两处都有。理由是**不能只靠颜色**（docs/02 §8.15）——色弱用户看不出高亮行。

「使用」按钮接 `Service.SetActive`，非阻塞（服务层起 goroutine）。

---

## S7-5 订阅页

### `ImportText` 的反馈问题

原来的 `ImportText` 是「发出去就不管」：失败时把 `Problem` 写进全局状态，成功时**什么都不说**。用户点完「导入」看不到任何变化。

改成两个字段：

| 字段 | 含义 |
|---|---|
| `ImportAdded int` | 这次导入成功几个节点 |
| `ImportProblem string` | 失败原因，空表示没失败 |

为什么不用返回 `error`：视图是每帧重跑的纯渲染，调服务方法时不能等。结果必须落在 `Snapshot` 里，下一帧自然读出来。

内部拆成 `ImportText`（对外，起 goroutine）+ `importText`（同步，给测试直接调），这样测试不用轮询。

### 三种结局都有文案

| 输入 | 屏幕上的结果 |
|---|---|
| 有效链接 | 「已导入 N 个节点」（绿色） |
| 无法识别 | 「无法识别：既不是分享链接，也不是 base64 订阅内容」（红色） |
| 空输入 | 「粘贴分享链接或订阅内容后再导入」（红色） |

空输入单独处理，是因为「点了按钮没反应」最常见的原因就是忘了粘贴。

### 订阅卡片

`AutoTextArea` 的字段是 `MinLines`/`MaxLines`，**没有 `Rows`**（我第一版写错了）。3–6 行：够贴多条链接，又不会把页面撑爆。

卡片里的启用状态用**文字**（「已启用」/「已停用」）而不是只有颜色；失败原因单独一行、最多两行，避免长错误把卡片撑开。

---

## 踩到的两个 CrychicUI 细节

1. `data.VirtualList` 的 `chosen` 传 `nil` 会 **panic**，不是「不显示选中」。传一个有效指针。
2. `ui.Element(c)` 不存在，空盒子是 `ui.Box(c)`；`Theme` 的主色是 `Accent`，不是 `Primary`。

两个都是编译或运行时立刻暴露的，写测试时才发现——这也是先写 `icons_test.go` 断言图标名存在的原因：`icon.Must` 拼错名字会 panic，而不是返回空图标。

### `AutoTextArea` 会把输入框压成一行（已修）

第一版用的是 CrychicUI 的 `input.AutoTextArea(...{MinLines:3, MaxLines:6})`，结果框只有 **80px**，约一行高，贴多条链接时看不见内容。

根因是两层下限打架：

- CrychicUI 的 `MinLines` 默认就是 **3**；
- MyGO 给空的多行输入框设 `MinHeight(t.Space(20))`，且 `inputHeight` 对空内容取 `max(len(paras), 3)` 行。

两者都是「3 行」，`Lines(3,6)` 的下限被同一个 3 顶住，实测 `Lines(3,6)` 与 `Lines(3,3)` **完全一样**（都是 80px）。只有把下限拉到 6 才见长：

| 参数 | 实测高度 |
|---|---|
| `Lines(3,6)` | 80 px |
| `Lines(3,3)` | 80 px |
| `Lines(6,12)` | 126 px |
| `Lines(10,20)` | 200 px |

现在改成直接用 `ui.TextArea` 并显式 `Height(importBoxHeight = 132)`，高度可预测，不再依赖库的默认值。

> 排查方式：`ui.NewTester` 能拿到元素矩形（`Find("文本")`）和整帧像素（`Image()`），但它**不绘制输入框里的文字**，所以「输入框看着是空的」不能当成 bug——要靠 `Height` 数值和 `Tester.Type` 是否写进模型来判断。


### 节点页搜索框：`input.SearchInput` 不好用（已改）

`input.SearchInput` 有三处问题，凑在一起就显得像个缝隙而不是控件：

1. **没有高度**，只有内部 `TextInput` 的 20px，夹在 36px 的工具栏里显扁；
2. **`Padding(0, t.Space(2))`** 左边距为 0，放大镜图标几乎贴着边框；
3. **背景用 `t.Background`**，那是页面底色，不是卡片底色 `t.Surface`，所以它看起来像页面上挖了个洞。

改成在 `internal/ui/nodes.go` 自己组：`ui.Row` 给 300×36、`Surface` 底、`Border` 边、`Padding(0, Space(3))`，里面放图标和 `TextInput`。

**必须用 `ui.TextInputBase`，不能用 `ui.TextInput`。** `TextInput` 自带内边距、背景、边框和圆角，套在外层 `Row` 里就成了「大框套小框」。`Padding(0,0)` 只能去掉内边距，去不掉边框——第一版就是这么错的，看着像两个框叠在一起。`TextInputBase` 是同一个编辑器但不带任何外观，外框才成为唯一可见的边。

还有一处只有实测才发现的：输入框默认只在自己的 20px 内响应点击，**点图标或上下留白没有反应**。加 `FillHeight()` 后可点击区从 20px 扩到 32px。

测法是扫一遍纵向偏移，看哪些位置能通过 `Tester.Type` 写进模型：

| `dy`（相对计数行） | 加 `FillHeight` 前 | 加之后 |
|---|---|---|
| −8 … −2 | 否 | **是** |
| 0 … +18 | 是 | 是 |
| +20 … +24 | 否 | **是** |

`TestNodeSearchBoxLooksLikeAControl` 把「至少一半的行能点」这件事锁住，同时断言工具栏上方有留白。

## 测试

```sh
go test ./internal/ui/ -run 'TestNodes|TestFilter|TestSources|TestCount|TestUsedIcons|TestImport'
```

| 测试 | 固定什么 |
|---|---|
| `TestNodesListsProfiles` | 名称、地址、计数都画出来 |
| `TestNodesEmptyState` | 空库给导入指引 |
| `TestNodesSearchNoMatch` | 无匹配时不给假行 |
| `TestFilterProfiles` | 名称/地址/协议都参与匹配，大小写无关 |
| `TestFilterProfilesCopies` | 不返回调用方切片 |
| `TestFilterProfilesBounded` | 结果被 1000 截断 |
| `TestNodesHandlesManyRows` | 1000 行不 panic，计数正确 |
| `TestCountLabel` | 「共 N」与「显示 M / N」两种文案 |
| `TestSourcesShowsImportBox` | 粘贴框与提示在位 |
| `TestSourcesReportsImportResult` | 成功条数显示在页面上 |
| `TestSourcesReportsImportFailure` | 失败原因显示在页面上 |
| `TestSourcesShowsSubscriptionCards` | 启用态与失败原因都用文字表达 |
| `TestUsedIconsExist` | 所有用到的图标名都真实存在 |
| `TestImportBoxIsUsablyTall` | 导入框高度 ≥ 132 px，不再塌成一行 |
| `TestImportBoxAcceptsTyping` | 点进去能输入，内容进模型 |
| `TestNodeSearchAcceptsTyping` | 搜索框能输入 |

「1000 行不掉帧」是**手动观察项**（计划 S7 验收里写明），单元测试只能保证不 panic、数据对。
