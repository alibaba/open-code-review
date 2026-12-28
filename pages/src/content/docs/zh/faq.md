---
title: 常见问题
---

## 配置与启动

### `no valid LLM endpoint configured`

在终端运行 `ocr config provider`。如果想复用编程 Agent 的模型，请改用委托模式。 [模型配置](../configuration/) · [委托模式](../integrations/delegate/)

### `ocr llm test` 显示错误的来源

先看 `Source`。已保存的供应商优先于环境变量中的端点。临时切换可用 `--provider`。 [高级配置](../advanced-configuration/#configuration-file)

### `ocr llm test` 返回 401 / 403

检查凭证是否属于所选供应商、是否过期，以及是否有权访问目标模型。请在本地重新配置，不要把凭证发到 Agent 对话里。

```bash
ocr llm test
```

### `not a git repository`

进入 Git 仓库再运行，或传入 `--repo /path/to/repo`。

### "No tool calls parsed"（本地模型 / Ollama）

检查模型和端点是否支持原生工具调用。若本地模型响应较慢，请检查超时设置。 [高级配置](../advanced-configuration/#超时)

## 过滤与规则

### 我的文件没被审查

在原命令后加 `--preview` 查看排除原因，不会调用模型。例如，检查最近一次提交：

```bash
ocr review --commit HEAD --preview
```

[审查规则](../review-rules/#how-files-are-filtered)

### 我的自定义规则没触发

检查 `Source` 和 `Pattern`。第一条匹配的规则生效，请把更具体的路径放在前面。

```bash
ocr rules check src/api/user.go
```

## 审查

### 怎么确认某个文件被审查过？

在 `ocr viewer` 中打开会话，查看 **Files Reviewed**。审查过的文件也可能没有评论。 [会话查看器](../viewer/)

### Token threshold exceeded

将大改动拆成较小的提交，或排除生成文件。先试着缩小范围再考虑提高限制。

### 如何开启审查规划？

运行 `ocr review --plan`，OCR 会在本次审查中按需生成计划。默认关闭。

### "Max tool requests reached"

模型用尽了工具调用轮数。先在会话中检查是否有重复报错，再决定是否调高 `--max-tools`。 [会话查看器](../viewer/)

### 为什么有审查结果，命令却返回失败？ {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

超时或供应商错误可能导致部分变更未审查。先看警告和 `manifest.coverage.failed`，确认遗漏范围后再重试。 [退出码](../cli-reference/#exit-codes)

## 输出与集成

### 为什么 `--audience agent` 仍有终端输出？

`--audience agent` 关闭进度显示，但 stderr 仍会报告错误。单独保存 JSON：

```bash
ocr review --audience agent --format json -o review.json
```

### `comments: []` 是没发现问题，还是没有审查？ {#json-output-is-filesreviewed-0-comments}

`skipped` 表示没有执行审查。`complete` 且 `comments` 为空表示选中的范围已经审查完，但未报告问题。 [JSON](../cli-reference/#json)

### 审查记录保存在哪里？

`<OCR_HOME>/sessions/` (`~/.opencodereview/sessions/`) · [高级配置](../advanced-configuration/)

## 性能与成本

### 在哪里看 Token 用量？

运行 `ocr viewer`，打开对应会话的 **Token Usage**。 [会话查看器](../viewer/) · [遥测](../telemetry/)

### 如何降低审查成本？

排除生成文件，快速检查时用 `--effort low`。大型变更可设置 Token 预算，注意检查审查是否完整。 [高级配置](../advanced-configuration/)

```bash
ocr review --effort low --exclude '**/generated/**'
```

## 隐私与安全

### OCR 会把我的代码发到别处吗？

`review` 会将变更和相关代码发送到所选模型端点，`scan` 会发送完整文件。委托模式使用宿主 Agent 的模型。本地日志也可能包含代码。 [遥测](../telemetry/#content-logging)

### OCR 会自动隐藏代码中的密钥吗？

OCR 不会自动对文件内容中的密钥脱敏。发送前请从变更及相关上下文中移除敏感信息。请勿在公开 Issue 中粘贴敏感日志。

## 版本与卸载

### 在哪里查看更新日志？

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)

### 如何卸载？

[安装](../installation/) · [高级配置](../advanced-configuration/)
