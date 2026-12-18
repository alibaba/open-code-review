---
title: CLI リファレンス
sidebar:
  order: 6
---

各 `ocr` サブコマンド、引数、終了時の挙動に関する完全なリファレンスです。

## グローバルな使い方

```text
OpenCodeReview - AI-Powered Code Review CLI

Usage:
  ocr [command]

Commands:
  review, r    Start a code review
  rules        Inspect and debug review rules
  config       Manage configuration settings
  llm          LLM utility commands
  viewer       Start the WebUI session viewer
  session, sessions  List and inspect saved review sessions
  version      Show version information

Examples:
  ocr review --from master --to dev        Review diff range
  ocr review --commit abc123               Review a single commit
  ocr review --background "Focus on auth"                                           Review with inline context
  ocr review -B ./docs/requirements.md                                              Review with context file
  ocr config provider                      Interactive provider setup
  ocr config model                         Interactive model selection
  ocr config set llm.model opus-4-6        Set a config value
  ocr llm test                             Test LLM connectivity
  ocr llm providers                        List built-in providers
  ocr session list                         List saved review sessions
  ocr version                              Show version info

Use "ocr review -h" for more information about review.
Use "ocr rules -h" for more information about rules.
Use "ocr config" for more information about config.
Use "ocr llm" for more information about LLM utilities.
Use "ocr session -h" for more information about session inspection.

GitHub: https://github.com/alibaba/open-code-review
```

## グローバルフラグ

すべてのコマンドで利用でき、サブコマンドの前後どちらでも指定できます
(`ocr --color=never review` と `ocr review --color=never` は同じ意味です)。

