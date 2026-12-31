---
title: Arquitetura
---

O `ocr review` fixa as versões comparadas antes de chamar o modelo. Arquivos relacionados podem compartilhar uma conversa, mas cada arquivo pertence a um único grupo. Use `ocr review --preview` para conferir o escopo sem chamar o modelo.

## Fluxo de revisão {#review-pipeline}

```mermaid
---
config:
  flowchart:
    rankSpacing: 24
    padding: 8
---
flowchart TD
    A["Git diff"] --> B["Filtros e regras"]
    B --> C["Grupos paralelos"]
    C -.-> P["Plan"] --> M["Main"]
    C --> M
    M <--> T["Ferramentas"]
    M --> D["Validar achados"]
    D --> E["Text / JSON / SARIF"]
```

## Entradas e seleção de arquivos {#review-inputs}

| Entrada da revisão | Lado novo | Lado antigo |
| --- | --- | --- |
| `--from BASE --to HEAD` | Commit head congelado | Merge-base dos extremos congelados, e não a ponta da branch de destino |
| `--commit COMMIT` | Commit congelado | Primeiro pai, inclusive em merge commits |
| Commit raiz | Commit congelado | Árvore vazia |
| Revisão do workspace | Snapshot do workspace | HEAD congelado na inicialização, e não o pai dele |
| Workspace antes do primeiro commit | Snapshot do workspace | Árvore vazia |

Na revisão do workspace, o lado antigo fica fixo no HEAD inicial (ou na árvore vazia antes do primeiro commit). O lado novo é capturado uma única vez e inclui arquivos não rastreados que o Git não ignora. Edições posteriores não alteram o patch, o código lido pelas ferramentas nem as linhas indicadas nos comentários. Não é preciso bloquear nem monitorar arquivos. Se a captura falhar, a revisão é interrompida. Ferramentas MCP externas não são iniciadas porque suas leituras não podem ser limitadas ao snapshot. Um clone raso com HEAD legível é suficiente: o pai do HEAD não é necessário.

**A ordem importa.** `include` pode substituir filtros padrão de caminho e extensão, mas não as exclusões de binários, caminhos protegidos, regras explícitas de `exclude` ou diretórios já ignorados ao obter o diff. Arquivos removidos e patches acima do limite não são alvos da revisão. Veja [Regras de revisão](../review-rules/).

Após a filtragem, `selectFiles` marca um diff do Git sem hunks como `unchanged`. O arquivo permanece na lista de alterações do prompt para dar contexto. O OCR registra o arquivo como excluído da revisão e pula a estimativa de custo e a revisão desse arquivo.

## Agrupamento e concorrência {#grouping}

Revisar uma API junto com o código que a chama pode revelar uma incompatibilidade invisível em cada diff isolado. Incluir todas as chamadas, porém, pode tirar espaço do código relevante. O OCR considera caminhos, pares de código e teste e referências no diff.

Por padrão, o OCR agrupa dois ou três arquivos localmente. Se a soma das adições e exclusões for inferior a 200 linhas, normalmente os revisa juntos. A partir de 200 linhas, mantém juntos os arquivos fortemente relacionados e revisa os demais separadamente. Se houver quatro ou mais arquivos e o agrupamento for ambíguo, `GROUPING_TASK` pode enviar uma solicitação com a lista numerada completa e pistas opcionais sobre as alterações, sem os patches.

O planejador local toma a decisão final mesmo se a solicitação ao modelo falhar. Ele verifica o limite de 10 arquivos por grupo e o orçamento do prompt. `--concurrency` limita o número de grupos ativos (padrão: 8), cada um com sua conversa.

Um único grupo é responsável pela revisão de cada arquivo. Com base nas relações que detecta localmente entre grupos, o OCR pode incluir até dois arquivos de outros grupos como contexto somente leitura. Esse bloco tem um limite de 800 tokens e não pode exceder 10% do orçamento do prompt. Se um patch for grande demais, o OCR inclui apenas o caminho, não um trecho do diff. Quando falta espaço, as fases de planejamento e revisão principal descartam esse bloco antes de remover as orientações do plano ou pular a revisão. Tanto o envio de comentários por `code_comment` quanto a realocação entre arquivos se limitam aos arquivos sob responsabilidade do grupo.

