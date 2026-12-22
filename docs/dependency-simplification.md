# gvim 依赖替换与代码简化交接

**A、B（搜索过滤器）、C（目录扫描）、D 已实施；E 和文件树的 gitignore 换库经实测决定不做；Markdown 高亮换 limn 做了原型后决定不换。第二轮全仓库盘点（F 节）换了版本比较、复数规则、行级差异，并合并了重复的原子写文件和自然排序；SSH 配置和词级差异试换后不采用。** 本文记录每项的结论和依据，供后续判断是否重新评估。

调研基线为 `fe26189`，Go 1.27.3。Chroma 已由 `ekesti.dev/limn v0.10.1` 替代，增量高亮已落地。文中的行数统计包含注释和空行，仅表示审查范围。

项目是纯 Go 的跨平台终端编辑器，支持本地和远程工作区。目标是减少重复实现和需要长期维护的规则。保持单文件部署、无 CGO、现有用户行为和包依赖方向。参见 [README](../README.md)、[架构](architecture.md)和 [UI 文档](ui.md)。

**选型原则。** 库的 star 数说明它对**自己的规格**测试充分。是否采用，取决于它的行为与 gvim 对用户的承诺是否一致，或者是否愿意把它的行为当作新的规格。下面每项都用同一输入对比了现有实现与候选库。

