---
title: 贡献
sidebar:
  order: 13
---

OCR 是 Apache-2.0 许可下的开源项目。欢迎 bug 报告、文档修复与代码贡献。本页为
快速参考；权威版本位于
[`CONTRIBUTING.md`](https://github.com/alibaba/open-code-review/blob/main/CONTRIBUTING.md)。

## 贡献方式 {#ways-to-contribute}

不写 Go 也能帮上忙：

- **Bug 报告**——开一个带复现步骤的
  [GitHub issue](https://github.com/alibaba/open-code-review/issues/new/choose)。
- **功能请求**——在
  [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas)
  开帖或开 feature-request issue。
- **文档**——错别字、缺失示例、失效链接——这些 PR 通常最快被合并。
- **评审其他 PR**——非维护者的评论有助于减轻评审者负担。
- **代码**——bug 修复、性能优化、新功能。

## 本地开发设置 {#local-development-setup}

### 前置条件 {#prerequisites}

- [Go ≥ 1.26.10](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

### 获取源码 {#getting-the-source}

```bash
# Fork on GitHub, then:
git clone https://github.com/<your-username>/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git

make build       # writes dist/opencodereview (dist/opencodereview.exe on Windows)
make test        # LC_ALL=C go test -v -race -count=1 ./...
```

> `upstream` remote 是只读的。推送到 `origin`（你的 fork）并从那里发起 PR。

### 运行本地构建 {#running-your-local-build}

```bash
./dist/opencodereview review --preview        # macOS / Linux
.\dist\opencodereview.exe review --preview   # Windows (PowerShell / cmd)
```

为方便起见，在 `~/bin/ocr-dev` 放一个指向 `dist/opencodereview` 的符号链接，即可在
任意仓库调用 `ocr-dev`。

### Make target {#make-targets}

| Target | 作用 |
|---|---|
| `make build` | 为当前平台构建 → `dist/opencodereview`（Windows 上是 `dist/opencodereview.exe`）。 |
| `make build-darwin-amd64` | 交叉编译 macOS Intel。 |
| `make build-darwin-arm64` | 交叉编译 macOS Apple Silicon。 |
| `make build-linux-amd64` | 交叉编译 Linux x86_64。 |
| `make build-linux-arm64` | 交叉编译 Linux ARM64。 |
| `make build-windows-amd64` | 交叉编译 Windows x86_64。 |
| `make build-windows-arm64` | 交叉编译 Windows ARM64。 |
| `make build-all` | 全部六个交叉编译二进制（linux/darwin/windows × amd64/arm64）。 |
| `make sha256sum` | 为构建产物生成 `sha256sum.txt`。 |
| `make dist` | `clean → build-all → sha256sum`。CI 运行的内容。 |
| `make test` | 带 race 检测运行测试。 |
| `make clean` | 删除 `dist/`。 |

## 分支与提交约定 {#branching-and-commit-conventions}

### 分支前缀 {#branch-prefixes}

| 前缀 | 用途 |
|---|---|
| `feat/` | 新功能 |
| `fix/` | Bug 修复 |
| `docs/` | 仅文档 |
| `refactor/` | 无行为变更的重构 |
| `test/` | 仅测试变更 |
| `chore/` | 构建 / CI / 工具 |

```bash
git checkout main
git pull upstream main
git checkout -b feat/anthropic-streaming
```

### 提交信息 {#commit-messages}

[Conventional Commits](https://www.conventionalcommits.org/) 格式：

```
<type>(<scope>): <short summary>

[optional body explaining the why]
```

示例：

```
feat(viewer): add session search
fix(llm): handle timeout errors in Anthropic API calls
docs(readme): clarify endpoint resolution priority
refactor(viewer): extract task-card rendering into helper
```

**PR 标题**也用相同格式，以便在生成的 changelog 中整洁显示。

`PR Commit Policy` 会检查 PR 标题以及每条提交的完整信息（包括正文），不区分大小写。
请勿包含 `[skip ci]`、`[ci skip]`、`[no ci]`、`[skip actions]`、`[actions skip]`，
或单独一行的 `skip-checks: true` / `skip-checks:true`。

检查失败时，请修改 PR 标题，或在你的贡献分支上重写相关提交的信息。
新增一条不含这些指令的提交，无法消除历史提交中的违规内容。
PR 描述可以讨论这些指令，不在检查范围内。

## 项目结构 {#project-layout}

```
open-code-review/
├── acp/                       # 独立的 CLI ACP（Agent Client Protocol）适配器
├── cmd/opencodereview/        # CLI 入口——参数解析、分发
├── docs/                      # 本地化 README 与贡献指南
├── imgs/                      # README 图片与标志
├── internal/
│   ├── agent/                 # 评审 agent 逻辑、子 agent 分发
│   ├── chatgptauth/           # ChatGPT OAuth 与凭据管理
│   ├── config/                # 模板、规则、白名单、内嵌 JSON
│   ├── delegate/              # 无需调用 LLM 的审查规范生成
│   ├── diff/                  # Git diff 解析
│   ├── gitcmd/                # Git 子进程运行器
│   ├── llm/                   # LLM 客户端与端点解析
│   ├── llmloop/               # Review 与 Scan 共用的 LLM 工具调用循环
│   ├── mcp/                   # MCP 客户端与工具适配器
│   ├── model/                 # 数据结构（LlmComment、Diff……）
│   ├── pathutil/              # 路径工具
│   ├── release/               # 发布产物命名一致性检查
│   ├── scan/                  # 全文件代码审查
│   ├── session/               # JSONL 会话写入器
│   ├── stdout/                # 可静音的 stdout writer
│   ├── suggestdiff/           # 建议 diff 渲染
│   ├── telemetry/             # OpenTelemetry 配置 + 辅助
│   ├── tool/                  # 工具注册表 + provider 实现
│   └── viewer/                # 浏览审查会话的内嵌 HTTP UI
├── pages/                     # 官网 Landing Page 与文档（独立 React app）
├── plugins/                   # 编码代理集成（Claude Code、Codex、OpenCode 等）
├── extensions/                # VS Code 与 IntelliJ IDEA 扩展、共享前端
├── examples/                  # CI 配方（GitHub Actions、GitLab CI）
├── skills/                    # 审查与委托技能定义
├── scripts/                   # 安装、发布与仓库检查脚本
├── npm/                       # 各平台 optional dependency 包
└── bin/                       # NPM wrapper（Node）
```

多数贡献触及 `internal/agent/`、`internal/tool/` 或 `internal/llm/`。
`cmd/opencodereview/` 中的 CLI 层有意保持精简——负责参数解析与命令分发。

## AI 参与辅助开发 {#ai-assisted-development}

使用 AI 协助开发完全没有问题，如果它能让贡献变得更轻松，我们也很高兴。我们无法接受的是：模型生成的代码未经阅读就直接进入提交，其中的冗余和错误无人清理。这类提交会拖慢评审沟通，也让拉取请求更难推进。

如果 AI 参与了你的开发过程，请遵守下面的规则。

### 规则: {#rules}

1. **您必须在初始问题或拉取请求中披露您使用了 AI/LLM，以及您使用的工具/模型等。**
2. 您应当理解 AI 写出的每行代码，了解 AI 做了什么。
3. 当审查者询问某处改动的原因，您需要作出解释，不论这是您写的还是 AI 写的。您对维护者问题和审查意见的回答，其实质内容必须出自您本人的理解；AI/LLM 仅可用于翻译或语言润色，不得用于替您生成回答。
4. 您的 PR 中不应该出现 `AI 生成 -> 修复 -> 修复 -> 修复` 多次这样的循环，这可能显示您并没有审查 AI 生成的代码，而是在出现问题后再让 AI 自己修复，循环往复。
5. 您必须在主动请求任何成员为您审查之前，先自己审查所有由 AI/LLM 生成的代码、文本等内容。
6. 您不得将提交记录归于 AI/LLM，包括通过“Assisted-by”、“Co-developed-by”或类似的提交尾部。
7. 请勿编写冗长的提交信息，重要的信息应该放在 PR 简介而不是被折叠的提交信息里。
8. 如果您感到不愿或无法做到以上所有事项，请关闭您的问题或拉取请求。

谢谢！

## 许可证头 {#license-headers}

每个源文件（`.go`、`.js`、`.mjs`、`.ts`、`.tsx`、`.kt`、`.kts`、`.sh`、`.py`、`.css`）都必须包含 SPDX 许可证头。创建新文件后请运行：

```bash
make license-add
```

此命令会自动添加所需的许可证头。CI 会拒绝缺少许可证头的 PR。

## 代码质量检查 {#code-quality-checks}

开 PR 前：

```bash
make check      # 格式化、静态检查、验证许可证头
make test       # race-enabled, runs in CI on every push
make build      # smoke test the binary builds
```

CI 在每次推送时运行同一套，不会有意外。

## 添加新工具 {#adding-new-tools}

本节介绍内置 Agent 的源码级变更，而非运行时配置。核心工具变更需要测试和
benchmark 验证。外部业务上下文请使用 [MCP 服务器](../mcp/)。

一个工具有两部分：

1. [`internal/config/toolsconfig/tools.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json)
   中的 **JSON 定义**：name、description 与 LLM 看到的 JSON-schema 参数。
2. 在 `internal/tool/definitions.go` 注册的 **Go provider**，含实际实现。

两者都存在，新工具名才能工作。现有六个见[工具](../tools/)，可当作模板。

在适用模板的 `MAIN_TASK.tools` 数组中选择工具。review 和 scan 各自维护列表；
顺序会影响模型请求，应保持稳定。若只需在 review 规划中描述工具而不允许调用，
将其加入 `PLAN_TASK.tool_references`。工具定义不应包含任务归属标志，
定义中的名称必须与目录条目名称一致。

这些列表选择模型请求中的定义，不是执行沙箱。MCP 发现和 review 特有的完成、过滤协议
仍由现有任务适配器负责。其他辅助任务不使用这些目录绑定；不支持的 `tools` 或
`tool_references` 字段会被拒绝，而不是静默忽略。

## 添加新规则模式 {#adding-new-rule-patterns}

编辑 `internal/config/rules/system_rules.json` 把新 glob 映射到规则文档，并在
`internal/config/rules/rule_docs/` 下添加对应 markdown。规则文档按模式一个文件存放
（英文）。`language` 配置只在 system prompt 追加一条指示模型以该语言响应的指令；
它不会切换 rule-doc 文件。

## PR 流程 {#pr-process}

1. **大改动先开 issue。** 提前对齐方向，好过在代码评审时才发现分歧。
2. **每个 PR 一个逻辑变更。** 若有两个无关修复，提两个 PR。
3. **更新测试。** 行为变更需测试覆盖——`make test` 必须通过。
4. **更新文档。** 若变更影响参数、config key 或评审流水线，同时更新本文档站
  （在 [`docs/`](https://github.com/alibaba/open-code-review)）与任何相关内联帮助。
5. **填写 PR 模板。** 维护者会评审，通常几个工作日内。

## 让你的 PR 更快被处理 {#tips-for-faster-pr-reviews}

希望你的 PR 尽快被审查和合并？以下做法会有所帮助：

- **尽早签署 CLA** — 很多首次贡献者因为忽略了 CLA bot 的评论而被卡住。一旦 bot 提示，请立即签署贡献者许可协议——未签署 CLA 的 PR 无法被合并。
- **确保所有 CI 检查通过** — CI 未通过的 PR 不会被审查。推送前请在本地运行 `make test` 和 `make build`，提前发现问题。
- **保持改动聚焦且精简** — 只做一件事的 PR 远比混杂无关改动的 PR 更容易审查。越小的 PR 审查越快，需要多轮修改的可能性也越低。
- **撰写清晰、准确的描述** — 说明改了*什么*以及*为什么*。描述必须与实际 diff 一致——两者不符会让审查者失去信任。如果开发过程中范围发生了变化，请在请求审查前更新描述。
- **为行为变更编写测试** — 没有测试的新功能或缺陷修复会引发疑问。测试能证明正确性，并帮助审查者理解预期行为。
- **遵循现有代码风格** — 与周围代码的风格、命名规范和架构保持一致。一致性降低审查者的认知负担，也避免纯风格相关的评论。
- **及时回应反馈** — 审查者提出修改意见后，请尽快处理以缩短审查周期。如果有不同意见，请解释你的理由而不是忽略评论。

## 贡献者许可协议（CLA） {#contributor-license-agreement-cla}

本项目要求 Alibaba Open Source CLA。首次开 PR 时会有 bot 贴链接——电子签署
（一分钟）。后续 PR 无需重签。

## 首次贡献？ {#first-contribution}

找标了
[`good first issue`](https://github.com/alibaba/open-code-review/labels/good%20first%20issue)
或 [`help wanted`](https://github.com/alibaba/open-code-review/labels/help%20wanted)
的 issue。多数体量小且自包含，issue 描述里有足够上下文，便于上手。

## 另见 {#see-also}

- [架构](../architecture/)——修改 `internal/agent/` 前你需要的心智模型。
- [工具](../tools/)——现有工具长什么样。
- 完整贡献指南：
  [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/CONTRIBUTING.md)