| フラグ                          | デフォルト | 説明                                                                                                                                                                                                |
| ------------------------------- | ---------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--color <auto\|always\|never>` | `auto`     | ANSI カラーを出力する条件。`auto` は stdout が端末のときだけ着色するため、パイプやリダイレクトではプレーンテキストになります。`always` はパイプ越しでも着色を維持します (`\| less -R` などに便利)。 |

stdout が端末でない場合、テキスト出力は常にプレーンになるため、安全にパイプできます:

```bash
ocr review --commit HEAD | gh issue comment 123 --body-file -
```

`TERM=dumb` でもカラーは無効になります。

## コマンド一覧

| コマンド                               | エイリアス                                           | 役割                                                                                                                    |
| -------------------------------------- | ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `ocr review`                           | `ocr r`                                              | コードレビューを実行してコメントを出力します。                                                                          |
| `ocr scan`                             | `ocr s`                                              | Git diff を必要とせず、ファイル全体をスキャンします。                                                                   |
| `ocr rules check <file>`               | —                                                    | あるファイルパスにどのルールが適用され、その出所はどこかを表示します。                                                  |
| `ocr config set <key> <value>`         | —                                                    | 設定値を `~/.opencodereview/config.json` に永続化します。                                                               |
| `ocr config unset <key>`               | —                                                    | 保存済みの設定値をクリアします（`provider`、`max_tokens`、`effort`、`custom_providers.<name>`、`mcp_servers.<name>`）。 |
| `ocr config provider`                  | —                                                    | 対話的なプロバイダー設定 TUI。                                                                                          |
| `ocr config model`                     | —                                                    | 対話的な model 選択 TUI。                                                                                               |
| `ocr llm test`                         | —                                                    | 短い chat リクエストを送信し、設定されたエンドポイントを検証します。                                                    |
| `ocr llm providers`                    | —                                                    | 組み込みの LLM プロバイダーをすべて一覧表示します。                                                                     |
| `ocr session list`                     | `ocr sessions list`, `ocr session ls`                | 保存されたレビューセッションを一覧表示します。                                                                          |
| `ocr session show <id>`                | `ocr sessions show <id>`                             | 1つのセッションとファイル単位のチェックポイントを表示します。                                                           |
| `ocr session comments <id>`            | `ocr sessions comments <id>`                         | 1つのセッションに記録されたレビューコメントを表示します。                                                               |
| `ocr session compare <before> <after>` | `ocr session diff <before> <after>`                  | 2つのセッションの指摘を比較します：新規・継続・解決済み・未レビュー。                                                   |
| `ocr session export [id]`              | —                                                    | 1つのセッションを自己完結型の HTML ファイルとしてエクスポートします。                                                   |
| `ocr session rm <id>`                  | `ocr session delete <id>`, `ocr session remove <id>` | 保存済みのレビューセッションを1つ削除します。                                                                           |
| `ocr viewer`                           | —                                                    | 過去のレビューセッション用のローカル Web UI を起動します（`localhost:5483`）。                                          |
| `ocr version`                          | —                                                    | バージョン、commit、プラットフォーム、ビルド日、GitHub URL を出力します。                                               |

`ocr` および `ocr -h` はトップレベルの使い方を出力します。各サブコマンドも `-h` / `--help` を受け付けます。

## `ocr review`

メインコマンドです。Git diff を解析し、意味的に関連するファイルをグループにまとめ、グループごとにサブエージェントをディスパッチし、レビューコメントを収集して出力します。
`review` と `scan` の最終レポートでは、テキスト、JSON、SARIF のいずれの形式でも、指摘は重大度の低い順（`low`、`medium`、`high`、`critical`）に並びます。
重大度が未指定の指摘や、重大度の値を認識できない指摘は `low` より前に表示されます。同じ重大度の指摘は収集順に並びますが、並列処理のため、この順序は実行ごとに変わることがあります。

### 概要

```text
ocr review [flags]
ocr r      [flags]   (alias)
```

引数を何も渡さない場合、OCR は**ワークスペースモード**で動作します。カレントディレクトリのリポジトリ内にある staged + unstaged + untracked のすべての変更をレビューします。

### 引数

| 引数                               | 短縮形 | デフォルト                         | 説明                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| ---------------------------------- | ------ | ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--repo <path>`                    | —      | カレントディレクトリ               | Git リポジトリのルート。                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `--from <ref>`                     | —      | —                                  | diff の開始 ref（例: `main`）。                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `--to <ref>`                       | —      | —                                  | diff の終了 ref（例: `feature-branch`）。設定すると OCR は `merge-base(from, to)..to` を計算します。`--from` のみ指定して `--to` を省略した場合は `HEAD` が既定値になります（コミット済みの変更のみをレビュー、`git diff <from>...HEAD` 相当）。                                                                                                                                                                                                                                    |
| `--commit <sha>`                   | `-c`   | —                                  | 単一の commit をレビューします（その親との差分）。                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `--preview`                        | `-p`   | `false`                            | フィルタリングのパイプラインを実行しますが LLM はスキップします。ファイル一覧と除外理由を出力します。`--format json` に対応しています。`--format sarif` はサポートされていません（プレビューには出力する完了した指摘がありません）。                                                                                                                                                                                                                                                |
| `--no-filter` | — | `false` | 全体の検証と重複の除去をスキップし、すべてのレビューコメントを残します。 |
| `--resume <session-id>`            | —      | —                                  | 以前の互換性のある範囲、単一 commit、またはワークスペースレビューセッションから再開します。                                                                                                                                                                                                                                                                                                                                                                                         |
| `--format <fmt>`                   | `-f`   | `text`                             | `text`（人間が読みやすい形式）、`json`（機械可読なコメント配列）または `sarif`（GitHub Code Scanning 用の SARIF 2.1.0 レポート）。                                                                                                                                                                                                                                                                                                                                                  |
| `--output <path>`                  | `-o`   | 標準出力                           | レビュー結果を UTF-8 ファイルに書き込みます（`-` は標準出力を表します）。初回書き込み時に遅延作成されるため、実行が失敗しても既存のファイルは変更されません。テキスト形式では ANSI カラーコードが自動的に削除されます。                                                                                                                                                                                                                                                             |
| `--audience <who>`                 | —      | `human`                            | `human` は進捗行をストリーム出力します（`--format` が `json`/`sarif` の場合は stderr に出力し、stdout は解析可能な単一ドキュメントのままになります）。`agent` は進捗行を完全に抑制し、最終サマリー / JSON のみを出力します。                                                                                                                                                                                                                                                        |
| `--background <text>`              | `-b`   | —                                  | plan + main prompt に注入する、任意の要件 / 業務コンテキスト。                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `--background-file <path>`         | `-B`   | —                                  | レビューの背景として使用する Markdown ファイルのパス。`--background` も指定した場合はファイルが優先され、インラインのテキストは無視されます。                                                                                                                                                                                                                                                                                                                                       |
| `--exclude <patterns>`             | —      | —                                  | 除外する gitignore 形式のパターン（カンマ区切り）。`rule.json` の excludes とマージされます。                                                                                                                                                                                                                                                                                                                                                                                       |
| `--concurrency <n>`                | —      | `8`                                | 並行してレビューするサブタスクの最大数。                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `--timeout <minutes>`              | —      | `15`                               | LLM 呼び出し、ツール実行、再試行の待機を含むサブタスクごとの制限時間。`0` でタスクの期限を無効化しますが、リクエストのタイムアウトは無効化しません。リクエスト単位のタイムアウトは `OCR_LLM_TIMEOUT` または provider の `timeout_sec` で独立して設定し、秒単位です（デフォルト `300`）。effort のレビューラウンド数に応じて線形にスケールします（例: low/medium/high で 15/30/45 分）。                                                                                             |
| `--rule <path>`                    | —      | —                                  | カスタム JSON レビュールールファイルのパス。プロジェクトレベルおよびグローバルの `rule.json` を上書きします。                                                                                                                                                                                                                                                                                                                                                                       |
| `--max-tools <n>`                  | —      | テンプレートのデフォルト           | サブタスクごとの最大ツール呼び出し回数。`0` はテンプレートのデフォルト（`100`）を使用します。1〜49 は `50` に引き上げられます。解決後の正の値が上限としてそのまま適用されます。                                                                                                                                                                                                                                                                                                     |
| `--max-tokens <n>`                 | —      | 設定またはテンプレートのデフォルト | Review と Analysis の両方に適用する、サブタスクごとのプロンプト（入力）のトークン数上限。テンプレートのデフォルトは `200000` です。今回の実行に限り、保存済みの `max_tokens` 設定を上書きします。出力の上限は変わりません（`MAX_COMPLETION_TOKENS` を参照）。                                                                                                                                                                                                                       |
| `--analysis`                       | —      | オフ                               | ワークスペース、単一コミット、コミット範囲の新規レビューと並行して、振る舞いの変化とその影響を分析します。ワークスペースでは Review と Analysis が起動時のスナップショットを共有します。取得に失敗した場合は、どちらのタスクも開始しません。出力は `text` と `json` のみで、SARIF、`--preview`、`--resume` とは併用できません。Analysis の調査は最大 300 ラウンドで、`--max-tools` の影響を受けません。予算を使い切った場合は、報告の提出に限り最大 1 ラウンド追加されます。Analysis が失敗またはスキップされても、Review の終了ステータスは変わりません。 |
| `--analysis-max-tokens-budget <n>` | —      | `0`（無制限）                      | Analysis の入出力トークン数の合計にのみソフト上限を設定します。Review と並行して、Analysis は追加のモデルリクエストを 1 件実行できます。使用量と実行状態は JSON 出力の `analysis_meta.usage` と `analysis_meta.execution_status` で確認できます。                                                                                                                                                                                                                                   |
| `--max-tokens-budget <n>`          | —      | `0`（無制限）                      | レビュー全体の入力 + 出力トークン使用量を制限します。LLM の各ラウンドの前に確認されます: すでに予算を超えたサブタスクには発見を提出するための最終ラウンドが 1 回与えられ、`failed(budget)` として報告されます。以降のサブタスクは割り当てられず、CLI は得られた結果を出力します。                                                                                                                                                                                                   |
| `--effort <level>`                 | —      | 設定または `medium`                | レビューの労力プリセット: `low` = main ループ 1 ラウンド、`medium` = 2 ラウンド（デフォルト）、`high` = 3 ラウンド。ラウンドが多いほど recall は上がりますが、時間とトークンも増えます。`ocr config set effort <level>` で永続化できます。                                                                                                                                                                                                                                          |
| `--provider <name>`                | —      | —                                  | 今回の実行で設定済み provider を選択します。`providers` と `custom_providers` の両方の名前を使用できます。                                                                                                                                                                                                                                                                                                                                                                          |
| `--model <name>`                   | —      | —                                  | 今回の実行で解決済みの LLM model を上書きします（例: `claude-opus-5-5`）。                                                                                                                                                                                                                                                                                                                                                                                                          |
| `--max-git-procs <n>`              | —      | `16`                               | Review と Analysis を合わせて同時に実行できる Git サブプロセス数の上限。                                                                                                                                                                                                                                                                                                                                                                                                            |

