---
title: Telemetria
sidebar:
  order: 11
---

O OCR tem suporte completo ao **OpenTelemetry**. Cada execução de revisão
produz spans, métricas e eventos estruturados. Ligados a um coletor,
esses dados bastam para responder a "em que o agente gastou tempo?",
"quanto custa cada modelo?" e "por que esta execução falhou?".

## Visão geral {#overview}

A telemetria fica **desativada por padrão**. Depois de ativada, o OCR exporta:

- **Spans**: três spans de pipeline (`review.run`, `diff.parse`,
  `subtask.execute.group.<group-key>`), spans de requisições ao LLM (`llm.request`),
  spans de execução de ferramentas (`tool.execute.<tool-name>`) e spans curtos
  `event.*` nos pontos de decisão.
- **Métricas**: contagens e histogramas agregados de duração da revisão,
  arquivos revisados, comentários gerados, requisições / tokens / latência do LLM
  e chamadas / latência de ferramentas.
- **Eventos**: eventos pontuais dentro dos spans, como `plan.skipped`,
  `token.threshold.exceeded`, `review.started`.

Dois exportadores são suportados:

| Exportador | Quando usar |
|---|---|
| `console` | Uso pessoal / depuração. Mostra os spans formatados no stdout. |
| `otlp` | Integração com sistemas. Envia para qualquer coletor compatível com OTLP (Jaeger, Tempo, OTel Collector, Datadog Agent, …). |

## Ativando a telemetria {#enabling-telemetry}

Assim como o endpoint do LLM, a telemetria é configurada pela configuração
persistente ou por variáveis de ambiente; em caso de conflito, o ambiente vence.

### Pelo arquivo de configuração {#config-file-approach}

```bash
ocr config set telemetry.enabled        true
ocr config set telemetry.exporter       otlp
ocr config set telemetry.otlp_endpoint  localhost:4317
ocr config set telemetry.content_logging false
```

O resultado em `~/.opencodereview/config.json`:

```json
{
  "telemetry": {
    "enabled": true,
    "exporter": "otlp",
    "otlp_endpoint": "localhost:4317",
    "content_logging": false
  }
}
```

### Por variáveis de ambiente {#environment-variable-approach}

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317   # implies exporter=otlp
export OTEL_EXPORTER_OTLP_PROTOCOL=grpc             # default; http/protobuf and http/json
                                                    # are also supported
export OTEL_SERVICE_NAME=open-code-review-prod      # optional; default: open-code-review
export OCR_CONTENT_LOGGING=0                        # reserved / currently a no-op (see Content logging)
```

Definir `OTEL_EXPORTER_OTLP_ENDPOINT` também força `exporter=otlp`,
o que é útil para execuções pontuais como `OTEL_EXPORTER_OTLP_ENDPOINT=… ocr review`.

### Formato do endpoint {#endpoint-format}

O endpoint pode ser um `host:port` simples ou incluir um esquema. Com esquema, ele
define a segurança do transporte: `http://` é texto puro e `https://` usa
TLS. Um `host:port` simples usa TLS.

Observe que a porta padrão muda conforme o protocolo: `4317` para gRPC e `4318` para
HTTP:

```bash
# gRPC (default)
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317

# HTTP
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
```

Nos protocolos HTTP, o endpoint é uma **URL base**, e o caminho de cada sinal
é acrescentado a ela; assim, `http://localhost:4318` envia os traces para
`http://localhost:4318/v1/traces`. Um caminho base é preservado, que é o que
exigem os backends servidos sob um prefixo:

```bash
# traces go to http://collector:3000/api/public/otel/v1/traces
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:3000/api/public/otel
```

O gRPC não tem caminho de URL, então isso vale apenas para os protocolos HTTP.

## O que é exportado {#what-gets-exported}

### Spans {#spans}

Um exemplo de árvore de spans de uma revisão:

```
review.run
├── diff.parse
├── event.review.started                   (decision-point event)
├── event.grouping.skipped                 (when the change set is below the grouping thresholds)
├── subtask.execute.group.<group-key1>
│   ├── event.plan.skipped                 (when changes are below both thresholds)
│   ├── event.plan.failed                  (when plan phase errored)
│   ├── event.token.threshold.exceeded     (when prompt > 80% of max_tokens)
│   ├── main.loop                          (one span per review round)
│   │   ├── llm.request
│   │   └── tool.execute.<tool-name>
│   └── event.subtask.error                (when the subtask errored)
├── subtask.execute.group.<group-key2>
└── …
```

Um span `subtask.execute.group.*` é emitido por **grupo** revisado, e não
por arquivo: os arquivos são agrupados semanticamente antes da revisão. A chave do grupo é
a lista de caminhos dos arquivos do grupo, ordenada e unida por vírgula (um único caminho quando o
grupo tem um só arquivo).

O loop principal da revisão registra as requisições ao LLM e as execuções de ferramentas como
spans `llm.request` e `tool.execute.<tool-name>`, respectivamente. As
contagens agregadas e a latência deles também são registradas como métricas (veja abaixo).
Os eventos de pontos de decisão são emitidos como spans curtos `event.<name>` ligados
ao contexto atual.

