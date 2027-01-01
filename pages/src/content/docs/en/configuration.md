---
title: Model Configuration
---

Connect a model once to use the CLI or the native skill. If your coding agent performs the review itself, skip provider setup. [Delegation Mode](../integrations/delegate/)

## Configuring a model

```bash
ocr config provider
```

Choose a provider, authenticate and select a model. OCR checks the connection. To switch models later:

```bash
ocr config model
```

## Verify connectivity

```bash
ocr llm test
```

[FAQ](../faq/) · [Advanced Configuration](../advanced-configuration/)

## Sign in with ChatGPT preview

This preview adds the `chatgpt` built-in provider for the public Responses API. It has no API-key environment variable. See the [ChatGPT preview guide](../chatgpt-preview/) for sign-in, consent and usage restrictions.

To [pin a review to a ChatGPT registration](../chatgpt-preview/#accounts-and-sign-out), set `expected_chatgpt_registration` to the active registration ID at the top level of your private `config.json`. Both reviews and scans check this setting for the current run. Only `review --resume` checks the saved binding.

## Configuring the review language

To request Japanese for one review without changing the config file, leave
`language` unset or empty in that file:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Alternatively, save a language for future reviews:

```bash
ocr config set language Chinese
```

A non-empty saved `language` takes precedence over `OCR_LANGUAGE`. If neither
supplies a language, review comments default to English.

- GitHub Actions: set the Action input `language: Japanese`.
- GitLab CI, Bitbucket Pipelines, CodeUp CI and GitFlic CI: set `OCR_LANGUAGE=Japanese` in CI variables.
- Gerrit: in the [Jenkins example](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile), run `ocr config set language Japanese` before the review.

## Built-in providers

Run `ocr llm providers` to see the providers, protocols and base URLs in your installed CLI. The table also lists the API key environment variables.

If `providers.<name>.api_key` is unset, OCR checks the corresponding environment variable. For `chatgpt`, use `ocr auth login`.

<details>
<summary>Provider settings and API key variables</summary>

| Name                  | Protocol          | Base URL                                                             | API key env var                       |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
<!-- docs:provider-rows -->

</details>

## Private gateways {#private-gateway}

For a private gateway, use its API root and exact model ID. This example assumes OpenAI Chat Completions with tool calling. Replace the URL and model before testing.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Advanced Configuration](../advanced-configuration/) · [CLI Reference](../cli-reference/)
