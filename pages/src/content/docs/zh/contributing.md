---
title: 参与贡献
---

从一个小改动开始，在本地验证后向 `main` 提交 PR。完整规范见 [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/docs/i18n/CONTRIBUTING.zh-CN.md)。

## 贡献方式 {#ways-to-contribute}

| 目标 | 从这里开始 |
|---|---|
| 报告问题，附复现步骤 | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| 讨论功能提案 | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| 寻找适合首次贡献的任务 | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| 了解审查流程 | [系统架构](../architecture/) · [内置工具](../tools/) |
| 扩展内置规则匹配模式 | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| 实现新的内置工具 | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [任务模板](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## 本地开发 {#local-development}

安装 [Go 1.26.10+](https://go.dev/dl/)、Git 和 Make。[Fork 仓库](https://github.com/alibaba/open-code-review/fork)后，将 `YOUR_USERNAME` 替换为你的 GitHub 用户名。

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

预览会列出最近一次提交中将被审查的文件，不调用模型。Windows 下改用 `dist\opencodereview.exe`。

| 命令 | 用途 |
|---|---|
| `make build` | 将 CLI 编译到 `dist/` |
| `make check` | 格式化并执行静态检查 |
| `make test` | 运行 Go 测试并检测数据竞争 |
| `make coverage` | 检查覆盖率是否达到 90% |

开发官网时，在 `pages/` 下依次运行 `npm install` 和 `npm run dev`。VS Code 和 IntelliJ IDEA 插件位于 `extensions/`。

## 编写文档 {#writing-guides}

- 先说明读者要完成的任务，给出能直接运行的示例和预期结果。
- 正文只讲当前用法。破坏性变更和迁移步骤写入发布说明，除非它们会影响读者当前的操作或数据安全。
- 同步更新 `pages/src/content/docs/` 下的所有译文，检查引用这些页面的链接。在 `pages/` 下运行 `npm test` 检查断链。

## AI 辅助开发 {#ai-assisted-development}

- **首次提交 Issue 或 PR 时披露 AI 使用情况**，列出工具和模型。不得在提交中给 AI 署名。
- 理解每行代码，发起审查前亲自检查所有生成的代码和文字，避免让 AI 反复修补。
- 根据自己的理解回答维护者的问题。AI 只能用于翻译或润色回复。

如果无法遵守这些要求，请关闭你的 Issue 或 PR。

## 提交 PR {#pull-request}

1. 大改动先开 Issue 讨论。每个 PR 只做一件事，行为变更同步更新测试和文档。
2. 使用 LF 换行。新增源码后运行 `make license-add` 添加 SPDX 头，再运行 `make check`、`make test` 和 `make build`。
3. 提交信息和 PR 标题采用简短的 Conventional Commits 格式，如 `docs(cli): clarify setup`。不得包含跳过 CI 的指令。
4. 推送到自己的 Fork，填写 PR 模板并确认 CI 通过。首次提交 PR 时按机器人提示签署 Alibaba Open Source CLA。