Cada span carrega atributos úteis:

| Span | Atributos principais |
|---|---|
| `review.run` | `error` (definido quando a execução falhou) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason` (`too_large` / `snapshot_size_limit` / `deleted` / `no_supported_files`), `file.count`, `too_large.count` (limite de tokens), `not_captured.count` (limite de tamanho na captura do workspace) |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

### Métricas {#metrics}

O OCR registra métricas numéricas pelo meter do OTel: contagens e histogramas
que o coletor agrega depois:

| Métrica | Tipo | Unidade | Labels |
|---|---|---|---|
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | counter | — | — |
| `ocr.comments_generated_total` | counter | — | — |
| `ocr.llm.requests_total` | counter | — | `model`, `status` (`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | counter | — | `model`, `type` (hoje sempre `total`) |
| `ocr.tool.calls_total` | counter | — | `tool.name`, `status` (`ok` / `error`) |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name` |

### Eventos {#events}

Os eventos são emitidos como spans curtos `event.<name>` nos pontos de decisão.
A lista completa:

| Evento | Significado |
|---|---|
| `review.started` | Os diffs foram carregados; já se sabe quantos arquivos serão revisados. |
| `no.files.changed` | O diff resultou em zero arquivos. |
| `review.skipped` | A seleção não deixou nada para revisar. Se houver arquivos ignorados por excesso de tokens e outros por excederem o limite de tamanho do snapshot, `too_large` tem prioridade em `reason`. As contagens são separadas. |
| `grouping.skipped` | O conjunto de alterações tinha menos de `GROUPING_MIN_FILES` arquivos, então a chamada de agrupamento foi pulada. `strategy` é `bundle_all` (volume de alterações abaixo de `GROUPING_BUNDLE_LINE_THRESHOLD`, todos os arquivos em um grupo) ou `per_file` (igual ou acima dele, um grupo por arquivo). Um conjunto de alterações com um único arquivo é sempre `per_file` (não há o que dividir, sejam quais forem os limites) e aparece só aqui, sem linha no terminal. |
| `plan.skipped` | Um grupo ficou abaixo dos dois limites de planejamento: o maior arquivo dele alterou menos de `PLAN_MODE_LINE_THRESHOLD` linhas e (em grupos com 2+ arquivos) o total ficou abaixo de `PLAN_MODE_GROUP_LINE_THRESHOLD`. |
| `plan.failed` | A fase de planejamento deu erro; o loop principal rodou sem plano. |
| `token.threshold.exceeded` | Tokens do prompt > 80 % de `MAX_TOKENS` (o teto de entrada); o grupo foi pulado. |
| `subtask.error` | Uma subtarefa de grupo deu erro; emitido com status de span `Error`. |

Use-os para disparar alertas sobre queda na qualidade das revisões muito antes que um usuário
perceba.

## Registro de conteúdo {#content-logging}

A telemetria exporta a **forma** do tráfego com o LLM (contagens, durações,
status), mas **nunca** os prompts ou respostas em si. O OCR não
tenta anexar o conteúdo das mensagens do LLM a spans ou eventos: os dados
que saem do processo são o esquema de métricas / eventos documentado acima
e nada mais.

A chave de configuração `content_logging` (e a substituição pela variável `OCR_CONTENT_LOGGING=1`)
passa pela camada de configuração, mas hoje **não**
controla nenhum trecho de código que emita conteúdo de prompts. Considere a flag
reservada.

Se você precisar inspecionar o que foi enviado ao LLM ou retornado por ele, use
as transcrições JSONL locais que o [Visualizador de sessões](../viewer/)
lê. Elas ficam inteiramente em disco, em `~/.opencodereview/`, e
nunca são enviadas ao coletor.

Para uma depuração mais profunda, defina `OCR_RAW_LOGGING=1` para capturar um registro JSONL por
tentativa HTTP ao LLM, incluindo as novas tentativas do SDK, em `raw/<encoded-repo>/<session-id>.jsonl`
dentro do diretório de armazenamento do OCR (padrão `~/.opencodereview`). Um coletor que observa
`raw/*/*.jsonl` também recebe as tentativas da Analysis de `ocr review --analysis`.
Filtre `task_type` por `analysis_task` ou `main_task` para as requisições principais da Analysis ou da Review,
respectivamente. As duas usam `memory_compression_task` para a compressão de contexto.
Para encontrar as requisições da verificação global, filtre o JSONL bruto por
`task_type` igual a `verify_task`. O campo `file_path` vale `__verify__`, não o caminho de um arquivo.

A captura bruta fica desativada por padrão. Com streaming ativado, a
captura lê o corpo inteiro da resposta antes de repassá-lo ao
restante do processamento. A captura oculta os cabeçalhos, mas registra
os corpos da requisição e da resposta como estão.

## Receitas {#recipes}

### Exportador console para depuração local {#console-exporter-for-local-debugging}

```bash
ocr config set telemetry.enabled true
ocr config set telemetry.exporter console
ocr review --commit HEAD
```

Os spans aparecem no stdout em formato legível. Passe por `less` para
ler uma execução longa.

### OTel Collector com Tempo + Prometheus {#otel-collector-with-tempo-prometheus}

```yaml
# otel-collector-config.yaml
receivers:
  otlp:
    protocols: { grpc: { endpoint: 0.0.0.0:4317 } }

exporters:
  otlp/tempo:
    endpoint: tempo:4317
    tls: { insecure: true }
  prometheus:
    endpoint: 0.0.0.0:9464

service:
  pipelines:
    traces:  { receivers: [otlp], exporters: [otlp/tempo] }
    metrics: { receivers: [otlp], exporters: [prometheus] }
```

Depois, no seu shell:

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317
ocr review --from main --to feature/branch
```

Abra o Tempo → pesquise por `service.name=open-code-review` → clique em qualquer
trace para ver a árvore de spans completa.

### Datadog {#datadog}

O receptor OTLP do Datadog Agent usa OTLP/gRPC por padrão:

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317
export OTEL_SERVICE_NAME=open-code-review
```

Os spans aparecem no APM com o nome do serviço; as métricas do LLM aparecem
em Metrics com as labels acima.

### Execução no CI, resultados no seu dashboard {#ci-run-results-in-your-dashboard}

Injete as variáveis de ambiente na etapa do pipeline:

```yaml
- name: Code review
  env:
    OCR_LLM_URL: ${{ secrets.OCR_LLM_URL }}
    OCR_LLM_TOKEN: ${{ secrets.OCR_LLM_TOKEN }}
    OCR_LLM_MODEL: claude-opus-4-6
    OCR_ENABLE_TELEMETRY: "1"
    OTEL_EXPORTER_OTLP_ENDPOINT: ${{ vars.OTEL_COLLECTOR_URL }}
    OTEL_SERVICE_NAME: open-code-review-ci
  run: ocr review --from origin/main --to HEAD --audience agent
```

O `OTEL_SERVICE_NAME` separa os traces do CI das execuções de desenvolvimento feitas por pessoas.

## Prioridade de resolução {#resolution-priority}

Quando o OCR monta a configuração final de telemetria:

1. Padrões (`enabled=false`, `exporter=console`, sem endpoint).
2. Chaves `telemetry.*` de `~/.opencodereview/config.json`.
3. Variáveis de ambiente (prioridade mais alta, **substituem** o arquivo).

Assim, você pode deixar `telemetry.enabled=false` na configuração e ativá-la
por execução com `OCR_ENABLE_TELEMETRY=1`.

## Amostragem e sobrecarga {#sampling-and-overhead}

O OCR exporta **tudo**. Não há configuração de amostragem; a amostragem do OTel
é responsabilidade do seu coletor. Em uma execução de revisão típica,
isso significa:

- 1 span `review.run` + 1 span `diff.parse` + 1
  span `subtask.execute.group.<group-key>` por grupo revisado (mais os filhos
  `plan.execute` (quando há planejamento) e `main.loop`) + 1
  span curto `event.*` por evento de ponto de decisão, além dos spans
  `llm.request` e `tool.execute.<tool-name>`.
- O total de spans depende dos grupos revisados, das rodadas de revisão,
  das requisições ao LLM e das execuções de ferramentas, e não apenas da quantidade de arquivos.

A exportação é **em lotes e assíncrona**: a telemetria não bloqueia
o loop de revisão. Se o coletor estiver inacessível, o OCR registra um aviso
e continua; a revisão ainda produz a saída normal.

## Solução de problemas {#troubleshooting}

| Sintoma | Causa provável |
|---|---|
| Nada é exportado | `OCR_ENABLE_TELEMETRY` / `telemetry.enabled` não está definida. O padrão é **desativado**. |
| O OTLP funciona localmente, mas falha em produção | Confira se o protocolo corresponde ao do coletor. O padrão é gRPC, e muitos backends gerenciados aceitam OTLP apenas via HTTP; defina `OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf` e use a porta HTTP (`4318`, e não `4317`). |
| Nada chega e não há erro | O exportador é criado sob demanda, então um endpoint errado falha silenciosamente no momento da exportação, e não na inicialização. Confira no log de acesso do coletor qual caminho está sendo requisitado: nos protocolos HTTP, o endpoint é uma URL base e o caminho do sinal é acrescentado, então `http://host:4318` envia para `http://host:4318/v1/traces`. |
| Aparecem spans, mas não métricas | Alguns coletores só ativam o pipeline de traces por padrão; adicione um pipeline `metrics` na configuração. |
| Os prompts não aparecem nos spans | O OCR nunca anexa conteúdo de prompts à telemetria; veja [Registro de conteúdo](#content-logging). Inspecione as transcrições pelo [Visualizador de sessões](../viewer/). |

## Veja também {#see-also}

- [Configuração](../configuration/): a referência completa das chaves do
  namespace `telemetry.*`.
- [Arquitetura](../architecture/): o que cada span de fato
  mede.
- [Documentação do OpenTelemetry](https://opentelemetry.io/docs/): configuração do coletor
  e exportadores.
