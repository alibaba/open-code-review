---
title: Telemetria
---

A telemetria vem **desativada por padrão**. Ative o OpenTelemetry para acompanhar tempo, tokens e erros de várias revisões. Para uma única revisão, consulte **Token Usage** em `ocr viewer`.

## Ativar e desativar {#enabling-telemetry}

Teste uma execução com o exportador padrão de console, que escreve em stdout. Se houver um endpoint configurado, os dados irão para ele.

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

Para manter ativo, execute `ocr config set telemetry.enabled true`. Para desativar, remova também a variável de ambiente:

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## Conectar um coletor OTLP {#endpoint-format}

Configure o endpoint e ative a telemetria. Para HTTP, informe a URL base. O OCR acrescenta `/v1/traces` e `/v1/metrics`. Para gRPC, omita o caminho. `https://` e `host:port` usam TLS; `http://` não.

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
ocr review --commit HEAD
```

<details>
<summary>OTLP/gRPC</summary>

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=grpc
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317
ocr review --commit HEAD
```

</details>

| Campo | Padrão | Observações |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`: apenas rastros |

## O que é exportado {#what-gets-exported}

Use `ocr.llm.tokens_used` por modelo para consumo, `ocr.review.duration_seconds` para duração e `ocr.llm.requests_total` por status para falhas.

### Métricas {#metrics}

<details>
<summary>Metric · Labels</summary>

| Métrica | Tipo | Unidade | Labels |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | counter | — | — |
| `ocr.comments_generated_total` | counter | — | — |
| `ocr.llm.requests_total` | counter | — | `model`, `status` (`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | counter | — | `model`, `type` (hoje sempre `total`) |
| `ocr.tool.calls_total` | counter | — | `tool.name`, `status` (`ok` / `error`), `task.type` (`review` / `scan` / `analysis`) |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name`, `task.type` (`review` / `scan` / `analysis`) |

</details>

### Spans {#spans}

<details>
<summary>Span · Atributos principais</summary>

| Span | Atributos principais |
| --- | --- |
| `review.run` | `error` (definido quando a execução falhou) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason` (`invalid_utf8` / `too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`), `file.count`, `invalid_utf8.count`, `too_large.count` (limite de tokens), `not_captured.count` (limite de tamanho na captura do workspace), `unchanged.count` |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

</details>

### Eventos {#events}

<details>
<summary>event.*</summary>

| Evento | Significado |
| --- | --- |
| `review.started` | Os diffs foram carregados; já se sabe quantos arquivos serão revisados. |
| `no.files.changed` | O diff resultou em zero arquivos. |
| `review.skipped` | A seleção não deixou nada para revisar. Se houver arquivos ignorados por excesso de tokens e outros por excederem o limite de tamanho do snapshot, `too_large` tem prioridade em `reason`. As contagens são separadas. |
| `grouping.skipped` | O OCR agrupou localmente. `strategy` indica `bundle_all`, `per_file` ou `local` para grupos mistos. Um único arquivo sempre usa `per_file` sem mensagem no terminal. |
| `plan.skipped` | O planejamento foi ativado com `--plan`, mas ignorado para este grupo. |
| `plan.failed` | A fase de planejamento deu erro; o loop principal rodou sem plano. |
| `token.threshold.exceeded` | Tokens do prompt > 80 % de `MAX_TOKENS` (o teto de entrada); o grupo foi pulado. |
| `subtask.error` | Uma subtarefa de grupo deu erro; emitido com status de span `Error`. |

</details>

## Registro de conteúdo {#content-logging}

A telemetria inclui nomes de modelos, caminhos de repositórios e erros, mas não o conteúdo dos prompts ou das respostas. Os arquivos de sessão locais podem conter código-fonte. [Visualizador de sessões](../viewer/)

> O registro HTTP bruto é separado e vem desativado. `OCR_RAW_LOGGING=1` mascara cabeçalhos, mas salva o conteúdo integral das requisições e respostas, inclusive nas tentativas. Restrinja o acesso e remova a variável após a depuração.

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## Solução de problemas {#troubleshooting}

Sem rastros? Confira ativação, protocolo, porta e TLS. Busque `service.name=open-code-review` no coletor. Sem métricas? Confira o pipeline de métricas e `OTEL_METRICS_EXPORTER`.

[Configuração avançada](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
