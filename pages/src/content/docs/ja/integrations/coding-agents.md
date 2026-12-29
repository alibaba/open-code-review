---
title: コーディングエージェント
---

Open Code Review（OCR）のコーディングエージェント連携には、各プラットフォーム向けのプラグインと共通の Agent Skills が使えます。

利用するエージェントとレビュー用モデルを選びます。どちらのモードも Git 2.41 以上と `ocr` CLI が必要です。

## エージェントを選ぶ {#choose-your-agent}

| コーディングエージェント | 連携方法 | セットアップ |
| --- | --- | --- |
| Claude Code | スラッシュコマンド | [Claude Code ガイド](../claude-code/) |
| GitHub Copilot CLI | Agent Skills | [GitHub Copilot CLI ガイド](../copilot-cli/) |
| Codex | Agent Skills | [Codex プラグインの手順](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Agent Skills | [Cursor プラグインの手順](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Agent Skills | [Google Antigravity の手順](../agent-skill/#google-antigravity) |
| Kimi Code | スラッシュコマンドと Agent Skills | [Kimi Code プラグインの手順](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| MiniMax Code | Agent Skills | [MiniMax Code の手順](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#minimax-code) |
| OpenCode | ネイティブツール | [OpenCode 連携ガイド](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Agent Skill と Forward テンプレート | [QCA Forward 連携ガイド](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## レビューモードを選ぶ {#choose-a-review-mode}

- **OCR によるレビュー。** OCR が [設定済みの LLM](../../configuration/) を使ってレビューします。
- **ホストエージェントによるレビュー。** ホストエージェントが自身のモデルでレビューします。OCR が対象ファイルを選び、レビュールールを提供します。[デリゲーションモード](../delegate/)を参照してください。

QCA Forward はデリゲーションモードを使います。表にある他の連携方法は両方のモードに対応しています。

## その他のコーディングエージェント {#other-coding-agents}

Agent Skills に対応し、ローカルコマンドを実行できるエージェントでは、[Agent Skill ガイド](../agent-skill/)に従ってレビュースキルをインストールできます。