> モード引数は排他です: `--from`/`--to` を渡すか、`--commit` を渡すか、いずれも渡さない（ワークスペースモード）かのいずれかです。
> 混在させるとそのままエラーになります。
> ワークスペースレビューでは毎回、追跡対象のファイルと Git に無視されていない未追跡ファイルを一度だけスナップショットに取り込みます。インデックス、参照、オブジェクトストアは変更しません。パッチ、ソース参照ツール、コメントの行番号は同じスナップショットに基づきます。その後の編集は次回のレビューに反映されます。外部 MCP サーバーは起動せず、そのセットアップコマンドも実行しません。
> 8 MiB を超える未追跡ファイルは、基準リビジョンにそのパスがない場合に限り除外します。プレビューとレビュー結果にはパスが表示され、JSON での理由は `snapshot_size_limit` です。基準リビジョンに同じパスがある場合や、上限を超えたファイルがどの階層であっても `.gitattributes` の場合は、スナップショットの取得を中止します。Git 属性を除外すると、他のファイルのレビューに影響する可能性があるためです。未解決のマージ競合、サブモジュール、`skip-worktree` エントリ、分割インデックス、未対応の Git ビューの上書きでも取得に失敗し、作業ツリーの直接読み取りには切り替えません。

ワークスペースレビュー（`--preview` と `--resume` を含む）では、ネストされた未追跡の Git リポジトリをスキップします。ソース参照ツールからもその中のファイルにはアクセスできません。基準リビジョンのファイルやディレクトリがネストされたリポジトリに置き換わっている場合は、スナップショットの取得を中止します。追跡対象のサブモジュールには引き続き対応していません。

ワークスペースの `--preview` は一時的なスナップショットを使い、レビューと同じ条件でファイルを選びます。`node_modules/` など、除外対象の依存関係ディレクトリに新しく追加された通常ファイルはコピーしません。セッションを作成せず、モデルにも接続しません。

ワークスペースレビューでは、コードのスナップショットとは別に、起動時にプロジェクトルールを読み込んで参照先を検証します。Git が無視するファイルもルールの入力としては有効ですが、ソースコードとしては公開されません。無効な参照があるとレビューを中止します。解決後のルール本文とフィルターは実行中は固定され、ルール設定のダイジェストに含まれます。グローバルルールと `--rule` で明示したルールも起動時に一度だけ読み込みます。

> `--resume` は範囲、単一 commit、ワークスペースレビューに対応し、`--preview` とは併用できません。

### 実行単位の LLM 選択

`review` と `scan` はどちらも `--provider` と `--model` を受け付けます。
これらの上書きは現在の呼び出しだけに適用され、保存済み設定は変更しません:

```bash
ocr review --provider anthropic --model claude-opus-5-5 --format json
ocr scan --provider openai-responses --model gpt-6.2-sol --format json
```

明示的な `--provider` は通常のソース解決より先に、保存済みの `providers` または
`custom_providers` からエントリを選択します。`--provider` を指定しない場合、OCR は従来の
ソース順序を維持します: 保存済み設定、完全な `OCR_LLM_*` 環境設定、完全な Claude Code
環境設定、shell rc ファイルの順です。`--model` は選ばれたソース内の model を上書きしますが、
ソース順序は変更しません。不完全な戦略は別の戦略と混合されず、次へフォールバックします。
選択された組み込み provider の認証情報は、対応する環境変数から引き続き取得できます。

組み込み provider の `--model` は、`ocr config model` の選択候補以外も受け付けます。
組み込み一覧にも `providers.<name>.models` にもないモデルを指定すると、OCR は
stderr に警告を出し、検証は provider に任せます。カスタム provider には
従来の `--model` 検証ルールが適用されます。

### モード

#### ワークスペースモード（デフォルト）

```bash
ocr review
```

OCR は取得したワークスペースを `HEAD` と比較します。初回コミット前は空のツリーと比較します。スナップショットにはステージ済み・未ステージの変更と、Git に無視されていない未追跡ファイルが含まれます。ステージ後に編集したファイルは、取得時点の内容がレビュー対象です。差分が空でもインデックスにはフォールバックしません。対象ファイルは `--preview` で確認できます。

#### 範囲モード

```bash
ocr review --from main --to feature-branch
```

OCR は `merge-base(main, feature-branch)..feature-branch` を計算するため、feature ブランチが*導入した* diff だけが表示されます。ブランチを切ったあとに `main` へ入った無関係な変更は含まれません。

#### Commit モード

```bash
ocr review --commit abc123
ocr review -c abc123
```

`git show abc123` が生成する diff（すなわちその commit が導入した変更）をレビューします。

単一コミットまたはコミット範囲のレビューでは、Review と Analysis のどちらも、対象コミット（`--commit` で指定したコミット、または `--to` の解決先）のルートにある `.gitignore` に従って変更一覧を絞り込みます。現在の作業ツリーのルールは使いません。Analysis は一覧から除外したファイルでも調査の参考に読み取ることがあります。読み取りも禁止するには `--exclude` を使ってください。

部分クローンでは、Analysis はまずローカルのオブジェクトを読みます。必要な blob がなければ、Git の遅延取得と転送の設定で許可されている場合に限り、Git が設定済みの promisor リモートから取得します。調査の参考に変更のないファイルを読む場合も同様です。Analysis は Git 自体の認証プロンプトを無効にします。独自の SSH コマンドや認証ヘルパーを使う場合は、入力を求めずに動作するよう設定してください。Analysis はファイルのチェックアウトや履歴全体の取得を行いません。OCR の追加オプションは不要です。

`--analysis` を指定すると、`ocr viewer` では 1 つのセッション ID で 1 つのレポートが開き、**Review** と **Analysis** のタブを切り替えられます。**Analysis** タブには、実行状態、対象となった変更ファイルの数（読み取ったファイル数ではありません）、モデルの自己評価、引用した根拠が表示されます。本文の引用番号を選ぶとその根拠を確認できます。**Evidence** を開くと、引用の有無にかかわらずすべての調査記録を参照できます。

**Conversations** を開くと、記録された Analysis の各リクエストについて、モデルの応答、ツール呼び出しとその結果を確認できます。この対話記録は HTML エクスポートには含まれません。レポートの Markdown、結果のメタデータ、根拠、実行ログは `~/.opencodereview/sessions/<encoded-repo>/<session-id>/analysis/` に保存されます。根拠やログにはソースコードが含まれることがあります。分析が完了していない場合、最終状態が記録されていないことがあります。

OCR のビルドバージョンは、`analysis/result.json` の `ocr_version` または統合レポート JSON の `manifest.execution.ocr_version` で確認できます。`--background` の `content_hash` は入力テキスト全体の SHA-256 ハッシュ値です。

