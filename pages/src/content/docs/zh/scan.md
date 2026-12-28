---
title: 全量扫描
---

`ocr review` 只审查代码变更。`ocr scan` 审查完整文件，即使没有改动也能使用。 [代码审查](../review/)

## 从一个目录开始 {#directory}

将 `src` 替换为相对于仓库根目录的路径。先预览文件数和行数，再决定是否把文件的完整内容发送给配置的模型。

```bash
ocr scan --path src --preview
```

确认范围后，配置模型，去掉 `--preview` 开始扫描。 [模型配置](../configuration/)

```bash
ocr scan --path src
```

## 指定多个文件或目录 {#paths}

```bash
ocr scan --path src/api,src/checkout.ts
```

## 排除生成文件 {#exclude}

```bash
ocr scan --path src --exclude '**/generated/**,*.pb.go'
```

[审查规则](../review-rules/)

## 扫描整个仓库 {#repository}

省略 `--path` 时，OCR 会扫描整个仓库中符合条件的文件。大型项目建议先预览，再分目录扫描以控制 Token 用量。

大型任务可用 `--max-tokens-budget` 限制总 Token 用量。触及预算时可能只返回部分结果，请检查覆盖范围和警告。 [CLI 参考](../cli-reference/)

```bash
ocr scan --preview
```

```bash
ocr scan
```

## 恢复中断的任务 {#resume}

查找会话 ID，使用原来的审查范围恢复。若输入已变化，请重新运行。

```bash
ocr session list
ocr scan --path src --resume <session-id>
```

[会话查看器](../viewer/) · [CLI 参考](../cli-reference/)
