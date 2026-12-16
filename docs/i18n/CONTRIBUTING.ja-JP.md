# OpenCodeReviewへのコントリビューション

OpenCodeReviewへのコントリビューションに興味を持っていただきありがとうございます！タイポの修正、バグ報告、新機能の実装など、あらゆる貢献が重要です。

[English Version](../../CONTRIBUTING.md) | [简体中文版](CONTRIBUTING.zh-CN.md) | [한국어](CONTRIBUTING.ko-KR.md) | [Русский](CONTRIBUTING.ru-RU.md) | [Türkçe](CONTRIBUTING.tr-TR.md) | [Tiếng Việt](CONTRIBUTING.vi-VN.md) | [Bahasa Indonesia](CONTRIBUTING.id-ID.md) | [Português (Brasil)](CONTRIBUTING.pt-BR.md)

## 行動規範

このプロジェクトに参加することで、敬意と包摂性のある環境を維持することに同意したことになります。すべてのやり取りにおいて、親切かつ建設的であるよう心がけてください。

## コントリビューションの方法

コードを書く以外にも、さまざまな貢献の方法があります：

- **バグ報告** — 何か壊れているものを見つけましたか？再現手順を添えてissueを開いてください。
- **機能提案** — 改善のアイデアがありますか？[GitHub Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas)で会話を始めるか、[Feature Request](https://github.com/alibaba/open-code-review/issues/new?template=feature_request.yml) issueを開くことができます。
- **ドキュメントの改善** — タイポの修正、説明の明確化、例の追加など。問題の報告には[Documentation Issue](https://github.com/alibaba/open-code-review/issues/new?template=docs_report.yml)を開くこともできます。
- **プルリクエストのレビュー** — 他のコントリビューターのコードレビューを手伝ってください。
- **コードを書く** — バグ修正、機能追加、パフォーマンス改善など。

## はじめに

### 前提条件

- [Go 1.26.10+](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

### セットアップ

```bash
# 1. GitHubでリポジトリをフォーク

# 2. フォークをクローン
git clone https://github.com/<your-username>/open-code-review.git
cd open-code-review

# 3. upstreamリモートを追加（メインリポジトリから更新を同期するため）
git remote add upstream https://github.com/alibaba/open-code-review.git

# 4. プロジェクトをビルド
make build

# 5. テストを実行
make test
```

すべてパスすれば、コントリビューションの準備完了です。

> **注意:** `upstream`リモートはコントリビューターにとって読み取り専用です — メインリポジトリから最新の変更を取得するために使います。upstreamに直接プッシュすることはできません。すべてのコントリビューションは自分のフォーク（`origin`）にプッシュし、Pull Request経由で提出する必要があります。

## 開発ワークフロー

### ブランチ運用

`main`からフィーチャーブランチを作成します：

```bash
git checkout main
git pull upstream main
git checkout -b feat/your-feature-name
```

変更の種類を示すプレフィックスを使用してください：

| プレフィックス | 用途                                  |
| ----------- | ------------------------------------- |
| `feat/`     | 新機能                                |
| `fix/`      | バグ修正                              |
| `docs/`     | ドキュメントのみ                      |
| `refactor/` | コードのリファクタリング（動作変更なし） |
| `test/`     | テストの追加・更新                    |
| `chore/`    | ビルド、CI、ツーリングの変更          |

### コミットメッセージ

[Conventional Commits](https://www.conventionalcommits.org/)形式に従ってください：

```
<type>(<scope>): <short summary>

[optional body]
```

例：

```
feat(viewer): add session search
fix(llm): handle timeout errors in Anthropic API calls
docs(README): update configuration examples
```

`PR Commit Policy` は、PR タイトルと本文を含むすべてのコミットメッセージを、
大文字・小文字を区別せずに検査します。`[skip ci]`、`[ci skip]`、`[no ci]`、
`[skip actions]`、`[actions skip]`、または `skip-checks: true` / `skip-checks:true`
だけの行を含めないでください。

検査に失敗した場合は、PR タイトルを編集するか、自分の作業ブランチで該当するコミットメッセージを書き換えてください。
これらの指示を含まないコミットを追加しても、過去のコミットの違反は解消されません。
PR の説明ではこれらの指示について議論でき、検査の対象にはなりません。

### ライセンスヘッダー

すべてのソースファイル（`.go`、`.js`、`.mjs`、`.ts`、`.tsx`、`.kt`、`.kts`、`.sh`、`.py`、`.css`）にはSPDXライセンスヘッダーが必要です。新しいファイルを作成した後、以下を実行してください：

```bash
make license-add
```

このコマンドは必要なヘッダーを自動的に追加します。CIはヘッダーが不足しているPRを拒否します。

### コード品質

変更を提出する前に、すべてのチェックをパスすることを確認してください：

```bash
# フォーマット、リント、ライセンスヘッダーの検証
make check

# レース検出付きでテストを実行
make test

# ビルドが成功すること
make build
```

### プロジェクト構成

```
├── acp/                  # CLI 向け ACP アダプター
├── bin/                  # NPMラッパー
├── cmd/opencodereview/   # CLIエントリーポイント
├── docs/                 # ローカライズ版 README と CONTRIBUTING
├── examples/             # CI/CD 連携のサンプル
├── extensions/           # エディタ拡張（VS Code と IDEA）
├── imgs/                 # ロゴ、ベンチマーク、ハイライト画像
├── internal/
│   ├── agent/            # レビューエージェントのロジック
│   ├── chatgptauth/      # ChatGPT の OAuth と認証情報管理
│   ├── config/           # 設定管理
│   ├── delegate/         # 委任モードのレビュー仕様（LLM なし）
│   ├── diff/             # Git diffのパース
│   ├── gitcmd/           # 同時実行数を制限する git サブプロセスランナー
│   ├── llm/              # LLM APIクライアント（Anthropic、Bedrock、OpenAI）
│   ├── llmloop/          # サブタスク共有のツール使用ループ
│   ├── mcp/              # MCP サーバークライアントとツールアダプター
│   ├── model/            # データモデル
│   ├── pathutil/         # 正規化パスと包含チェック
│   ├── release/          # リリース資産 URL の命名チェック
│   ├── scan/             # ファイル全体のコードレビュー（ocr scan）
│   ├── session/          # レビューセッション管理
│   ├── stdout/           # 切り替え可能な stdout ライター
│   ├── suggestdiff/      # 提案表示用の行単位 diff
│   ├── telemetry/        # OpenTelemetry統合
│   ├── tool/             # 組み込みツール（file_read、code_searchなど）
│   └── viewer/           # WebUIセッションビューアー
├── npm/                  # プラットフォーム別の optional バイナリパッケージ
├── pages/                # ランディングページ
├── plugins/              # コーディングエージェント向けプラグイン
├── scripts/              # インストール、公開、チェック用スクリプト
└── skills/               # エージェントスキルのマニフェスト
```

## AI支援開発

開発を AI に手伝ってもらうこと自体はまったく問題なく、それで貢献が楽になるならむしろ歓迎します。受け入れられないのは、モデルが生成したコードを読まないまま提出し、その冗長さや誤りを一切直さないことです。そうした提出はレビューのやり取りを滞らせ、プルリクエストを前に進めにくくします。

AI を開発に使った場合は、下記のルールに従ってください。

### ルール:

1. **初期のIssueまたはPull Requestで、AI/LLMを使用したこと、および使用したツール/モデルなどを開示しなければなりません。**
2. AIが書いたすべてのコードを理解し、AIが何をしたのか把握する必要があります。
3. レビュアーが変更の理由を尋ねた場合は、自分が書いたものであれAIが書いたものであれ、自分で説明できなければなりません。メンテナーからの質問やレビューコメントへの回答の内容は、あなた自身の理解に基づくものでなければなりません。AI/LLMは翻訳や文章の推敲にのみ使用でき、回答そのものを生成させてはいけません。
4. PR内に `AI生成 -> 修正 -> 修正 -> 修正` のような繰り返しのサイクルが現れてはなりません。これは、AIが生成したコードをレビューせず、問題が発生するたびにAIに修正させて繰り返している可能性を示しています。
5. メンバーにレビューを依頼する前に、AI/LLMが生成したコード、テキストなどのすべての内容を必ず自分でレビューする必要があります。
6. 「Assisted-by」「Co-developed-by」または類似のトレーラーを使ってコミットをAI/LLMに帰属させてはなりません。
7. 冗長なコミットメッセージを書かないでください。重要な情報は、折りたたまれたコミットメッセージではなく、PRの説明に記載してください。
8. 上記のすべてを行うことを望まない場合、または行うことができない場合は、IssueまたはPull Requestをクローズしてください。

ありがとうございます！

## ドキュメントへのコントリビューション

ドキュメントはOpenCodeReviewの重要な一部です。READMEファイル、インラインコードコメント、設定例、その他ユーザー向けテキストの改善を歓迎します。

### ドキュメントコントリビューションに該当するもの

- タイポ、文法エラー、リンク切れの修正
- 分かりにくい説明の明確化や不足しているコンテキストの追加
- コマンドや設定オプションの使用例の追加
- 古くなった内容の更新（機能変更後など）
- `docs/i18n/` にある README やコントリビューションガイドの翻訳・改善

### ドキュメントのワークフロー

1. 問題を見つけたが自分で修正する予定がない場合は、[Documentation Issue](https://github.com/alibaba/open-code-review/issues/new?template=docs_report.yml)を開いてください。
2. 自分で修正したい場合は、リポジトリをフォークし、変更を加え、`docs/`ブランチプレフィックス（例：`docs/fix-config-example`）でPRを提出してください。
3. ドキュメントのみのPRにテストの変更は不要ですが、含めるコマンドやコードスニペットが正確であることを確認してください。

### ドキュメントファイル

| ファイル                          | 用途                                     |
| --------------------------------- | ---------------------------------------- |
| `README.md`                       | メインのプロジェクトドキュメント（英語） |
| `docs/i18n/README.zh-CN.md`       | 中国語訳                                 |
| `docs/i18n/README.tr-TR.md`       | トルコ語訳                               |
| `docs/i18n/README.fr-FR.md`       | フランス語訳                             |
| `docs/i18n/README.id-ID.md`       | インドネシア語訳    |
| `docs/i18n/README.pt-BR.md`       | ブラジルポルトガル語訳 |
| `CONTRIBUTING.md`                 | コントリビューションガイド（英語）       |
| `docs/i18n/CONTRIBUTING.zh-CN.md` | コントリビューションガイド（中国語）     |
| `docs/i18n/CONTRIBUTING.tr-TR.md` | コントリビューションガイド（トルコ語）   |
| `docs/i18n/CONTRIBUTING.id-ID.md` | コントリビューションガイド（インドネシア語）    |
| `docs/i18n/CONTRIBUTING.pt-BR.md` | コントリビューションガイド（ブラジルポルトガル語） |

## 変更の提出

### Issueを開く

大きな変更に取り組む前に、まずissueを開いてアプローチについて議論してください。これにより、作業の重複を防ぎ、コントリビューションがプロジェクトの方向性と一致することを確認できます。

バグを報告する際は、以下を含めてください：

1. OpenCodeReviewのバージョン（`ocr version`）
2. OSとアーキテクチャ
3. 再現手順
4. 期待される動作と実際の動作
5. 関連するログやエラーメッセージ

### Pull Requestのプロセス

1. **PRはフォーカスを絞る** — 1つのPRには1つの論理的な変更のみ。複数の独立した変更がある場合は、別々のPRとして提出してください。
2. **テストを書く** — 動作の変更にはテストを追加・更新してください。
3. **ドキュメントを更新する** — 変更がユーザー向けの動作に影響する場合は、関連ドキュメントを更新してください。
4. **CLAに署名する** — すべてのコントリビューターは、PRがマージされる前にContributor License Agreementに署名する必要があります（下記参照）。
5. **PRテンプレートに記入する** — 変更の内容と理由を記述してください。

### PRタイトルの形式

コミットメッセージと同じConventional Commits形式を使用してください：

```
feat(viewer): add session search
```

### レビュープロセス

- メンテナーがPRをレビューします。通常は数営業日以内です。
- 変更をお願いすることがあります — これは通常の協力的なプロセスであり、敵対的なものではありません。
- 承認されると、メンテナーがPRをマージします。

## PR を早くレビューしてもらうためのヒント

PR を素早くレビュー・マージしてもらいたいですか？以下のプラクティスが役立ちます：

- **CLA に早めに署名する** — 多くの初回コントリビューターが CLA ボットのコメントを見落として手続きが止まっています。ボットが表示されたらすぐに Contributor License Agreement に署名してください——CLA 未署名の PR はマージできません。
- **すべての CI チェックをパスさせる** — CI が失敗している PR はレビューされません。プッシュ前にローカルで `make test` と `make build` を実行して、問題を早期に発見してください。
- **変更を焦点を絞って小さく保つ** — 一つのことだけを行う PR は、無関係な変更が混在する PR よりもはるかにレビューしやすいです。小さい PR はレビューが早く、修正の往復も少なくなります。
- **明確で正確な説明を書く** — *何を*変更し、*なぜ*変更したかを説明してください。説明は実際の diff と一致している必要があります——両者が一致しないとレビュアーの信頼を失います。開発中にスコープが変わった場合は、レビュー依頼前に説明を更新してください。
- **動作変更にはテストを含める** — テストのない新機能やバグ修正は疑問を生じさせます。テストは正確性を示し、レビュアーが意図された動作を理解する助けになります。
- **既存のコードパターンに従う** — 周囲のコードのスタイル、命名規則、アーキテクチャに合わせてください。一貫性はレビュアーの認知負荷を減らし、スタイルのみのレビューコメントを避けられます。
- **フィードバックに迅速に対応する** — レビュアーが変更を求めた場合、素早く対応してレビューサイクルを短く保ちましょう。意見が異なる場合は、コメントを無視するのではなく、理由を説明してください。

## Contributor License Agreement（CLA）

コントリビューションをマージする前に、すべてのコントリビューターにAlibaba Open Source Contributor License Agreementへの署名をお願いしています。これにより、プロジェクトがライセンス条項の下で配布できることが保証されます。

最初のPRを開くと、CLAボットが手順を記載したコメントを投稿します。リンクをたどって電子署名するだけです — 1分もかかりません。

## 初めてのコントリビューター

プロジェクトは初めてですか？以下のラベルが付いたissueを探してみてください：

- [`good first issue`](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) — 始めるのに最適な、小さくスコープが明確なタスク。
- [`help wanted`](https://github.com/alibaba/open-code-review/labels/help%20wanted) — コミュニティの協力を歓迎するissue。

始めるのに適した領域：

- エラーメッセージやCLI出力の改善
- テストされていないコードパスへのテストの作成
- ドキュメントの改善

## コミュニティ

- **バグ報告** — [GitHub Issues](https://github.com/alibaba/open-code-review/issues)
- **機能提案** — [GitHub Discussions (Ideas)](https://github.com/alibaba/open-code-review/discussions/categories/ideas)または[Feature Request Issue](https://github.com/alibaba/open-code-review/issues/new?template=feature_request.yml)
- **質問 & ヘルプ** — OpenCodeReviewの使い方について質問があれば、お気軽に[GitHub Discussions](https://github.com/alibaba/open-code-review/discussions)で質問してください

## ライセンス

OpenCodeReviewにコントリビューションすることで、あなたのコントリビューションが[Apache License 2.0](../../LICENSE)の下でライセンスされることに同意したことになります。