`OCR_RAW_LOGGING=1` を設定すると、Review と Analysis の HTTP リクエストは、試行ごとに OCR の保存ディレクトリ内の同じ[生ログ](../telemetry/) `raw/<encoded-repo>/<session-id>.jsonl` に記録されます。このファイルは Analysis の実行ログとは別です。

### コメントの検証 {#comment-verification}

すべてのグループとラウンドが終わると、Review は候補コメントをまとめて検証の要否を判断します。`--no-filter` で検証を無効にできます。候補がなければ検証を要求しません。1 件だけなら、変更行数に関係なく検証せずにそのまま残します。

候補が複数ある場合は、**次の 3 条件をすべて満たすとき**に検証をスキップし、全件を残します。

- 候補が 2～5 件ある。
- レビュー対象ファイルの変更が合計 100 行以上ある（追加行数と削除行数の合計。ファイルごとの削除とフィルターで除外されたファイルは対象外）。
- 候補のパスに一致する今回のレビューグループが 1 つ以下である。一致しないパスは数えません。2 グループに一致すれば、不明なパスがほかにあっても検証します。

Verify は誤りや重複の可能性を優先して調べ、具体的な疑問があるときだけ追加でコードを読みます。ソースコードと矛盾する指摘は除き、ファイルをまたぐ重複でも元のコメントを 1 件だけ残します。未調査または判断できない指摘は `uncertain` として残します。コメントの書き換えや行の移動はしません。

Verify はレビューと同じ対象を比較します。範囲指定と単一コミットでは確定済みのコミットを使い、ルートコミットは空のツリーと比較します。ワークスペースではレビュー開始時に取得した同じスナップショットを使い、その後の編集は反映されません。最初のリクエストには全候補、変更パスの一覧、指定された場合はレビューの背景情報が含まれます。コードとパッチは必要に応じて読みます。検証が途中で止まっても、有効な判定を適用し、未判定の候補は残します。重複を除くには、代表コメントの判定が確定し、そのコメントが残る必要があります。調査回数の上限に達してもトークン予算が残っていれば、最後に判定だけを送信できます。コンテキストが埋まりかけたら履歴を圧縮しますが、累計予算を使い切った後は追加リクエストを送りません。

Verify と Analysis は比較元と比較先が同じで、ファイルへのアクセス規則も共通ですが、変更ファイルの一覧は異なる場合があります。単一コミットまたは範囲のレビューでは、Verify は Review での Git のリネーム検出結果を使います。追加または削除されたパスにアクセス許可の範囲外のものがあると、Analysis は除外ファイルを読まないよう、内容が完全に一致するリネームだけを検出します。そのため、除外パスが無関係でも、内容の変更を伴うリネームが削除と追加に分かれて表示されることがあります。

除外されたファイルについては、一覧にパスと除外理由が表示されることはありますが、内容は表示されません。一覧を短縮する際は、候補コメントに関連するパスを優先します。

セッションからエクスポートされるのは最終結果のコメントです。再開時にはファイルごとのチェックポイントにある未処理の候補と新しい候補を合わせ、同じスキップ条件を適用します。再利用するファイルの変更行数も合計に含めますが、再グループ化はしません。検証をスキップすると、以前に却下されたコメントが再び表示されることがあります。

JSON レポートの `comments` は公開されたコメントのみです。`verification` は `status`、秒単位に丸めた `elapsed`、`tokens` と各件数（`input`、`kept`、`rejected`、`duplicates`）を記録します。`decisions` には適用した判定だけが候補順に並び、`kept` には未判定の候補も含まれます。各判定は実行内の `id`、元の `comment`、事実の評価 `fact`（`supported`、`refuted`、`uncertain`）、処理結果 `action`（`keep`、`reject`、`duplicate`）を示し、個別の理由は含みません。`duplicate_of` は `comments` の添字ではなく残した候補の ID です。

`complete` は全件に有効な判定がある状態です。`partial` には警告と `reason` が付き、適用済みの判定が 0 件の場合もあります。`skipped` では `elapsed: "0s"` となり、判定はありません。`verification.reason` は `disabled`、`no_candidates`、`review_incomplete`、`sparse_findings` のいずれかです。候補が 1 件の場合も、複数で上の 3 条件を満たす場合も `sparse_findings` です。

### 中断したレビューの再開

すべての `ocr review` 実行は、`~/.opencodereview/sessions/` 配下にローカル
セッションログを保存します。正常終了したテキスト出力はレビュー結果に集中し、session ID
は表示しません。保存済みセッションは `ocr session list/show` で確認でき、
`--format json` では機械可読出力に `session_id` が含まれます。範囲または単一 commit
レビューが中断された場合は、保存済みセッションを一覧表示し、同じレビュー対象に一致するセッションから再開します:

```bash
ocr session list
ocr session show <session-id>
ocr session comments <session-id>
ocr review --from main --to feature-branch --resume <session-id>
ocr review --commit abc123 --resume <session-id>
ocr review --resume <session-id>   # ワークスペース（モード引数なし）
```

再開は意図的に厳密です。今回の実行が親と同じ対象をレビューする場合にのみ、
チェックポイントが再利用されます:

- ワークスペースレビューを再開するには、ベースコミットと選択した未コミットの変更が親セッションと一致する必要があります。`--resume` は新しいスナップショットを一度だけ取得し、選択したパッチの照合にも残りの Review タスクにもそのスナップショットを使います。前回のスナップショットや一時コミットの SHA は不要です。
  作業ツリーを直接読んでいた旧セッションも、記録された入力を検証できれば再開できます。今回除外したファイルが旧版で選択されていた可能性がある場合は再開できません。Git 属性の影響で追加行が検証済みの旧チェックポイントと異なる場合は、そのファイルを再レビューします。再開時に Analysis を実行したり、ソースを作業ツリーから直接読んだりすることはありません。
  照合するのは選択・解析後の diff で、作業ツリーのバイト列そのものではありません。新規の通常のテキストファイルをステージしたり、末尾の改行を追加・削除したりしても、正規化後の diff は変わりません。テキストの改行コードを LF と CRLF の間で切り替えただけでも再開できます。ただし、シンボリックリンクのリンク先に含まれる改行は区別されます。実質的な内容変更があれば再開できません。
- レビューモードが一致する必要があります: 範囲セッションを単一 commit として
  再開することはできません
- 解決後の入力が一致する必要があります。ref の*表記*は比較しません
  (`abc1234` と `abc1234def` は同じ commit を指します) が、同じ ref が別の
  diff に解決される場合、あるいはルールやフィルタが選択ファイル集合を変えた
  場合は、部分的に再利用するのではなく再開全体を拒否します
- provider や model の変更は `--provider` / `--model` で明示的に指定する必要が
  あります。設定ファイルや環境変数経由の変更は拒否されます
