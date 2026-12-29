---
title: Code Scan
---

Use `ocr review` for changes and `ocr scan` for whole files, even without a diff. [Code Review](../review/)

## Start with one directory {#directory}

Replace `src` with a path relative to the repository root. Preview the file and line counts before sending full file contents to your configured model.

```bash
ocr scan --path src --preview
```

If the selection looks right, connect a model and run the same command without `--preview`. [Model Configuration](../configuration/)

```bash
ocr scan --path src
```

## Select files or directories {#paths}

```bash
ocr scan --path src/api,src/checkout.ts
```

## Exclude generated files {#exclude}

```bash
ocr scan --path src --exclude '**/generated/**,*.pb.go'
```

[Review Rules](../review-rules/)

## Scan the repository {#repository}

Without `--path`, OCR scans all eligible files. For large projects, preview first and scan in smaller batches to control token use.

For large runs, set `--max-tokens-budget` to limit total token use. The run can stop with partial results, so check coverage and warnings. [CLI Reference](../cli-reference/)

```bash
ocr scan --preview
```

```bash
ocr scan
```

## Resume interrupted work {#resume}

Find the session ID and repeat the original scope. Start a new run if the input has changed.

```bash
ocr session list
ocr scan --path src --resume <session-id>
```

[Session Viewer](../viewer/) · [CLI Reference](../cli-reference/)
