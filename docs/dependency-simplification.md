# gvim 依赖替换与代码简化交接

**A、B（搜索过滤器）、D 已实施；C、E 和文件树的 gitignore 换库经实测决定不做。** 本文记录每项的结论和依据，供后续判断是否重新评估。

调研基线为 `fe26189`，Go 1.27.3。Chroma 已由 `ekesti.dev/limn v0.10.1` 替代，增量高亮已落地。文中的行数统计包含注释和空行，仅表示审查范围。

项目是纯 Go 的跨平台终端编辑器，支持本地和远程工作区。目标是减少重复实现和需要长期维护的规则。保持单文件部署、无 CGO、现有用户行为和包依赖方向。参见 [README](../README.md)、[架构](architecture.md)和 [UI 文档](ui.md)。

**选型原则。** 库的 star 数说明它对**自己的规格**测试充分。是否采用，取决于它的行为与 gvim 对用户的承诺是否一致，或者是否愿意把它的行为当作新的规格。下面每项都用同一输入对比了现有实现与候选库。

| 顺序 | 当前实现 | 候选方案 | 结论 |
| --- | --- | --- | --- |
| A | Lip Gloss 样式再转成网格样式 | 已有的 `grid.Style` | 已完成 |
| B | 搜索 glob 转正则、手写 Git 通配符 | [doublestar/v4](https://github.com/bmatcuk/doublestar) | 搜索过滤器已完成；文件树保留手写实现 |
| C | Markdown 高亮、目录各自解析 | [Goldmark v2](https://github.com/yuin/goldmark) | 不做：慢 44 倍，与增量高亮冲突 |
| D | `uniseg` 和 `x/ansi` 分别计算字符宽度 | 已有的 [x/ansi](https://pkg.go.dev/github.com/charmbracelet/x/ansi@v0.11.9#FirstGraphemeCluster) | 已完成，修复光标错位 |
| E | 复刻 Fresh 排序的模糊匹配 | [sahilm/fuzzy](https://github.com/sahilm/fuzzy) | 不做：不支持多词查询，排名不一致 |

## A · 直接生成网格样式（已完成）

`style.New` 的各个角色和 `Decor` 直接是 `grid.Style`，`build` 同时记录颜色来源的主题键。删除了 `Cell`、`definedColor`、`modifiers` 和 `TaggedCell`，82 处调用改为直接读字段，修饰符统一走 `ApplyAttributeNames`。命名 ANSI 色仍是 `ansi.BasicColor`，与原 `lipgloss.Color` 的类型一致，检查器的 `==` 比较不受影响。

- **依赖：** Lip Gloss 在 `go.mod` 中变为 `// indirect`，仍由 `bubbles/v2/textinput` 引入。
- **检查器：** 原来显示“按颜色匹配”的单元格（标签栏、Dock、资源管理器光标行、十六进制视图、欢迎页、编辑区边框等）现在都能给出真实的主题键。
- **复制角色再换色：** 对 `internal/tui` 做了全量排查，凡是复制一个样式后换了颜色的地方，都同时换成新颜色的主题键。颜色不来自主题键时（图片占位编号、对比度修正色、Review Diff 的默认状态色、终端程序自己设置的颜色）记为未知，由检查器按颜色匹配。`withBackground`、`PatchStyle`、终端单元格转换和插件面板的取色函数都会带上键。语法色的查找移到 `style.SyntaxKey`，编辑区、Review Diff、命令面板共用。
- **测试变化：** 检查器原有两个测试断言光标行上的文字背景来自 `editor.bg`，实际画的是 `editor.current_line_bg`，已改为正确的键并校验实际颜色。新增的回归测试都先在未修复的代码上确认失败。

## B · 让库承担通配符匹配

**搜索过滤器（已完成）。** [glob.go](../internal/tui/searchpanel/glob.go) 删除了手写的 `globRegexp` 和正则编译，改用 `ValidatePattern` 加 `MatchUnvalidated`。保留了 `CompileFileGlob` 接口、多模式取并集、无斜杠只匹配文件名和错误提示。逗号和空格分隔改为识别花括号和反斜杠。

实测 20 个用例中 6 个行为不同，已接受库的语义：

| 模式 | 路径 | 原实现 | 现在 | 说明 |
| --- | --- | --- | --- | --- |
| `*.{go,md}` | `a.md` | 不匹配 | 匹配 | 与 VS Code、ripgrep 一致 |
| `a\*.go` | `a*.go` | 不匹配 | 匹配 | 反斜杠是转义符 |
| `src/**.go` | `src/a/b.go` | 匹配 | 不匹配 | 段内 `**` 等同 `*` |
| `{a}.go` | `{a}.go` | 匹配 | 不匹配 | 字面花括号文件名，罕见 |
| `src/**` | `src` | 不匹配 | 匹配 | 搜索只针对文件，无实际影响 |

Git Grep 模式使用同一个输入框，但 git pathspec 不支持花括号，所以交给 git 前先展开：`*.{go,md}` 变成 `*.go` 和 `*.md` 两个 pathspec，支持嵌套和多组花括号，转义的花括号不展开。

**文件树忽略规则（保留手写实现）。** [gitignore.go](../explorer/gitignore.go) 实现的是 gitignore 规则：否定、目录作用域、尾部斜杠、转义和尾部空格，doublestar 不覆盖这些。另外评估了两个 gitignore 专用库，以 git 本身为准：建一个含根目录和子目录 `.gitignore` 的仓库，用 `git ls-files --ignored` 和 `git check-ignore` 得到 41 个路径的真实结果。

| 实现 | 与 git 一致 | 不一致的情况 |
| --- | --- | --- |
| 现有实现 | 41/41 | 无 |
| [go-git](https://github.com/go-git/go-git) 的 `plumbing/format/gitignore` | 40/41 | 允许 `!/node_modules/keepme` 在已忽略的目录里重新包含文件，git 不允许 |
| [sabhiram/go-gitignore](https://github.com/sabhiram/go-gitignore) | 39/41 | `deep/**` 后的 `!deep/ok.md` 没有生效；`q?.md` 没匹配 `q1.md` |

go-git 的 API 与现有实现几乎相同，但只为这一个包就要引入 go-billy、gcfg、x/net 等 5 个模块。sabhiram 自 2021 年后未更新，也不支持子目录 `.gitignore` 的作用域，需要自己写适配。两者都比现有实现更偏离 git，所以保留现有实现。

## C · Markdown 解析（不做）

Goldmark v2 已有稳定版（实测 v2.2.1），早期文档中“发布早期”的判断已过时。不做的原因来自实测：

- **性能：** 1 MiB 文档上 `outline.Scan` 4.5 ms，goldmark 195 ms，慢约 44 倍。`view.go` 的 `markdownHeadingMarks` 在绘制路径上调用 `ScanDoc`，大文件每次重绘会多花约 200 ms。
- **高亮：** goldmark 解析整篇文档，与按窗口、增量的高亮模型冲突。
- **文首元数据：** 不加扩展时，YAML 文首元数据里的 `# xxx` 会被当成标题。
- **规范性：** goldmark 能识别引用和列表里的标题，并正确处理 HTML 块；现有 `outline` 会漏掉或误判。已决定维持现状。若以后需要，在 `outline` 中补规则比换库便宜。

## D · 统一字素簇切分与显示宽度（已完成）

光标移动、CLI 预览、覆盖文字、Review Diff 和换行共 6 个文件改用 `ansi.FirstGraphemeCluster`，与网格渲染使用同一张宽度表。实测两张表在 26 个字素簇中有 2 处不一致，现已按渲染宽度修正并有回归测试：

| 字素簇 | uniseg | x/ansi（渲染） |
| --- | --- | --- |
| 键帽 `1️⃣` | 1 | 2 |
| 泰文 `กำ` | 2 | 1 |

`editor` 包两个测试的对照值也改用 x/ansi，`uniseg` 在 `go.mod` 中变为 `// indirect`，仍由 Bubble Tea 等库引入。

## E · 模糊匹配（不做）

在本仓库 2,517 个真实路径上运行 10 个查询：

- **多词查询：** `theme ed`、`sp fit` 在 sahilm/fuzzy 中为 0 结果；现有实现分别为 21 和 16。
- **排名：** 首位相同 5/10，前五重合 25/50，库的排名并不更好，例如 `model` 把 `theme/model_test.go` 排第一。
- **中文高亮：** 库返回字节位置（`[11 14]`），现有实现返回 rune 位置（`[7 8]`），需要额外转换。
- **产品要求：** [fuzzy](../fuzzy/fuzzy.go) 的包文档承诺与 Fresh 排序完全一致，这是移植的要求。

## 不建议再动的项

以下几项已经实测或核对过依赖图，结论是维持现状。以后若前提变化（比如库补上了缺的能力、性能改善，或者产品不再要求与 Fresh 一致），可以按下面的原因重新评估。

| 项 | 不动的原因 | 何时值得重看 |
| --- | --- | --- |
| C · 用 Goldmark v2 解析 Markdown | 1 MiB 文档上慢约 44 倍（195 ms 对 4.5 ms），而 `ScanDoc` 在绘制路径上，每次重绘都要付这个代价；它整篇解析，与按窗口的增量高亮冲突；不加扩展时会把文首元数据里的 `# xxx` 当成标题 | 大纲改成后台异步扫描、不在绘制路径上时 |
| `outline` 补 CommonMark 规则（引用、列表里的标题，HTML 块） | 已决定不补：补规则会让扫描变复杂、变慢，而扫描同样在绘制路径上 | 有用户报告目录缺标题或误判时，在 `outline` 里按需补规则，比换库便宜 |
| E · 用 sahilm/fuzzy 做模糊匹配 | 多词查询（`theme ed`、`sp fit`）返回 0 结果；首位只有 5/10 一致，排名并不更好；返回字节位置，中文高亮要另做转换；`fuzzy` 包承诺与 Fresh 的排序完全一致，这是移植的要求 | 产品决定不再与 Fresh 排序保持一致时 |
| 文件树的 gitignore 换成库 | 以 git 为准的 41 个路径中，现有实现全对，go-git 错 1 个、sabhiram 错 2 个；go-git 为这一个包要多引入 5 个模块；sabhiram 自 2021 年后未更新，也不支持子目录 `.gitignore` 的作用域 | 现有实现出现与 git 不一致的 bug，而某个库在同一组用例上全对时 |
| 文件树的通配符改用 doublestar | doublestar 只管路径匹配，不懂否定、目录作用域、尾部斜杠这些 gitignore 规则，替换后仍要保留这层手写逻辑，省不了代码 | 同上 |
| 从 `go.mod` 彻底移除 Lip Gloss | gvim 自己的代码已不再导入它，但 `internal/tui/dialog` 用的 `bubbles/v2/textinput` 依赖它（`go mod why -m charm.land/lipgloss/v2`），只能是 `// indirect` | 不再使用 bubbles 的 `textinput` 时 |
| 从 `go.mod` 彻底移除 uniseg | gvim 自己的代码已不再导入它，但 `internal/terminal` 用的 `charmbracelet/ultraviolet` 依赖它，只能是 `// indirect` | 同上，上游不再依赖它时 |

## 交付检查

每项独立验证。以下命令从仓库根目录运行。修改依赖时先执行 `go mod tidy` 并检查 `go.mod` 和 `go.sum` 的差异。

```sh
go test ./...
go vet ./...
golangci-lint run ./...
bash tools/purity_check.sh
bash tools/import_rules_check.sh
git diff --check
```