## Ciclo do agente {#agent-loop}

1. **Plan** — Desativado por padrão. Com `--plan`, o tamanho da mudança pode levar a uma solicitação de checklist por grupo. O modelo vê as descrições das ferramentas, mas não pode chamá-las. Uma falha não impede a revisão.
2. **Main** — O modelo coleta evidências com as [ferramentas integradas](../tools/), relata achados com `code_comment` e encerra a rodada com `task_done`.
3. **`--effort`** — `low`, `medium` (padrão) e `high` permitem até 1, 2 e 3 rodadas. As próximas recebem os achados confirmados sem o plano inicial. Sem novos achados, a revisão do grupo termina.

`--max-tools` limita os turnos com ferramentas **dentro da rodada**. Cancelamento, três turnos consecutivos sem resultados válidos ou o fim do orçamento podem interromper o ciclo. Se o relatório estiver vazio, confira os avisos.

## Contexto e orçamento de tokens {#token-budgets}

O OCR preserva as instruções iniciais, resume as mensagens antigas e mantém o máximo de turnos recentes completos com os resultados das ferramentas. Os limites usam uma estimativa local, não a contagem exata do provedor.

| Limite | Efeito |
|---|---|
| `--max-tokens` | Limite de entrada por tarefa. A saída tem limite próprio (`MAX_COMPLETION_TOKENS`). |
| > 60% | Iniciar compressão em segundo plano. |
| ≥ 80% | Comprimir de forma síncrona. Parar o ciclo se o resultado ainda atingir 80%. |
| `--max-tokens-budget` | Limite flexível de entrada e saída na revisão. `0` remove esse limite, mas não a compressão. |

## Achados e saída {#findings}

Enquanto o agente continua, os processos em segundo plano localizam `existing_code` no diff. Se não conseguirem, o OCR pode pedir ao modelo que localize o trecho. A linha `0` indica posição não confirmada. Depois, um filtro confronta os achados com o diff e remove os comprovadamente incorretos.

`--format` seleciona texto, JSON ou SARIF. Com `--analysis`, uma tarefa paralela analisa o comportamento e o impacto (somente texto ou JSON). Confira o status separadamente. Inspecione a sessão JSONL em [Visualizador de sessões](../viewer/) ou acompanhe as etapas com [Telemetria](../telemetry/).

<details>
<summary>Quando posso retomar uma revisão? (<code>--resume</code>)</summary>

O OCR reaproveita os resultados dos arquivos já revisados e revisa os demais. Para retomar, as alterações selecionadas devem ser as mesmas e o OCR precisa confirmar estas condições:

- **Espaço de trabalho:** o `HEAD` e a entrada da revisão correspondem à sessão salva.
- **Commit ou intervalo:** as duas pontas da comparação apontam para as mesmas revisões da sessão salva. Patches idênticos não bastam.

Se não for possível verificar as entradas, inicie uma nova revisão.

</details>

## Módulos principais {#modules}

| Código | Responsabilidade |
|---|---|
| [`cmd/opencodereview`](https://github.com/alibaba/open-code-review/tree/main/cmd/opencodereview) | CLI e saída |
| [`internal/diff`](https://github.com/alibaba/open-code-review/tree/main/internal/diff) | Comparações Git |
| [`internal/agent`](https://github.com/alibaba/open-code-review/tree/main/internal/agent) | Seleção, agrupamento e distribuição |
| [`internal/config/template`](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) | Prompts e limites das tarefas |
| [`internal/config/rules`](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules) | [Regras de revisão](../review-rules/) |
| [`internal/llmloop`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop) | Ciclo de ferramentas e compressão |
| [`internal/tool`](https://github.com/alibaba/open-code-review/tree/main/internal/tool) | [Ferramentas integradas](../tools/) |
| [`internal/session`](https://github.com/alibaba/open-code-review/tree/main/internal/session) | Armazenamento de sessões e pontos de retomada |

[Contribuir](../contributing/) · [Referência da CLI](../cli-reference/)