- 親の実行が run manifest を持っている必要があります。入力はこれと照合して
  検証されます。ファイルの dispatch 開始後は、Ctrl-C によってレビューが正常に
  キャンセルされて manifest が書き出されるため、完了済みの checkpoint は再開時に
  再利用できます。正常に終了できなかったプロセスと run manifest より古い
  セッションには manifest がありません
- 最初のラウンドが完了する前にグループが停止した場合、コメント候補を報告していても全ファイルを再レビューします。以降のラウンドでツール呼び出し数やトークン数の上限に達した場合、またはプロバイダーのエラーで停止した場合、チェックポイントには最後に完了したラウンドまでの候補だけが残ります。中断したラウンドの候補も今回のレポートに表示されることがあります。完了したグループは、Verify が候補をすべて退けても再利用できます。チェックポイントが欠落しているか読み取れない場合は、そのファイルだけを再レビューします
- 入力が一致していても、親がフィルタリング後のコメントを保存する旧形式または未知の形式を使っていた場合は、警告を表示し、以前のコメントを取り込まずに再レビューします。形式の違いはソースの変更とはみなしません
- `--preview` と `--resume` は併用できません

拒否された再開は何も残しません: セッションも manifest も作らず、LLM も呼びません。

### 出力

#### Text（デフォルト、`--audience human`）

レビュー実行中は進捗行をストリーム出力し、続いてコメントごとに 1 ブロックを出力します（`path:start-end` を含む暗色の Unicode 区切りヘッダー、100 桁で折り返されたコメント本文、そして（存在する場合は）提案された置換のカラー化されたインライン diff）。実行終了時には stdout の末尾にサマリーを出力します:

```
[ocr] 17 file(s) changed, reviewing 9 in /path/to/repo
[ocr] Skipping image.png — filtered by path/extension rules
[ocr]   ▶ file_read "src/foo.go"
[ocr]   ✔ file_read (12ms)
[ocr] Plan completed for src/foo.go
…

─── src/foo.go:42-47 ───
Concurrent map access without a lock — wrap with sync.RWMutex.

- m[k] = v
+ mu.Lock(); defer mu.Unlock(); m[k] = v

…
[ocr] Summary: 9 file(s) reviewed, 14 comment(s), ~21344 token(s) used (input: ~18012, output: ~3332), 1m12s elapsed
```

#### Text（agent、`--audience agent`）

