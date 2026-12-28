---
title: 代码审查
---

`ocr review` 只审查代码变更。`ocr scan` 审查完整文件，即使没有改动也能使用。 [全量扫描](../scan/)

## 审查本地变更 {#workspace}

先确认哪些文件会被审查、哪些被排除。预览不会调用模型：

```bash
ocr review --preview
```

默认范围包括已暂存、未暂存的变更，以及未被 Git 忽略的未跟踪文件。文件缺失时，先看排除原因再调整规则。

原生审查前请先配置模型。OCR 会将选中的变更和相关代码上下文发送给该供应商。 [模型配置](../configuration/)

```bash
ocr review
```

## 审查分支 {#branch}

```bash
ocr review --from main --to HEAD
```

只审查当前分支与 `main` 分叉后提交的变更，不含未提交的修改。请将 `main` 替换为实际的目标分支。

## 审查单个提交 {#commit}

```bash
ocr review --commit HEAD
```

将 `HEAD` 替换为提交哈希即可审查更早的某次变更。

## 分析变更影响 {#analysis}

普通审查关注代码中可能存在的缺陷。加上 `--analysis`，OCR 会并行分析**行为发生了什么变化、谁会受到影响、合并前还需要确认什么**。

例如，某个 PR 将空购物车结算时的响应从 `200` 改为 `400`。即使这符合需求，合并前也值得确认旧版客户端能否正确处理这个错误。

在 PR 分支上运行以下命令，与目标分支 `main` 比较：

```bash
ocr review --from main --analysis
```

也可以审查本地变更（`ocr review --analysis`）或单个提交（`ocr review --commit HEAD --analysis`）。

运行 `ocr viewer`，打开同一会话，在 **Review** 中查看问题，在 **Analysis** 中查看影响报告。点击引用编号即可核对依据。

> 分析会额外消耗 Token，不能与 `--preview`、`--resume` 或 `--format sarif` 一起使用。即使审查成功，分析也可能未完成，请单独检查 **Analysis** 的状态。

## 补充业务背景 {#context}

用一句话描述本次变更的预期行为，或传入一份简短的需求文件。长期适用的规范则写进项目规则。

```bash
ocr review --background "Reject orders with an empty cart."
```

```bash
ocr review --background-file requirements.md
```

[结合需求审查](../reviewing-requirements/) · [审查规则](../review-rules/)

## 控制审查投入 {#effort}

日常快速检查可用 `low`。未另行配置时默认是 `medium`。重要变更可用 `high`，允许更多轮审查，可能花费更多时间和 Token。

```bash
ocr review --effort low
```

## 读懂审查结果 {#results}

先看摘要中的审查文件数和警告。零条评论只表示没有报告问题，不代表所有文件都审查过。若审查被跳过，请预览范围；若只完成了部分审查，先确认哪些文件没被覆盖。

根据文件路径和行号核对每条建议。打开会话可以对比两次审查结果并标记已修复的问题。 [会话查看器](../viewer/)

## 恢复中断的任务 {#resume}

查找会话 ID，使用原来的审查范围恢复。若输入已变化，请重新运行。

```bash
ocr session list
ocr review --resume <session-id>
```

[CLI 参考](../cli-reference/) · [常见问题](../faq/)
