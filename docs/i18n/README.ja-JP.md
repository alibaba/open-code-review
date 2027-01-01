<div align="center">
  <a href="https://open-codereview.ai">
    <img src="../../imgs/logo-core.svg" alt="OpenCodeReview logo" width="180" />
  </a>
  <h1>OpenCodeReview</h1>
</div>

<p align="center">
  <a href="https://trendshift.io/repositories/41087?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-41087" target="_blank" rel="noopener noreferrer">
    <img src="https://trendshift.io/api/badge/repositories/41087" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/weekly" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/monthly?language=Go" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://www.npmjs.com/package/@alibaba-group/open-code-review"><img alt="npm" src="https://img.shields.io/npm/v/@alibaba-group/open-code-review?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/actions/workflows/release.yml"><img alt="Build status" src="https://img.shields.io/github/actions/workflow/status/alibaba/open-code-review/release.yml?style=flat-square" /></a>
  <a href="https://app.codecov.io/gh/alibaba/open-code-review"><img alt="Go test coverage" src="https://img.shields.io/codecov/c/github/alibaba/open-code-review/main?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/blob/main/LICENSE"><img alt="License" src="https://img.shields.io/github/license/alibaba/open-code-review?style=flat-square" /></a>
  <a href="https://deepwiki.com/alibaba/open-code-review"><img alt="Ask DeepWiki" src="https://img.shields.io/badge/Ask-DeepWiki-blue?style=flat-square" /></a>
  <a href="https://www.bestpractices.dev/projects/13328"><img alt="OpenSSF Best Practices" src="https://img.shields.io/badge/OpenSSF-Gold-D4AF37?style=flat-square" /></a>
</p>
<p align="center">
  <a href="#supported-platforms"><img alt="Windows" src="https://img.shields.io/badge/Windows-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="macOS" src="https://img.shields.io/badge/macOS-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="Linux" src="https://img.shields.io/badge/Linux-supported-blue.svg" /></a>
  <a href="#supported-agents"><img alt="Claude Code" src="https://img.shields.io/badge/Claude_Code-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Codex" src="https://img.shields.io/badge/Codex-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Copilot CLI" src="https://img.shields.io/badge/Copilot_CLI-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Cursor" src="https://img.shields.io/badge/Cursor-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Kimi Code" src="https://img.shields.io/badge/Kimi_Code-supported-blueviolet.svg" /></a>
</p>
<p align="center">
  <a href="../../README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | 日本語 | <a href="README.ko-KR.md">한국어</a> | <a href="README.ru-RU.md">Русский</a> | <a href="README.tr-TR.md">Türkçe</a> | <a href="README.fr-FR.md">Français</a> | <a href="README.vi-VN.md">Tiếng Việt</a> | <a href="README.id-ID.md">Bahasa Indonesia</a> | <a href="README.pt-BR.md">Português (Brasil)</a>
</p>

---

## Open Code Reviewとは？

Open Code ReviewはAIを活用したコードレビューCLIツールです。もともとはAlibaba Group社内の公式AIコードレビューアシスタントとして誕生し、過去2年間で数万人の開発者にサービスを提供し、数百万件のコード欠陥を発見してきました。大規模な環境で徹底的に検証された後、コミュニティ向けのオープンソースプロジェクトとして公開されました。モデルのエンドポイントを設定するだけで使い始められます。

Gitのdiffを読み取り、変更されたファイルをツール利用機能を持つエージェント経由で設定可能なLLMに送信し、行レベルの精度で構造化されたレビューコメントを生成します。エージェントはファイル全体の内容を読み取り、コードベースを検索し、コンテキストのために他の変更ファイルを参照し、深いレビューを生成できます — 単なる表面的なdiffへのフィードバックではありません。diffレビュー以外にも、`ocr scan` はファイル全体をレビューできます。不慣れなコードベースの監査や、意味のあるdiffがないディレクトリの検査に便利です。