コメントの出力は同じですが、内部的に静音化可能な stdout ライターを通じて進捗行が抑制されます（[`internal/stdout`](https://github.com/alibaba/open-code-review/blob/main/internal/stdout/stdout.go)）。CI / パイプライン内で別の agent に引き渡す場合に使用します。

#### JSON

```bash
ocr review --format json --audience agent
```

JSON ドキュメントは常に stdout を単独で使用します。デフォルトの `--audience human`
では、`[ocr]` 進捗行はレビュー実行中に **stderr** へストリーム出力されるため、長時間
の実行を確認しながら stdout をそのままパーサーへパイプできます:

```bash
ocr review --format json > result.json   # 進捗は端末に表示されたままです
ocr review --format json | jq .summary   # stdout は単一の JSON ドキュメントです
```

進捗行を完全に取り除くには `--audience agent` を、シェル側で破棄するには
`2>/dev/null` を使用してください。

```json
{
  "status": "success",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "summary": {
    "files_reviewed": 9,
    "comments": 1,
    "total_tokens": 21344,
    "input_tokens": 18012,
    "output_tokens": 3332,
    "elapsed": "1m12s"
  },
  "comments": [
    {
      "path": "src/foo.go",
      "content": "Concurrent map access without a lock — wrap with sync.RWMutex.",
      "start_line": 42,
      "end_line": 47,
      "existing_code": "m[k] = v",
      "suggestion_code": "mu.Lock(); defer mu.Unlock(); m[k] = v",
      "thinking": "Looking at line 42, the map …"
    }
  ]
}
```

トップレベルのフィールド:

| フィールド   | 説明                                                                                                                                                                                                                                               |
| ------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `status`     | 出力に `manifest` フィールドが含まれる場合はその終端状態（`complete`、`partial`、`failed`、`skipped`）。含まれない場合は `success`、`completed_with_warnings`、`completed_with_errors`。`skipped` はレビュー対象ファイルがない場合にも使われます。 |
| `llm`        | 解決された LLM の識別情報。正規化済みの `model` は常に含まれ、`provider` は名前付きの設定済み provider の場合だけ含まれます。                                                                                                                      |
| `message`    | 任意。人間が読みやすいサマリー（例: `"No comments generated. Looks good to me."`）。                                                                                                                                                               |
| `summary`    | 任意。実行の集計: `files_reviewed`、`comments`、`total_tokens`、`input_tokens`、`output_tokens`、`cache_read_tokens`（omitempty）、`cache_write_tokens`（omitempty）、`elapsed`。`skipped` の実行時は省略されます。                                |
| `comments`   | 常に存在しますが、空の場合があります。各コメントのフィールドは上記の例のとおりです。                                                                                                                                                               |
| `verification` | Review のみ。[コメントの検証](#comment-verification)の状態、所要時間、件数、適用した判定と元のコメント。 |
| `tool_calls` | 各レビューグループと全体検証でのツール呼び出しを合計します。`submit_verdicts` も対象です。再試行が成功しても、それ以前の失敗は合計に含まれます。失敗の詳細には両段階で共通の通し番号が記録され、検証時のタスクキーは `__verify__` です。 |
| `warnings`   | 任意。1 つ以上のサブエージェントが失敗した場合に存在します。各項目は影響を受けたファイルとエラーを記述します。                                                                                                                                     |
| `session_id` | 任意。永続化されたレビュー実行に含まれます。互換性のあるレビューを再試行する際に `ocr review --resume <session-id>` へ渡せます。                                                                                                                   |
| `resume`     | 任意。再開した実行で存在し、`resumed_from`、`reused_files`、`rerun_files`、`previous_model`、`current_model` を含みます。                                                                                                                          |

レビュー対象のファイルがない場合、JSON モードは `skipped` の外殻を発行し、呼び出し側が「変更なし」と「発見なし」を区別できるようにします:

```json
{
  "status": "skipped",
  "message": "No supported files changed.",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "comments": []
}
```

### 終了コード

| コード | 意味                                                                                                                                                                    |
| ------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`    | レビューが完了またはスキップされました（コメントがゼロの場合や、致命的でない警告がある場合もあります）。設定済みの予算制限だけが原因の部分レビューも `0` で終了します。 |
| `1`    | 致命的エラー、または timeout、provider エラー、設定不備などのグループ単位の運用上の失敗です。CLI はエラーを返す前に得られた結果を出力します。                           |

警告はインラインで出力され、JSON モードでは `warnings` 配列に追加されます。影響を受けたファイルと失敗分類は `manifest.coverage.failed` で確認できます。

**自動チェック。** `complete` はファイルのカバレッジを示します。`code_comment` の送信が拒否されても、レビューは `status: complete`、終了コード `0` で終わることがあります。同じタスク内でも、後で送信に成功したのは別の指摘かもしれません。拒否された指摘が再送された証拠にはなりません。

CI で完全なカバレッジとコメント送信の拒否がないことを求める場合は、`status` が `complete` であり、かつ `tool_calls.failure_by_tool.code_comment` がゼロまたはキーが存在しないことを確認してください。個々の失敗は `tool_calls.failure_details` で確認できます。この条件では、`code_search` の失敗だけでレビューが不合格になることはありません。

## `ocr scan`

Git diff を必要としないファイル全体のレビュー。作業ツリーから各ファイルの現在の内容を読み込み、LLM に送信します。馴染みのないコードベースや、意味のある diff がないディレクトリの監査に便利です。

```text
ocr scan [flags]
ocr s      [flags]   (alias)
```

`--path` を渡さない場合、リポジトリ全体をスキャンします。

### 引数

| 引数                    | 短縮形 | デフォルト     | 説明                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| ----------------------- | ------ | -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--path <list>`         | -      | リポジトリ全体 | スキャン対象のリポジトリ相対ディレクトリまたはファイル（カンマ区切り、例: `internal/agent`、`internal/llm/client.go`）。セレクターは作業ツリー上の実際のパスとして解決されます。綴りどおりの一致を優先するため `src` が兄弟ディレクトリ `SRC/` を選ぶことはなく、大文字小文字を区別しないファイルシステム（Windows、既定の macOS）では、ファイルシステムが解決できる別の綴りでも対応するファイルを選びます。存在しないパスを指定した場合は、空のスキャンではなくエラーになります。 |
| `--exclude <patterns>`  | -      | -              | 除外する gitignore 形式のパターン（カンマ区切り、例: `**/generated/*,*.pb.go`）。`rule.json` の excludes とマージされます。                                                                                                                                                                                                                                                                                                                                                        |
| `--output <path>`       | `-o`   | 標準出力       | スキャン結果を UTF-8 ファイルに書き込みます（`-` は標準出力を表します）。初回書き込み時に遅延作成されるため、実行が失敗しても既存のファイルは変更されません。テキスト形式では ANSI カラーコードが自動的に削除されます。                                                                                                                                                                                                                                                            |
| `--preview`             | `-p`   | `false`        | LLM を呼び出さずにファイルを列挙・フィルタリングします。ファイルリスト、レビュー対象/除外数、総行数、ファイルごとの除外理由を出力します。`--format json` に対応しています。`--format sarif` はサポートされていません。                                                                                                                                                                                                                                                             |
| `--resume <session-id>` | -      | -              | 以前のスキャンを再開します。`ocr session list` でセッション ID を確認し、元の `--path` と同じ範囲を指定します。                                                                                                                                                                                                                                                                                                                                                                    |

```bash
ocr scan --preview                              # スキャン対象を確認
ocr scan --path internal/agent                  # 単一ディレクトリをスキャン
ocr scan --path internal/agent,internal/llm/client.go
ocr scan --exclude '**/generated/*,*.pb.go'
```

完全なフラグリストは `ocr scan -h` を参照してください。

## `ocr session`

`~/.opencodereview/sessions/` 配下に保存されたローカルレビューセッションログを一覧表示・確認します。
session ID の確認、ファイル単位のチェックポイント状態の確認、中断した範囲または単一 commit
レビューの再開に使用します。

```text
ocr session <sub-command>
ocr sessions <sub-command>   (alias)

Sub-commands:
  list, ls        List recent review sessions for the current repo
  show <id>       Show one session's metadata and per-file items
  comments <id>   Show the review comments recorded in one session
```

### `ocr session list`

```bash
ocr session list
ocr session list --limit 50
ocr session list --json
```

| 引数            | デフォルト           | 説明                                                     |
| --------------- | -------------------- | -------------------------------------------------------- |
| `--repo <path>` | カレントディレクトリ | セッションを一覧表示するリポジトリ。                     |
| `--json`        | `false`              | セッションサマリーを JSON として出力します。             |
| `--limit <n>`   | `20`                 | 一覧表示するセッション数を制限します。`0` は無制限です。 |

### `ocr session show`

デフォルトでは、保存済みのすべてのリポジトリのセッションを ID で検索します。
`--repo .` を指定すると、従来どおりカレントディレクトリに検索範囲を限定できます。

デフォルトの全体検索では、ID が一意であれば、worktree の切り替えや元のチェックアウトの
削除後もセッションを確認できます。同じ ID が複数のリポジトリに存在する場合は、
候補のリポジトリが一覧表示され、`--repo` で 1 つを選択する必要があります。
現在、`--repo` には既存のリポジトリディレクトリが必要です。そのため、ID が重複し、
選択したいセッションの元のチェックアウトが削除されている場合、そのセッションを選択できません。

再開した実行では、継続元の実行も表示されます。provider や model をまたいだ
再開の場合は、その切り替えも表示されます。

```bash
ocr session show <session-id>
ocr session show --json <session-id>
ocr session show --repo . <session-id>
ocr session show --repo /path/to/repo <session-id>
```

| 引数            | デフォルト         | 説明                                                                     |
| --------------- | ------------------ | ------------------------------------------------------------------------ |
| `--repo <path>` | すべてのリポジトリ | 指定した既存のリポジトリディレクトリにセッションの検索範囲を限定します。 |
| `--json`        | `false`            | セッションのメタデータとファイル単位の項目を JSON として出力します。     |

### `ocr session comments`

セッションに保存されたすべてのレビューコメントを、`ocr review` のターミナル出力と
同じスタイル（パス、行範囲、重要度バッジ、提案 diff）で表示します。

```bash
ocr session comments <session-id>
ocr session comments --json <session-id>
ocr session comments --severity high <session-id>
ocr session comments --severity critical,high --category bug,security <session-id>
```

| 引数                | デフォルト           | 説明                                                                            |
| ------------------- | -------------------- | ------------------------------------------------------------------------------- |
| `--repo <path>`     | カレントディレクトリ | セッションを確認するリポジトリ。                                                |
| `--json`            | `false`              | コメントを JSON 配列として出力します。                                          |
| `--severity <list>` | すべて               | 含める重要度をカンマ区切りで指定します（`critical`、`high`、`medium`、`low`）。 |
| `--category <list>` | すべて               | 含めるカテゴリをカンマ区切りで指定します（例: `bug`、`security`）。             |

### `ocr session compare`

2つのセッションの指摘を4つに分類します：**new**（after セッションのみ）、
**persisting**（両方）、**resolved**（before セッションのみ）、
**not reviewed**（before セッションにあり、after セッションがそのファイルを
レビューしていないため解決済みとは数えないもの）。

照合はパス・カテゴリ・該当コード片で行い、行番号は使いません。そのため行が
ずれただけの指摘は persisting のままになります。after セッションのランマニフェストに
ファイル名変更が記録されている場合、照合前に旧パスを新パスへ対応付けます。

```bash
ocr session compare <before-session-id> <after-session-id>
ocr session diff <before-session-id> <after-session-id>
ocr session compare --json <before-session-id> <after-session-id>
```

2つのセッションは同じリポジトリのものである必要があります。異なる場合はエラー
になります。レビューモードが異なる場合は stderr に警告を出すだけなので、
`--json` の出力はそのままパイプできます。

| フラグ          | デフォルト           | 説明                                                                              |
| --------------- | -------------------- | --------------------------------------------------------------------------------- |
| `--repo <path>` | カレントディレクトリ | 比較するセッションが属するリポジトリ。                                            |
| `--json`        | `false`              | 比較結果を JSON で出力します（`new`、`persisting`、`resolved`、`not_reviewed`）。 |

### `ocr session export`

1つのセッションを自己完結型の HTML ファイル 1 つとしてレンダリングします。
ビューアのスタイルシートとスクリプトはインライン化されるため、生成された
ファイルはネットワークアクセスなしで `file://` から開け、CI がレビュー結果を
ビルド成果物として保存できます。

```bash
ocr session export -o review.html
ocr session export 20250601-100000-abc123 -o review.html
```

セッション id を指定しない場合は、そのリポジトリの最新セッションをエクスポートします。
成功した `ocr review` はセッション id を出力しないため、これが既定の動作です。
`-o` を指定しない場合、HTML は標準出力に書き出されます。

エクスポートされたページにはセッションが記録したレビュー対象のソース抜粋が
含まれます。公開する前に、リポジトリ自体と同じように慎重に取り扱ってください。

| フラグ                  | デフォルト           | 説明                                            |
| ----------------------- | -------------------- | ----------------------------------------------- |
| `--repo <path>`         | カレントディレクトリ | エクスポートするセッションが属するリポジトリ。  |
| `--output <path>`、`-o` | 標準出力             | HTML を標準出力ではなくファイルに書き出します。 |

### `ocr session rm`

`~/.opencodereview/sessions/` から保存済みのセッションを 1 つ削除します。Analysis レポートが付属している場合は、そのレポートと根拠、ログも削除されます。

```bash
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --repo ~/work/my-project
```

id だけで十分なので、どのディレクトリからでも実行できます。同じ id が複数の
リポジトリに保存されている場合は、候補を一覧表示して何も削除しません。`--repo`
で1つを指定してください。

セッションのリポジトリ、ブランチ、開始時刻、ファイル数、コメント数を表示し、
確認を求めます。**非対話的な stdin は「いいえ」として扱われる**ため、パイプラインや
CI ジョブで確認を省略するには `--yes`（`-y`）を渡してください。

メタデータを解析できないセッションも削除できます。まったく読み取れない場合は、
削除せずにエラーを報告します。`--repo` を指定した場合、別のリポジトリを記録している
セッションや、リポジトリを記録していないセッションは拒否されます。その場合は id
だけで削除してください。

| フラグ          | デフォルト         | 説明                                           |
| --------------- | ------------------ | ---------------------------------------------- |
| `--repo <path>` | すべてのリポジトリ | このリポジトリの下だけでセッションを探します。 |
| `--yes`、`-y`   | `false`            | 確認プロンプトを省略します。                   |

## `ocr rules`

ルールの自己確認です。サブコマンドは 1 つだけです:

```text
ocr rules check [flags] <file-path>

Flags:
  --repo <path>    確認対象のプロジェクトディレクトリ（既定値: 現在のディレクトリ）。
                   Git ワークツリー内では、そのルートからルールを読み込みます。
  --rule <path>    Path to a custom rule JSON file
```

与えられたファイルパスに対して、OCR は次を行います:

1. 4 層のルールチェーン（custom → project → global → system）を辿ります。
2. 最初に一致したものを採用します。
3. **出所となる層**、一致した **glob パターン**、そして解決された**ルールテキスト**を出力します。

```bash
$ ocr rules check src/main/java/com/example/Foo.java
File: src/main/java/com/example/Foo.java
Source: System built-in
Pattern: **/*.java
Rule:
────────────────────────────────────────
<contents of internal/config/rules/rule_docs/java.md>
────────────────────────────────────────
```

「なぜ自分のカスタムルールが発火しないのか？」を調査するのに使えます。優先順位の完全な説明は[レビュールール](../review-rules/)を参照してください。

## `ocr config`

key を `~/.opencodereview/config.json` に永続化し、対話的な設定 TUI を提供します。4 つのサブコマンドがあります:

```text
ocr config set <key> <value>
ocr config unset <key>                     Clear a saved config value
ocr config provider                        Interactive provider setup
ocr config model                           Interactive model selection
```

- **`set`**: 非対話的に単一の設定値を書き込みます（例: `ocr config set effort high`）。
- **`unset`**: 保存済みの設定値をクリアします。`provider`、`max_tokens`、`effort`、`custom_providers.<name>`、`mcp_servers.<name>` をサポートします。削除するものが現在有効なカスタムプロバイダーの場合、`provider` と `model` もクリアされます（`ocr config provider` を実行して再選択してください）。`ocr config unset effort` はデフォルトの `medium` プリセットに戻します。
- **`provider`**: 対話的なプロバイダー設定 TUI を起動します（追加の引数なし。非対話的には `ocr config set provider <name>` を使用してください）。
- **`model`**: 対話的な model 選択 TUI を起動します（追加の引数なし。非対話的には `ocr config set model <name>` を使用してください）。

key の完全なリファレンス、schema、例は[設定](../configuration/)を参照してください。

## `ocr auth`

`ocr auth login`、`status`、`logout` は既定で Sign in with ChatGPT を使用します。明示的な `--provider chatgpt` も引き続き使用できます。

`chatgpt` provider では公開された Sign in with ChatGPT フローを使用します。[ChatGPT プレビューガイド](../chatgpt-preview/)を参照してください。

```bash
ocr auth login --provider chatgpt
ocr auth login --provider chatgpt --no-browser
ocr auth login --provider chatgpt --enable-plan
ocr auth login --provider chatgpt --new-account
ocr auth status --provider chatgpt
ocr auth select <saved-client-id> --provider chatgpt
ocr auth logout --provider chatgpt --account <saved-client-id>
ocr llm models
```

`ocr auth` は `--provider chatgpt` と `--account <client-id>` を受け付けます。`login` はさらに `--no-browser`、`--new-account`、`--enable-plan` を受け付けます。ChatGPT では `--device` をサポートしません。`--enable-plan` は保存済み登録の同意を要求し、`--new-account` とは併用できません。モデル一覧はアカウントごとに異なります。一覧にないモデルも明示すれば使用できます。この provider の `extra_body` は `reasoning`、`text`、`prompt_cache_key` のみ対応します。アカウント管理、権限、制限は[ChatGPT プレビューガイド](../chatgpt-preview/)を参照してください。

## `ocr llm`

LLM ユーティリティコマンドです。3 つのサブコマンドがあります:

```text
ocr llm <sub-command>

Sub-commands:
  test         Send a test conversation to the configured LLM model
  providers    List all built-in LLM providers
  models       List current account-specific ChatGPT models
```

### `ocr llm test`

```text
ocr llm test
```

`ocr review` とまったく同じ方法で LLM エンドポイントを解決し、[`internal/config/testconnection/task.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/testconnection/task.json) からあらかじめ用意された chat リクエストを送信して、以下を出力します:

```
Source: <which strategy was used>
URL:    <endpoint URL>
Model:  <effective model>
<the model's reply>
✓ Connection test successful
```

非ゼロで終了した場合は、エンドポイントが完全に設定されていないか、リクエストが失敗した（ネットワーク / 認証 / モデルのエラー）ことを意味します。エラーメッセージがどのケースかを示します。

### `ocr llm providers`

```text
ocr llm providers [--json]
```

各組み込み LLM プロバイダーを 3 列のテーブルで一覧表示します:

```
Built-in providers:
  NAME        PROTOCOL    BASE URL
  ----        --------    --------
  anthropic   anthropic   https://api.anthropic.com
  …
```

続いて、`ocr config provider` で対話的に設定するか、`ocr config set provider <name>` で非対話的に設定できる旨のヒントが表示されます。

| Flag     | デフォルト | 説明                                                                                     |
| -------- | ---------- | ---------------------------------------------------------------------------------------- |
| `--json` | `false`    | テーブルではなく、プロバイダーのメタデータとモデルカタログを JSON 配列として出力します。 |

## `ocr viewer`

```text
ocr viewer [flags]

Flags:
  --addr <address>   listen address (default: localhost:5483)
  --open <mode>      when to open the browser: auto, always, never (default: auto)

Examples:
  ocr viewer                     # start and open the browser
  ocr viewer --addr :3000        # bind to all interfaces on port 3000
  ocr viewer --open=never        # just print the URL
  ocr viewer --open=always       # force it when auto declines (piped output, WSL)
```

埋め込み HTTP サーバーを起動し、`~/.opencodereview/sessions/...` を読み込んで、過去のレビューセッションをブラウザで扱いやすい UI としてレンダリングします。[セッションビューア](../viewer/)を参照してください。

`--open=auto` は、stdout が端末でないとき、`SSH_CONNECTION` が設定されていて
ディスプレイが転送されていないとき、Linux で `DISPLAY` も `WAYLAND_DISPLAY` も
ないときにブラウザを開くのを省略します。その理由は URL と併せて表示されます。
auto が見送るが実際にはブラウザに到達できる場合は `--open=always` を使います。

## `ocr version`

```text
ocr version
ocr --version
ocr -V
```

ビルド時に書き込まれたバージョン情報、短い Git commit（存在する場合）、プラットフォーム（`<GOOS>/<GOARCH>`）、ビルド日（存在する場合）、そして GitHub URL（`https://github.com/alibaba/open-code-review`）を出力します。

## ocr completion

`ocr` のシェル補完スクリプトを生成し、シェル内でコマンド名・フラグ・引数を Tab 補完できるようにします。

### Bash

現在のセッションのみ：

```bash
source <(ocr completion bash)
```

永続化（Linux）：

```bash
ocr completion bash > /etc/bash_completion.d/ocr
```

永続化（macOS）：

```bash
ocr completion bash > $(brew --prefix)/etc/bash_completion.d/ocr
```

### Zsh

シェル補完がまだ有効になっていない場合は、一度だけ実行してください：

```bash
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

その後、補完を永続的に読み込みます：

```bash
ocr completion zsh > "${fpath[1]}/_ocr"
```

反映させるには新しいシェルを開始する必要があります。

### Fish

現在のセッションのみ：

```bash
ocr completion fish | source
```

永続化：

```bash
ocr completion fish > ~/.config/fish/completions/ocr.fish
```

### PowerShell

現在のセッションのみ：

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

永続化 —— スクリプトを生成し、PowerShell プロファイルから読み込みます：

```powershell
ocr completion powershell > ocr.ps1
```

その後、`ocr.ps1` を読み込む行を PowerShell プロファイルに追加してください。

## ヒントと注意点

- `--audience agent` は `--format json` を**含意しません**。両者は異なることを制御します。UI の抑制 vs 構造化されたペイロードです。両方が必要な場合は組み合わせて使用してください。
- `--background` はレビュー品質を高めるのに最も効果的な引数の 1 つです。他の agent から呼び出す際は、常に要件 / PR の説明を渡してください。
- あるファイルの diff が単独で `MAX_TOKENS` の 80%（デフォルト `200000`）を超える場合、LLM を呼び出す前に破棄されます。これはログに記録されますが、実行を失敗にはしません。
- ファイルグループ内のどのファイルも `PLAN_MODE_LINE_THRESHOLD`（`50`）に達せず、かつ合計変更行数も `PLAN_MODE_GROUP_LINE_THRESHOLD`（`100`。複数ファイルのグループにのみ適用）に達しない場合、plan 段階は**自動的にスキップ**されます。

## 関連項目

- [クイックスタート](../quickstart/): インストールして最初のレビューを完了します。
- [設定](../configuration/): 引数の背後にある環境変数と config key。
- [レビュールール](../review-rules/): `--rule` 引数とルールの解決。
- [連携](../integrations/agent-skill/): agent と CI から `ocr review` を呼び出します。
