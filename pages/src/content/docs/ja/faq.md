---
title: FAQ
---

## 設定と起動

### `no valid LLM endpoint configured`

端末で `ocr config provider` を実行します。エージェントのモデルを使う場合は委託モードを選びます。 [モデル設定](../configuration/) · [デリゲーションモード](../integrations/delegate/)

### `ocr llm test` が誤ったソースを表示する

`Source` を確認します。保存済みプロバイダーは接続先の環境変数より優先されます。一時的な変更には `--provider` を使います。 [詳細設定](../advanced-configuration/#configuration-file)

### `ocr llm test` が 401 / 403 を返す

選択したプロバイダーの認証情報、有効期限、モデルへのアクセス権を確認します。チャットではなくローカルで再設定してください。

```bash
ocr llm test
```

### `not a git repository`

Git 作業ツリー内で実行するか `--repo /path/to/repo` を指定します。

### "No tool calls parsed"（ローカルモデル / Ollama）

モデルとエンドポイントがツール呼び出しに対応するか確認します。ローカルモデルが遅い場合はタイムアウトを確認します。 [詳細設定](../advanced-configuration/#timeouts)

## フィルタリングとルール {#filtering-rules}

### ファイルがレビューされない {#my-file-isn-t-being-reviewed}

同じコマンドに `--preview` を付けるとモデルを呼ばずに除外理由を確認できます。直近のコミットの例：

```bash
ocr review --commit HEAD --preview
```

[レビュールール](../review-rules/#how-files-are-filtered)

### カスタムルールが発火しない

`Source` と `Pattern` を確認します。最初に一致したルールが優先されるので具体的なパスを先に置きます。

```bash
ocr rules check src/api/user.go
```

## レビュー {#reviews}

### あるファイルにコメントが 0 件——本当にレビューされたのか？

`ocr viewer` でセッションの **Files Reviewed** を確認します。レビュー済みでも指摘がない場合があります。 [セッションビューア](../viewer/)

### Token threshold exceeded

大きな変更を複数のコミットに分けるか、生成ファイルを除外します。上限を上げる前に範囲を絞ってください。

### レビューの計画を有効にするには？

レビューの計画はデフォルトで無効です。`ocr review --plan` を指定すると、OCR がグループごとに計画の要否を判断します。このオプションは今回のレビューにのみ適用されます。

### "Max tool requests reached"

ツール呼び出しの上限です。`--max-tools` を増やす前に同じエラーを繰り返していないか確認します。 [セッションビューア](../viewer/)

### 指摘が表示されたのに失敗するのはなぜですか？ {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

タイムアウトやプロバイダーのエラーで未確認の変更が残ることがあります。再試行前に警告と `manifest.coverage.failed` を確認します。 [終了コード](../cli-reference/#exit-codes)

## 出力と統合

### `--audience agent` でも進捗行が出る

`--audience agent` は進捗を非表示にしますが stderr にエラーは出ます。JSON だけ保存するには：

```bash
ocr review --audience agent --format json -o review.json
```

### `comments: []` {#json-output-is-filesreviewed-0-comments}

`skipped` はレビューなし。`complete` なら対象ファイルのレビューが完了し指摘はありません。 [JSON](../cli-reference/#json)

### セッション JSONL はどこにある？

`<OCR_HOME>/sessions/` (`~/.opencodereview/sessions/`) · [詳細設定](../advanced-configuration/)

## パフォーマンスとコスト {#performance-cost}

### どの token にどれだけ費やしたかを知るには？

`ocr viewer` → **Token Usage** · [セッションビューア](../viewer/) · [テレメトリ](../telemetry/)

### LLM 呼び出しを減らすには？

生成ファイルを除外し、簡易確認には `--effort low` を使います。大きな変更は予算を設定し、結果が一部だけでないか確認します。 [詳細設定](../advanced-configuration/)

```bash
ocr review --effort low --exclude '**/generated/**'
```

## プライバシーとセキュリティ {#privacy-security}

### OCR は私のコードをどこかに送るのか？

`review` は変更点と関連コードを、`scan` はファイル全体をプロバイダーに送ります。委託ではエージェントのモデルを使用します。ローカルログにもコードが含まれ得ます。 [テレメトリ](../telemetry/#content-logging)

### LLM に送る前に secret をマスクできるか？

ファイル内の秘密情報は自動でマスクされません。送信前に差分や関連情報から取り除き、機密ログを公開 Issue に貼らないでください。

## その他

### changelog はどこにある？

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)

### アンインストールするには？ {#how-do-i-uninstall}

[インストール](../installation/) · [詳細設定](../advanced-configuration/)