詳細は[公式サイト](https://open-codereview.ai)をご覧ください。

![Highlights](../../imgs/highlights-ja.png)

## ベンチマーク

> 評価用データセットでの成績と、Alibaba 社内の数万人の開発者が日々取り組むコードレビューをもとに、Open Code Review の改善を続けています。大規模な開発現場でも日常的に使えるよう、レビューの品質、トークン消費量、レビューにかかる時間のバランスを重視しています。

コードレビューの品質評価には [AACR-Bench](https://open-codereview.ai/benchmark) を使用しています。対象は、さまざまなプログラミング言語を使うオープンソースプロジェクトの実際のプルリクエストです。データセットには、開発者が書いたレビューコメントと複数の AI モデルが生成したレビューコメントを、ともにクリーニングしたうえで収録しています。不具合のアノテーションは、経験豊富なエンジニアが相互に検証しています。

AACR-Bench v2.1 では、判定モデルに **Claude Sonnet 5.5** を採用し、AACR-Bench のデフォルトのプロンプトとパラメータを使用しています。各バージョンの評価の詳細は[ランキング](https://open-codereview.ai/benchmark)をご覧ください。

<a href="https://huggingface.co/datasets/Alibaba-Aone/aacr-bench"><img src="https://huggingface.co/favicon.ico" alt="Hugging Face" width="20" height="20" /> Hugging FaceでAACR-Benchデータセットを見る</a>。

| 指標                         | 測定内容                             | 重要性                           |
| ---------------------------- | ------------------------------------ | -------------------------------- |
| **F1**                       | 精度とリコールの調和平均             | レビュー品質を示す最良の単一指標 |
| **精度 (Precision)**         | 報告された問題のうち実際の欠陥の割合 | 高い = 確認すべき偽陽性が少ない  |
| **リコール (Recall)**        | 実際の欠陥のうち発見された割合       | 高い = 見逃しが少ない            |
| **平均時間 (Avg Time)**      | レビューあたりの実時間               | CIパイプラインの待機時間に影響   |
| **平均トークン (Avg Token)** | レビューあたりの総トークン消費量     | APIコストに直接影響              |

![Benchmark](../../imgs/benchmark-ja.png)

## なぜOpen Code Reviewなのか？

### 汎用エージェントの問題点

Claude CodeのSkillsのような汎用エージェントをコードレビューに使ったことがあれば、次のような課題に直面したことがあるはずです：

- **不完全なカバレッジ** — 大きな変更セットでは、エージェントが「手を抜き」、一部のファイルだけを選択的にレビューして他を見落としがちです。
- **位置のずれ** — 報告された問題が実際のコード位置と一致せず、行番号やファイル参照がターゲットからずれることが頻繁にあります。
- **不安定な品質** — 自然言語駆動のSkillsはデバッグが難しく、わずかなプロンプトの違いでレビュー品質が大きく変動します。

根本原因は、純粋に言語駆動のアーキテクチャにはレビュープロセスに対するハードな制約が欠けていることです。

### コア設計: 決定論的エンジニアリング × エージェントのハイブリッド

Open Code Reviewのコア哲学は、決定論的エンジニアリングとエージェントを組み合わせ、それぞれが得意とする領域を担当させることです。

**決定論的エンジニアリング — ハードな制約**

*絶対に間違えてはならない*レビューステップについては、言語モデルではなくエンジニアリングロジックが正しさを保証します：

- **正確なファイル選択** — どのファイルをレビューし、どのファイルをフィルタリングすべきかを正確に決定し、重要な変更が見落とされないようにします。
- **スマートなファイルバンドル** — 関連するファイルを単一のレビューユニットにグループ化します（例：`message_en.properties`と`message_zh.properties`はまとめてバンドルされます）。各バンドルは分離されたコンテキストを持つサブエージェントとして実行されます — 非常に大きな変更セットでも安定する分割統治戦略で、自然に並行レビューもサポートします。
- **きめ細かなルールマッチング** — 各ファイルの特性に応じてレビュールールをマッチングし、モデルの注意を鋭く集中させ、情報ノイズを発生源から排除します。純粋に言語駆動のルール誘導と比べて、テンプレートエンジンベースのルールマッチングはより安定的で予測可能です。
- **外部の位置特定・リフレクションモジュール** — 独立したコメント位置特定モジュールとコメントリフレクションモジュールにより、AIフィードバックの位置精度と内容精度の両方を体系的に向上させます。

**エージェント — 動的な意思決定**

エージェントの強みは、最も重要な領域 — 動的な意思決定と動的なコンテキスト取得 — に集中させています：

- **シナリオに最適化されたプロンプト** — コードレビュー向けに深く最適化されたプロンプトテンプレートにより、効果を高めつつトークン消費を削減します。
- **シナリオに最適化されたツールセット** — 大規模な本番データにおけるツール呼び出しトレースの詳細な分析 — 呼び出し頻度の分布、ツールごとの繰り返し率、新しいツールが呼び出しチェーン全体に与える影響など — から抽出された、汎用エージェントツールキットよりもコードレビューにおいて安定的で予測可能な専用ツールセットです。

## 使い方

<a id="supported-platforms"></a>

### 前提条件

- **対応 OS:** Windows、macOS、Linux。
- **Git >= 2.41** — Open Code Review は diff 生成、コード検索、リポジトリ操作に Git を利用します。

<a id="supported-agents"></a>

### Agent Skills

Claude Code、Codex、Copilot CLI、Cursor、Google Antigravity、Kimi Codeなど、Agent Skillsに対応しローカルコマンドを実行できるエージェントで利用できます。両モードとも **Git >= 2.41** と **`ocr` CLI** が必要ですが、OCRのモデルプロバイダー設定が必要なのはネイティブモードだけです。

#### 1. スキルをインストール

レビュー対象のプロジェクト内で実行し、インストーラーで必要なスキルとエージェントを選択します。

```bash
npx skills add alibaba/open-code-review
```

`ocr` がなければ、スキルは環境の権限に従ってエージェントにインストールを案内します。事前に `npm install -g @alibaba-group/open-code-review` を実行しても構いません。プラグインや手動インストールについては[エージェント別ガイド](../../plugins/open-code-review/README.md)を参照するか、[`skills/`](../../skills/) 内の必要なフォルダーをエージェントのスキルディレクトリにコピーしてください。

#### 2. レビューモードを選択

|              | ネイティブモード                                                            | デリゲートモード                                                               |
| ------------ | --------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| スキル       | [`open-code-review`](../../skills/open-code-review/SKILL.md)                | [`open-code-review-delegate`](../../skills/open-code-review-delegate/SKILL.md) |
| レビュー担当 | OCR専用のレビューエージェントとパイプライン                                 | OCRのレビューパイプラインとガードレールに従う現在のエージェント                |
| モデルと認証 | OCR独自のプロバイダー設定                                                   | ホストエージェントの既存モデルと認証                                           |
| 適した用途   | OCR用のモデルエンドポイントがあり、完全なレビューパイプラインを使いたい場合 | 別のAPIキーがない、または既存のエージェントの契約・設定を使いたい場合          |

**別のキーがなければ、デリゲートモードから始めてください。** 不要になるのはOCRのプロバイダー設定だけで、ホストエージェントの認証、利用制限、料金は引き続き適用されます。エージェントのサブスクリプションは、ネイティブモード用のAPI認証情報にはなりません。デリゲートモードでは、OCRのCLIとスキルが共同でレビューパイプラインとガードレールを提供します。ファイル選択、ルール解決、カバレッジ要件、構造化された報告が含まれます。ホストエージェントがこの手順に沿って分析・位置特定・報告を行い、OCRの完全なネイティブパイプラインを実行するわけではありません。

ネイティブモードでは `ocr config provider` と `ocr config model` で一度設定します。認証要件はプロバイダーによって異なります。[設定](https://open-codereview.ai/docs/configuration)を参照してください。

### CLI

#### インストール

```bash
npm install -g @alibaba-group/open-code-review
```

インストール後、`ocr`コマンドがグローバルに利用可能になります。

その他のインストール方法（インストールスクリプト、GitHub Release バイナリ、ソースビルド）については、[インストールガイド](https://open-codereview.ai/docs/installation)を参照してください。

#### クイックスタート

**1. LLMの設定**

コードレビューの前にLLMの設定が必要です。[デリゲートモード](https://open-codereview.ai/docs/delegate)を使用する場合は不要です。

- **OCR がモデルを呼び出す場合:** `ocr review`、`/open-code-review:review` コマンド、`open-code-review` スキルは、Claude Code Team/Pro サブスクリプションのログインではなく、OCR 側のプロバイダー設定を使用します。認証要件はプロバイダーによって異なります。[設定](https://open-codereview.ai/docs/configuration)を参照してください。
- **ホストエージェントがモデルを呼び出す場合:** `/open-code-review:delegate-review` コマンドと `open-code-review-delegate` スキルは、ホストエージェントに設定されたモデルと認証方式を使用します。OCR 側で LLM や認証情報を別途設定する必要はありません。[Claude Code のインストール手順](../../plugins/open-code-review/README.md#claude-code)を参照してください。

```bash
ocr config provider          # ビルトインプロバイダーを選択またはカスタムプロバイダーを追加
ocr config model             # アクティブなプロバイダーのモデルを選択
```

![Model providers](../../imgs/providers-ja.jpg)

対話的UIがプロバイダーの選択、APIキーの入力、モデル設定をガイドし、完了後に自動的に接続テストを行います。

CLIセットアップ、環境変数、カスタムプロバイダーなどの高度な設定については、[設定ガイド](https://open-codereview.ai/docs/configuration)を参照してください。

**2. レビュー**

```bash
cd your-project

# ワークスペースモード — ステージ済み・未ステージ・未追跡のすべての変更をレビュー
ocr review

# 現在のブランチ — main から分岐した後の変更をレビュー（--to のデフォルトは HEAD）
ocr review --from main

# ブランチ範囲 — main から分岐した後の feature-branch の変更をレビュー（マージベースモード）
ocr review --from main --to feature-branch

# 単一コミット
ocr review --commit abc123

# 中断した範囲または単一 commit レビューを再開
ocr session list
ocr review --from main --to feature-branch --resume <session-id>

# フルファイルスキャン — diffではなくファイル全体をレビュー（git履歴不要）
ocr scan                          # リポジトリ全体をスキャン
ocr scan --path internal/agent    # ディレクトリまたは特定のファイルをスキャン
ocr scan --resume <session-id>   # 中断したフルファイルスキャンを再開

# 結果をファイルに出力（AI ホストエージェント推奨）
ocr review --format json --output result.json

# デリゲートモード — AI コーディングエージェントが自らレビューを実行
# OCR はファイル選択とルール解決を担当。LLM 設定不要
ocr delegate preview
ocr delegate rule src/main.go src/handler.go
```

`ocr session list` は終了したセッションをキャッシュします。キャッシュの無効化に必要な変更をすべて検出できるとは限りません。大きなログファイルの途中だけを編集し、ファイル識別子、サイズ、タイムスタンプ、先頭と末尾のサンプル部分が変わらなかった場合、一覧に古い要約が表示されることがあります。リポジトリのセッションディレクトリから `.ocr-list-v1.cache` を削除すると、次に一覧を表示したときにキャッシュが再構築されます。

## ドキュメント

完全なドキュメントは **[open-codereview.ai/docs](https://open-codereview.ai/docs)** にあります：

- [クイックスタート](https://open-codereview.ai/docs/quickstart) — インストールして最初のレビューを実行
- [インストール](https://open-codereview.ai/docs/installation) — すべてのプラットフォームとパッケージマネージャー
- [CLI リファレンス](https://open-codereview.ai/docs/cli-reference) — すべてのコマンドとフラグ
- [レビュールール](https://open-codereview.ai/docs/review-rules) — レビュールールのカスタマイズ、パスフィルタリングとターゲティング
- [設定](https://open-codereview.ai/docs/configuration) — 設定キーと環境変数
- [MCP サーバー](https://open-codereview.ai/docs/mcp) — 外部ツールでレビューエージェントを拡張
- コーディングエージェント連携 — 使用するプラットフォームを選択
  - [Claude Code](../../plugins/open-code-review/README.md#claude-code) — レビュー用スラッシュコマンドを含むプラグインをインストール
  - [Codex](../../plugins/open-code-review/README.md#codex) — 呼び出し可能なレビュースキルを含むプラグインをインストール
  - [Copilot CLI](../../plugins/open-code-review/README.md#copilot-cli) — ネイティブモードとデリゲートモードのレビュースキルを含むプラグインをインストール
  - [Cursor](../../plugins/open-code-review/README.md#cursor) — 移植可能なレビュースキルを含むプラグインをインストール
  - [Google Antigravity](../../pages/src/content/docs/ja/integrations/agent-skill.md#google-antigravity) — ネイティブモードとデリゲートモードに対応したレビュープラグインをインストール
  - [Kimi Code](../../plugins/open-code-review/README.md#kimi-code) — レビュー用スラッシュコマンドとスキルを含むプラグインをインストール
  - [MiniMax Code](../../plugins/open-code-review/README.md#minimax-code) — MiniMax Code にレビュースキルをインストール
  - [OpenCode](../../plugins/open-code-review/opencode/README.md) — ネイティブレビュー・ツールとスラッシュコマンドをインストール
  - [QCA Forward](../../plugins/open-code-review/qca/README.md) — QCA ホストモデルと公開可能なテンプレートで委任モードを実行
  - [Skill 対応エージェント](https://open-codereview.ai/docs/agent-skill) — 移植可能なエージェントスキルをインストール
- レビュー実行モード — 連携後、どの LLM がレビューを実行するかを選択
  - [デフォルト（OCR が管理）](https://open-codereview.ai/docs/configuration) — OCR が設定済みの LLM を使用してレビューを実行
  - [デリゲートモード](https://open-codereview.ai/docs/delegate) — コーディングエージェントが自身の LLM を使用してレビューを実行。OCR の API キーは不要
- [CI/CD 連携](https://open-codereview.ai/docs/cicd) — GitHub Actions、GitLab CI、GitFlic CI、Gerrit、Azure Pipelines との統合
- [セッションビューアー](https://open-codereview.ai/docs/viewer) — ブラウザでレビューセッションを閲覧・再生、コメントを修正済み/無視としてマークして非表示にできます
- [テレメトリー](https://open-codereview.ai/docs/telemetry) — 可観測性のためのOpenTelemetry統合
- [FAQ](https://open-codereview.ai/docs/faq) — よくある質問とトラブルシューティング

## コントリビューション

このプロジェクトは、貢献してくださるすべての方々のおかげで成り立っています。開発環境のセットアップ、コーディングガイドライン、プルリクエストの提出方法については[CONTRIBUTING.ja-JP.md](CONTRIBUTING.ja-JP.md)を参照してください。

<a href="https://github.com/alibaba/open-code-review/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=alibaba/open-code-review" />
</a>

## ライセンス

[Apache-2.0](../../LICENSE) — Copyright 2026 Alibaba
