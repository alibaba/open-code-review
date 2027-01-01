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
<!-- docs:provider-rows -->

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
