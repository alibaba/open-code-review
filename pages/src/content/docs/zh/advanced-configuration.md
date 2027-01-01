---
title: 高级配置
---

交互式设置见[模型配置](../configuration/) · [通用参数](../cli-reference/#shared-options)

## 配置文件与优先级 {#configuration-file}

`ocr config set` 默认写入 `~/.opencodereview/config.json`。`--provider` 和 `--model` 仅影响本次运行。

原生审查时，`--provider` 指定的供应商优先。否则 OCR 依次检查已保存配置、`OCR_LLM_*`、Claude Code 环境变量和 Shell 配置。用 `ocr llm test` 检查实际来源。

例如，用 `ocr config set effort low` 保存偏好，用 `ocr config unset effort` 恢复默认值。

## 非交互设置（CI / 无 TUI 环境）

在没有本地配置的 CI 环境中，请同时提供地址、令牌和模型。通过 CI 密钥注入令牌，协议须与端点匹配。

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### 复用已有的环境变量

| 字段 | 说明 |
| --- | --- |
| `OCR_LLM_URL` | API 端点地址 |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | 模型 ID |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · 优先于 `OCR_USE_ANTHROPIC`。 |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | 请求超时（秒），覆盖 `timeout_sec`。 |
| `OCR_LANGUAGE` | 未保存 `language` 时的审查语言。 |
| `OCR_HOME` | 指定存储目录的绝对路径。默认 `~/.opencodereview`。 |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## 供应商专属配置 {#provider-options}

内置供应商使用 `providers.<name>`，自定义网关使用 `custom_providers.<name>`。新名称含点号时，先选中该供应商再设置字段。

### 供应商名称匹配 {#provider-name-matching}

`ocr config`、交互式选择菜单以及 `review` 和 `scan` 的 `--provider` 都按以下规则查找已保存的供应商。

- 优先使用大小写完全一致的键。如果忽略大小写后只有一个匹配项，OCR 会沿用已保存的键名。
- 首次保存内置供应商的设置时，OCR 使用预设名称（如 `openai`）。新建自定义供应商时，保留输入的名称（如 `My-Gateway`）。
- 如果配置中同时存在 `OpenAI` 和 `openai`，请按原样输入其中一个名称。输入 `OPENAI` 时，OCR 会按顺序列出匹配项并停止，不写入配置，也不发送请求。自定义供应商遵循相同规则。

OCR 不会自动合并或重命名已保存的键，也不会更改模型 ID。新建或重命名自定义供应商时，即使忽略大小写，名称也不能与其他供应商或内置预设重名。

交互式菜单的 Official 标签页中，每个预设只显示一行。要切换仅大小写不同的历史条目，请在 `ocr config set provider <name>` 中输入已保存的准确名称。

### 覆盖内置 provider 的 Base URL

仅使用可信网关，它会接收凭证和代码。ChatGPT 不允许改写端点。 [使用 ChatGPT 登录预览版](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### 自定义 provider

| `protocol` | 接口 | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

填写 API 根地址，不要附加请求路径。以下以支持工具调用的 Ollama 模型为例：

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock

默认协议 `anthropic-bedrock` 使用 AWS 凭证而非 API Key。请选择当前区域可用的模型或推理配置文件。

| 字段 | 含义 |
| --- | --- |
| `providers.bedrock.aws_region` | 处理请求的 `bedrock-runtime` 主机所在区域。未设置时回退到 `AWS_REGION` 或当前 profile。 |
| `providers.bedrock.aws_profile` | 解析凭证所用的具名 profile。未设置时回退到 `AWS_PROFILE` 或环境中的凭证链。 |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

将 `BEDROCK_MODEL_ID` 设为所选推理配置文件的 ID。

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### 使用 CC-Switch

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## 通过命令获取 API key

API Key 的读取顺序是 `api_key` → `api_key_cmd` → 内置供应商的环境变量。自定义供应商不会自动读取密钥环境变量。

`api_key_cmd` 会在本机执行 Shell 命令，请只使用可信的配置文件。命令须在 60 秒内成功退出，并仅输出一行非空密钥（最多 64 KiB）。失败时会停止，不会换用其他密钥。

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

<details>
<summary>macOS · Linux</summary>

macOS

```bash
ocr config set providers.anthropic.api_key_cmd "security find-generic-password -s ocr-anthropic -w"
```

Linux

```bash
ocr config set providers.anthropic.api_key_cmd "secret-tool lookup service ocr-anthropic"
```

</details>

## 超时

任务和单次请求分别计时，先到期的限制生效。遇到 `LLM request timeout`，仅调大 `--timeout` 无效。

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `--timeout` | 15 分钟 | 单个任务的总时限，包含重试。审查在低、中、高档位下分别为 15、30、45 分钟。`0` 取消任务期限。 |
| `timeout_sec` | 300 秒 | 单次模型请求。`0` 表示默认值。 |
| `OCR_LLM_TIMEOUT` | — | 覆盖供应商的请求超时，单位为秒。 |

```bash
ocr config set providers.openai.timeout_sec 600
```

### 重试次数

`max_retries` 限制单次请求的重试次数（0–10，默认 5）。`0` 不重试。ChatGPT 套餐请求不重试。单次请求超时也不会重试，慢模型请调大 `timeout_sec`。

```bash
ocr config set providers.openai.max_retries 1
```

### 额外的重试状态码

408、409、429 和 5xx 已支持重试。只有供应商明确用其他 4xx 表示临时故障时才追加。

`ocr config set custom_providers.gateway.retry_codes 400,403`

## 提示词上限

`max_tokens` 限制单个子任务的输入，不限制模型输出或总费用。命令行参数只覆盖本次运行。

未设置 `max_tokens` 时，`review` 默认 200,000 Token，`scan` 默认 58,888 Token。

审查与分析各有独立的软预算。`0` 表示不限，设置后请检查结果是否完整。

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### 评审投入档位（effort）

临时切换审查投入，覆盖已保存的 `effort`。档位说明见 [代码审查](../review/#effort)

```bash
ocr review --effort high
```

## 发送厂商专属字段

`extra_body` 接受 JSON 对象，`extra_headers` 接受逗号分隔的 `键=值`。请先确认供应商支持这些字段。

### 提示词缓存的会话亲和性

可在这两个字段中使用 `{ocr_session_key}`，为同一段对话发送稳定的缓存标识。

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## 恢复默认设置 {#reset-settings}

只重置单个字段时，即使是自定义供应商也用 `providers.<name>.<field>`。`unset custom_providers.<name>` 会删除整个条目；`unset provider` 会清除当前供应商和模型选择。

使用 `ocr config unset custom_providers.<name>` 时，如果完整名称精确匹配，即使名称以 `.timeout_sec` 等字段名结尾，也会删除整个条目。如果完整名称只有忽略大小写才能匹配，且同一路径也能指向已保存供应商的有效字段，OCR 会提示歧义，保留两项设置。尚未保存过设置的内置预设不会触发这种歧义。

可重置的请求字段：`timeout_sec`、`max_retries`、`retry_codes`、`extra_body`、`extra_headers`。

```bash
ocr config unset providers.openai.timeout_sec
```

## OCR 在哪里存放状态

`ocr config`、`ocr review` 和 `ocr viewer` 应使用同一存储目录。已有数据不会自动迁移。使用 GitHub PR 辅助脚本时须清空或取消设置 `OCR_HOME`。

| 字段 | 说明 |
| --- | --- |
| `config.json` | [模型配置](../configuration/) |
| `rule.json` | [审查规则](../review-rules/) |
| `sessions/` | [会话查看器](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

切换 `OCR_HOME` 不会移动项目规则或 npm 更新文件。 [安装](../installation/)
