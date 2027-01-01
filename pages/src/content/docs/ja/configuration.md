---
title: モデル設定
---

CLI またはネイティブスキルを使う場合は一度だけ設定します。エージェントにレビューを委託する場合は不要です。 [デリゲーションモード](../integrations/delegate/)

## モデルを設定する

```bash
ocr config provider
```

プロバイダーを選択し、認証してモデルを選ぶと接続が確認されます。後からモデルを変更するには：

```bash
ocr config model
```

## 接続性を検証する {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [詳細設定](../advanced-configuration/)

## ChatGPT サインインのプレビュー

このプレビューでは公開 Responses API 用の組み込み `chatgpt` provider が追加されます。API key 環境変数はありません。 サインイン、同意、利用制限は[ChatGPT プレビューガイド](../chatgpt-preview/)を参照してください。

## レビュー言語を設定する

設定ファイルを変更せず、今回のレビューだけ日本語で出力するには、ファイル内の `language` を未設定または空にして次のように実行します。

```bash
OCR_LANGUAGE=Japanese ocr review
```

今後のレビューでも日本語を使う場合は、代わりに言語を保存します。

```bash
ocr config set language Japanese
```

保存した `language` が空でなければ、`OCR_LANGUAGE` より優先されます。どちらにも言語の指定がない場合、レビューコメントは英語になります。

- GitHub Actions：Action の入力に `language: Japanese` を指定します。
- GitLab CI、Bitbucket Pipelines、CodeUp CI、GitFlic CI、Azure Pipelines：CI 変数に `OCR_LANGUAGE=Japanese` を設定します。
- Gerrit：[Jenkins の例](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile)ではレビューの前に `ocr config set language Japanese` を実行します。

## 組み込み provider

`ocr llm providers` を実行すると、インストール済みの CLI が対応するプロバイダー、プロトコル、ベース URL を確認できます。表には API キーの環境変数も示します。

`providers.<name>.api_key` が未設定の場合、OCR は対応する環境変数を確認します。`chatgpt` では `ocr auth login` を使います。

<details>
<summary>プロバイダーの設定と API キーの環境変数</summary>

| 名称                  | プロトコル        | Base URL                                                             | API key 環境変数                 |
| --------------------- | ----------------- | -------------------------------------------------------------------- | -------------------------------- |
<!-- docs:provider-rows -->

</details>

## プライベートゲートウェイ {#private-gateway}

プライベートゲートウェイの API ルートとモデル ID を指定します。次はツール呼び出し対応の OpenAI Chat Completions の例です。テスト前に URL とモデルを置き換えます。

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[詳細設定](../advanced-configuration/) · [CLI リファレンス](../cli-reference/)