| 顺序 | 当前实现 | 候选方案 | 结论 |
| --- | --- | --- | --- |
| A | Lip Gloss 样式再转成网格样式 | 已有的 `grid.Style` | 已完成 |
| B | 搜索 glob 转正则、手写 Git 通配符 | [doublestar/v4](https://github.com/bmatcuk/doublestar) | 搜索过滤器已完成；文件树保留手写实现 |
| C | Markdown 高亮、目录各自解析 | [goldmark v2](https://github.com/yuin/goldmark)、limn 自带的 Markdown 语法 | 目录已改用 goldmark v2；高亮做了原型，决定不换 |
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

## C · Markdown（目录已改用 goldmark v2；高亮经原型决定不换）

**目录扫描（已完成）。** [outline.go](../outline/outline.go) 删除了手写的 ATX、setext 和围栏识别，改为用 goldmark v2 解析后遍历标题节点，文件从 324 行减到 180 行。YAML 文首元数据仍先跳过，没有文字的标题不列出。行为按 CommonMark 走：引用块和列表项里的标题会列出；HTML 块和 HTML 注释里的 `#` 行、引用块后续行下面的 `---` 不再算标题；多行 setext 标题定位到段落第一行，标题文字是各行拼接。和 Fresh 逐行扫描的 `markdown_toc.ts` 因此有差异，见 [sidebar.md](sidebar.md)。

**候选库对比。** 标题正确性用 CommonMark 0.31.2 规范的 652 个例子，以规范给出的 HTML 里的 `<h1>`~`<h6>` 为准。速度是标题遍历的中位数；“真实”是仓库内 Markdown 拼成的 1 MiB，“行内密集”是满篇加粗、链接、行内代码的 1 MiB。体积是单独编译一个最小程序的增量。

| 方案 | 维护 | 规范例子 | 标题行号 | 真实 1 MiB | 行内密集 1 MiB | 二进制增量 |
| --- | --- | --- | --- | --- | --- | --- |
| 原手写 `outline` | — | 638/652 | 有 | 0.8 ms | 0.4 ms | 0 |
| [goldmark v2](https://github.com/yuin/goldmark) v2.2.1（采用） | 活跃；README 仍称“发布早期” | 652 | 有，每个节点带起始位置 | 5.2 ms | 14 ms | +0.8 MB |
| goldmark v1.8.8 | 活跃，5.1k star，零依赖 | 652 | 有，来自块的行信息 | 11.6 ms | 36 ms | +0.9 MB |
| [rsc.io/markdown](https://github.com/rsc/markdown) | 没有发布过版本，README 写“Work in progress” | 652 | 有 | 9.1 ms | 13 ms | +0.8 MB |
| [golang-commonmark](https://gitlab.com/golang-commonmark/markdown) | 2021 年后无更新，多 4 个依赖 | 652 | 有 | 16 ms | 34 ms | +1.0 MB |
| [gomarkdown](https://github.com/gomarkdown/markdown) | 活跃，没有发布过版本 | 640 | 无 | 10 ms | 29 ms | +0.8 MB |
| [blackfriday v2](https://github.com/russross/blackfriday) | 基本停更 | 640 | 无；CRLF 下 `---` 标题识别失败 | 10 ms | 35 ms | +0.5 MB |
| [gotreesitter](https://github.com/odvcencio/gotreesitter) v0.59 | 活跃，未到 1.0 | 651 | 有 | 全量 192 ms，增量中位数 1.3 ms（最差 58 ms） | 347 ms | +10.7 MB（只含 Markdown 语法） |

goldmark v2 在真实文档上约比原实现慢 6 倍，行内密集时约 38 倍。实际开销是每次文本变化一次：滚动条的标题标记按文本变化缓存（`view.go` 的 `markdownHeadingMarks`），侧栏目录的重扫有防抖，并不是每次重绘都扫描。

**更正。** 本节早先写的“慢 44 倍（195 ms 对 4.5 ms）”“每次重绘都要扫描”“v2 已不是发布早期”都不成立。195 ms 很可能来自当时探针里按字节偏移逐个数换行的写法（这次的探针一开始也因此测出 31 ms），旧探针已删除，无法复核。

**编辑区高亮（做了原型，决定不换）。** 把 `md` 改走 limn 自带的 Markdown 语法，再按记号文字把 limn 的通用类别映射回加粗、斜体、删除线、链接、引用、标题，约 30 行。能删掉 `markdown.go` 的块解析和 `markdown_inline.go` 里只供它用的行内解析，约 450 行；页面视图用到的 `MarkdownFences`、`MarkdownInlineMarkers`、`MarkdownTables`、`MarkdownBlockImage` 仍是自研。界面测试全部通过，`syntax` 包有 3 个测试失败，对应这些效果丢失：

- setext 标题（`===`、`---` 下划线）不着色；
- `***粗斜体***` 只有加粗，加粗里嵌套的斜体不着色；
- 链接目标、`<https://…>` 自动链接和裸 URL 不按链接着色；
- 引用块里的加粗、斜体被整行引用色覆盖；
- 表格的 `|` 不着色；
- 缩进代码块不当代码着色，里面的 `*x*` 反而被当成斜体；
- 未知语言或没有语言的围栏，内容不按字符串着色。

文首元数据的键、分隔线和任务框的类别可以在映射里补回。丢失的都是每天能看到的效果，缩进代码里的 `*x*` 还会被错标成斜体，代价大于删掉的 450 行，所以保留手写高亮。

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

## F · 第二轮盘点（全仓库）

按“能用口碑好的第三方库就不自研”的原则，对全仓库（不含 `refs/`）重新盘点了一遍。结果：

| 项 | 改动 | 结果 |
| --- | --- | --- |
| 版本号比较 | [updatecheck.go](../updatecheck/updatecheck.go) 的 `Compare`/`parseVersion` 改用 [hashicorp/go-version](https://github.com/hashicorp/go-version) v1.9.0（MPL-2.0，与本项目的 GPL-3.0 兼容） | 已完成；原有 17 个比较用例全部不变 |
| i18n 复数规则 | [i18n.go](../i18n/i18n.go) 的 `PluralCategory` 改用 `golang.org/x/text/feature/plural`（x/text 原已在依赖里） | 已完成；原来覆盖的语言在 0~1000 及百万级上结果全部一致；原来按英语规则处理的语言（pl、ar、he、lt、lv、ro 等）现在得到正确的 CLDR 类别，pt-PT 的 0 改为 other |
| 行级文本差异 | [diff.go](../diff/diff.go) 改用 [go-udiff](https://github.com/aymanbagabas/go-udiff)（gopls 的 Myers 实现）的 `lcs.DiffLines`，202 行减到 70 行 | 已完成，见下文 |
| 原子写文件 | `workspace`、`internal/daemon`、`internal/pluginhost`、`updatecheck` 各自手写的“临时文件 + fsync + 重命名”改用仓库自己的 `atomicfile` | 已完成；导入规则相应放开（`workspace`、`internal/daemon` 可导入 `atomicfile`，`updatecheck` 不再是 R3 叶子包，只能导入 `atomicfile`）。新文件仍是 0600；插件显式指定的权限仍会应用到已有文件 |
| 文件名自然排序 | 远程文件树删掉自己的一份，改用 `explorer.NaturalCompare` | 已完成；顺带修复远程树在 `v1`/`v01` 这类等值数字上与本地树排序不一致（有回归测试） |
| SSH 配置解析 | 试换 [kevinburke/ssh_config](https://github.com/kevinburke/ssh_config) v1.6.0 | **不采用**，见下文 |
| Review Diff 词级差异 | 试换 go-udiff | **不采用**：结果仍是最小差异，但约一半的编辑行配对位置不同，原实现的高亮更自然（如原来标 `i, `，换库后标 ` i,`） |

**行级差异的细节。** go-udiff 有一个不可调的搜索深度上限（未导出的 `maxDiffs = 100`），超过后把中间整段当成一次修改：2000 行、每 20 行改一处的文件只得到 51 个覆盖 2062 行的大块。所以 `diff.Lines` 对它留下的两侧都有内容的块再差异一次，直到块内没有公共行或 1 秒期限到。实测：两份完全不同的百万行文本从 2.6 秒降到 76 µs；百万行、每 5 行改一处，1.0 秒内找全 20 万个块（原实现超时只给出一个块）；2000 行规模下各种间隔的输出与原实现完全相同。代价是改动超过约 100 处时不再保证最小：300 个真实编辑样例中 6 个多标了最多 6 行。新增 `TestLinesManyScatteredChanges` 锁定再差异的行为。

**SSH 配置为什么不换。** 这个库比现有实现更偏离 OpenSSH，而且有一处会让用户完全连不上：

- 只认 `Match host` 和 `Match all`，遇到 `Match exec`、`Match user` 等写法整个文件解析失败，所有 SSH 连接随之失败（现有实现跳过这些块）；
- `Host a?` 会匹配 `a`（OpenSSH 要求恰好一个字符）；值里的 `#` 一律当注释；单引号不再去掉；`Match host a user b` 被误读；
- 词法分析在长行上是平方级：单行 64 KiB 要 1.2 秒，256 KiB 要 12.7 秒；被 `Include` 的文件没有大小上限。

它带来的 `Include` 和 `Match host` 支持，不足以抵消这些问题。

**盘点中确认保留的自研代码**（理由是移植 Fresh 的行为、沙箱需要的限额，或者库更差）：`plugin/pattern`（需要步数预算和取消，gopher-lua 自带的模式匹配没有）、插件沙箱里的 JSON/正则/格式化、`encoding/legacy.go`（对应 Fresh 的编码探测）、`atomicfile`（保留属主、xattr、符号链接，renameio 等库不保留）、`fsops` 的复制和重命名（不覆盖发布、取消、原子不替换重命名）、键位、主题、设置、模糊匹配排序、LSP 片段语法、剪贴板、按字节预算的 LRU、分页大文件缓冲区与撤销历史。

## 不建议再动的项

以下几项已经实测或核对过依赖图，结论是维持现状。以后若前提变化（比如库补上了缺的能力、性能改善，或者产品不再要求与 Fresh 一致），可以按下面的原因重新评估。

| 项 | 不动的原因 | 何时值得重看 |
| --- | --- | --- |
| E · 用 sahilm/fuzzy 做模糊匹配 | 多词查询（`theme ed`、`sp fit`）返回 0 结果；首位只有 5/10 一致，排名并不更好；返回字节位置，中文高亮要另做转换；`fuzzy` 包承诺与 Fresh 的排序完全一致，这是移植的要求 | 产品决定不再与 Fresh 排序保持一致时 |
| 文件树的 gitignore 换成库 | 以 git 为准的 41 个路径中，现有实现全对，go-git 错 1 个、sabhiram 错 2 个；go-git 为这一个包要多引入 5 个模块；sabhiram 自 2021 年后未更新，也不支持子目录 `.gitignore` 的作用域 | 现有实现出现与 git 不一致的 bug，而某个库在同一组用例上全对时 |
| 文件树的通配符改用 doublestar | doublestar 只管路径匹配，不懂否定、目录作用域、尾部斜杠这些 gitignore 规则，替换后仍要保留这层手写逻辑，省不了代码 | 同上 |
| SSH 配置解析换成 kevinburke/ssh_config | 不支持的 `Match` 写法会让所有 SSH 连接失败；多处偏离 OpenSSH；长行解析平方级变慢（见 F 节） | 库支持全部 `Match` 条件、与 OpenSSH 的匹配规则一致时 |
| Review Diff 词级差异换成 go-udiff | 仍是最小差异，但约一半编辑行的高亮位置变得不自然 | 不再在意高亮落在哪一侧时 |
| 远程文件改用 SFTP（pkg/sftp） | 远程主机必须开启 sftp-server，而现在只要求 POSIX `sh`；为没有 sftp 的主机保留后备方案的话，几乎删不掉代码 | 决定放弃“远程只需 sh”这一前提时 |
| 单元格网格换成 ultraviolet 的 Buffer | 要改 217 个文件，主题键记录仍需自研，SGR 输出也会变 | 网格需要大改时一并考虑 |
| SSH 密码钥匙串换成 zalando/go-keyring | Linux 上已保存的密码换库后会找不到一次；多两个依赖；没有超时控制 | 需要支持 Windows 钥匙串时 |
| UTF-16 编解码换成 x/text | 孤立代理项和奇数结尾字节会被静默替换成 U+FFFD，不再报错，保存后丢数据 | x/text 提供严格模式时 |
| 打开链接换成 pkg/browser | 只省约 30 行，还要额外屏蔽它往终端里写输出 | — |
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
