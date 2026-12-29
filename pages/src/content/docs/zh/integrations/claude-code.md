---
title: Claude Code
---

安装打包的命令，使 OCR 在 [Claude Code](https://docs.anthropic.com/en/docs/claude-code)
内端到端运行——评审 diff、分类发现，并自动应用值得采纳的修复。

## 安装

在 **Claude Code 内**运行这两条命令：

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

这会注册 `/open-code-review:review` slash 命令，并保持可通过 `/plugin` 更新。

## 发起审查 {#usage}

`/open-code-review:review` → [模型配置](../configuration/)

`/open-code-review:delegate-review` → [委托模式](../integrations/delegate/)

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

<details>
<summary>命令做什么</summary>

命令 prompt 很短——三步：

1. **运行评审。** 用从你请求推断的参数调用 `ocr review --audience agent`
   （描述了需求上下文时加可选 `--background`）。输出在 5 分钟超时内捕获。
2. **过滤与评估。** 把每条评论分为 **High** / **Medium** / **Low**。低置信
   （疑似误报、吹毛求疵、缺上下文）评论被静默丢弃；其余展示。
3. **修复。** 对值得采纳的 High/Medium 项自动应用修复。与
   [Agent Skill](../agent-skill/) 不同，此命令**默认自动修复**——它是“评审并
   清理”工作流的合适选择，而非“给我看 diff”工作流。

若你想让命令在修改代码前先询问，或收紧分级标准，编辑你本地的 prompt 副本。Claude
Code 每次调用都重新读取命令，因此无需重启。

</details>

<details>
<summary>手动安装命令文件</summary>

若想跳过 plugin marketplace，把命令文件直接放进 `.claude/commands/`。这会注册为
`/open-code-review`（无 `:review` 后缀）。

**项目级**（随仓库提交，团队共享）：

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**用户级**（机器上每个项目可用）：

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

</details>

[常见问题](../faq/)
