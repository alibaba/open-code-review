---
title: 模型配置
---

直接使用 CLI 或原生 Skill 时只需配置一次。若由编程 Agent 代为审查，可跳过模型配置。 [委托模式](../integrations/delegate/)

## 配置模型

```bash
ocr config provider
```

根据提示选择供应商、完成认证并选择模型。OCR 会自动测试连接。以后切换模型时运行：

```bash
ocr config model
```

## 验证连通性 {#verify-connectivity}

```bash
ocr llm test
```

[常见问题](../faq/) · [高级配置](../advanced-configuration/)

## ChatGPT 登录预览版

如果你的 ChatGPT 套餐符合条件，可以[使用 ChatGPT 登录](../chatgpt-preview/)，无需单独配置 API Key。

## 配置审查语言

如果只想让本次审查用日语输出，又不想修改配置文件，请确保文件中的 `language` 未设置或为空：

```bash
OCR_LANGUAGE=Japanese ocr review
```

如果希望后续审查都使用中文，可以改为将语言保存到配置文件：

```bash
ocr config set language Chinese
```

配置文件中非空的 `language` 优先于 `OCR_LANGUAGE`。两者都未指定语言时，审查评论默认使用英文。

- GitHub Actions：设置 Action 输入 `language: Japanese`。
- GitLab CI、Bitbucket Pipelines、CodeUp CI、GitFlic CI 和 Azure Pipelines：设置 CI 变量 `OCR_LANGUAGE=Japanese`。
- Gerrit：在 [Jenkins 示例](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile)中，审查前运行 `ocr config set language Japanese`。

## 内置 provider

运行 `ocr llm providers`，查看本机 CLI 支持的供应商、协议和基础地址。下表还列出了对应的 API Key 环境变量。

未设置 `providers.<name>.api_key` 时，OCR 会检查对应的环境变量。`chatgpt` 使用 `ocr auth login` 登录。

<details>
<summary>供应商配置与 API Key 环境变量</summary>

| 名称                  | 协议              | Base URL                                                             | API key 环境变量                |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`             |
| `bedrock`             | anthropic-bedrock | 由 `aws_region` 决定                                                 | —（AWS 凭证链）                 |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | 不适用（Sign in with ChatGPT）  |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`      |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`            |
| `edenai`              | openai            | `https://api.edenai.run/v3`                                          | `EDENAI_API_KEY`                |
| `gemini`              | openai            | `https://generativelanguage.googleapis.com/v1beta/openai`            | `GEMINI_API_KEY`                |
| `dashscope`           | openai            | `https://dashscope.aliyuncs.com/compatible-mode/v1`                  | `DASHSCOPE_API_KEY`             |
| `dashscope-tokenplan` | openai            | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | `DASHSCOPE_TOKENPLAN_KEY`       |
| `qwen-cloud`          | openai            | `https://token-plan.maas.qwencloudapi.com/compatible-mode/v1`        | `QWEN_CLOUD_API_KEY`            |
| `volcengine`          | openai            | `https://ark.cn-beijing.volces.com/api/v3`                           | `ARK_API_KEY`                   |
| `deepseek`            | openai            | `https://api.deepseek.com`                                           | `DEEPSEEK_API_KEY`              |
| `tencent-tokenhub`    | openai            | `https://tokenhub.tencentmaas.com/v1`                                | `TENCENT_TOKENHUB_API_KEY`      |
| `hy-tokenplan`        | openai            | `https://tokenhub.tencentmaas.com/plan/v3`                           | `TENCENT_HUNYUAN_TOKENPLAN_KEY` |
| `iflytek`             | openai            | `https://spark-api-open.xf-yun.com/v1`                               | `SPARK_API_KEY`                 |
| `kimi`                | openai            | `https://api.moonshot.cn/v1`                                         | `MOONSHOT_API_KEY`              |
| `kimi-global`         | openai            | `https://api.moonshot.ai/v1`                                         | `MOONSHOT_GLOBAL_API_KEY`       |
| `z-ai`                | openai            | `https://open.bigmodel.cn/api/paas/v4`                               | `Z_AI_API_KEY`                  |
| `z-ai-coding`         | openai            | `https://open.bigmodel.cn/api/coding/paas/v4`                        | `Z_AI_CODING_API_KEY`           |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                  |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`        |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`               |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`               |
| `ollama-cloud`        | openai            | `https://ollama.com/v1`                                              | `OLLAMA_API_KEY`                |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`    |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`           |
| `mistral`             | openai            | `https://api.mistral.ai/v1`                                          | `MISTRAL_API_KEY`               |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                   |
| `litellm`             | openai            | `http://localhost:4000/v1`                                           | `LITELLM_API_KEY`               |

</details>

## 私有网关 {#private-gateway}

连接私有网关时，使用网关提供的 API 根地址和模型 ID。以下示例要求网关支持 OpenAI Chat Completions 和工具调用。测试前请替换地址和模型。

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[高级配置](../advanced-configuration/) · [CLI 参考](../cli-reference/)
