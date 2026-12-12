---
title: ACP
sidebar:
  order: 6
---

**Recurso experimental:** o adaptador ACP ainda é instável e só é suportado quando compilado localmente a partir do código-fonte. Ao atualizar, atualize o código-fonte e compile de novo.

## Pré-requisitos {#prerequisites}

- Instale a [CLI do OCR](../../installation/), configure o [modelo de revisão](../../configuration/) e verifique a conexão com `ocr llm test`.
- Tenha um checkout do código-fonte com `acp/`, Git e Go 1.26.10+ para compilar o adaptador. Compilar a CLI do OCR a partir do código-fonte exige Go 1.26.10+.
- Use um cliente que suporte ACP v1 via stdio e comandos personalizados para iniciar agentes.

O adaptador e a CLI do OCR são compilados separadamente. As instruções abaixo usam um build local.

## Compile e conecte o seu cliente {#build-and-connect-your-client}

Execute na raiz do repositório:

```bash
make -C acp build
command -v ocr
```

O resultado do build é `dist/ocr-acp`. Coloque o caminho absoluto mostrado por `command -v ocr` em `--ocr-binary`, abaixo.

Adicione a configuração a seguir nas configurações de Agent do cliente. Substitua todos os marcadores `/absolute/path` e os valores do modelo de interpretação pelas suas próprias configurações:

```json
{
  "agent_servers": {
    "OpenCodeReview": {
      "type": "custom",
      "command": "/absolute/path/open-code-review/dist/ocr-acp",
      "args": [
        "--ocr-binary",
        "/absolute/path/ocr"
      ],
      "env": {
        "OCR_ACP_PARSER_PROVIDER": "anthropic",
        "OCR_ACP_PARSER_MODEL": "deepseek-flash",
        "OCR_ACP_PARSER_BASE_URL": "https://your-gateway.example",
        "OCR_ACP_PARSER_API_KEY": "YOUR_PARSER_API_KEY"
      }
    }
  }
}
```

Os nomes dos campos variam conforme o cliente; consulte o guia de configuração de ACP dele.

## Faça uma revisão ou uma varredura {#run-a-review-or-scan}

Envie o seguinte em uma conversa do OpenCodeReview:

| Pedido | Comando |
| --- | --- |
| Revisar alterações staged, unstaged e não rastreadas | `/review` |
| Executar no máximo uma rodada de revisão | `/review --round-effort low` |
| Revisar o último commit em checkout | `/review --commit HEAD` |
| Comparar duas refs existentes | `/review --from main --to HEAD` |
| Varrer um diretório | `/scan --path internal/agent` |
| Varrer vários caminhos | `/scan --path internal/agent,internal/config` |

A revisão exige que o diretório de trabalho seja um repositório Git e resolve os caminhos dos resultados a partir da raiz dele. A varredura usa o diretório de trabalho da sessão como raiz.

`--round-effort low` executa no máximo uma rodada de revisão, `medium` no máximo duas e `high` no máximo três. Uma revisão pode parar antes quando uma rodada não encontra nada novo. Sem a opção, vale o valor configurado no OCR. Menos rodadas podem deixar apontamentos de fora, então escolha o equilíbrio de que você precisa.

Em clientes que suportam sugestões de comandos ACP, digite `/` para ver os comandos e opções disponíveis.

Se o cliente anexar links para arquivos locais, envie-os com `/scan` e omita `--path`. Links de arquivos não podem ser combinados com `/review` nem com um caminho de varredura explícito; links não suportados ou ambíguos são rejeitados, em vez de ampliar o escopo da varredura.

O adaptador aceita apenas as opções documentadas da CLI:

- Revisão: `--commit`, `--from`, `--to`, `--round-effort`, `--no-filter`, `--background`, `--background-file`.
- Varredura: `--path`, `--batch`, `--no-plan`, `--no-dedup`, `--no-summary`, `--background`.

O `/review` não suporta `--staged`. Os comandos da conversa também rejeitam opções de saída, como `--format` e `--audience`, e opções de substituição, como `--repo`, `--model` e `--provider`. Configure o modelo de revisão pelo próprio OCR.

## Ative pedidos em linguagem natural {#enable-natural-language-requests}

O modelo de interpretação converte pedidos em linguagem natural em comandos de revisão ou de varredura, ou pede esclarecimentos quando falta informação. Ele é configurado separadamente do modelo de revisão do OCR; a seleção de modelo do próprio cliente não configura nenhum dos dois.

Adicione estas configurações ao objeto `env` do Agent e substitua os marcadores do modelo e da chave:

```json
{
  "OCR_ACP_PARSER_PROVIDER": "openai",
  "OCR_ACP_PARSER_MODEL": "YOUR_TOOL_CALLING_MODEL",
  "OCR_ACP_PARSER_BASE_URL": "https://your-gateway.example",
  "OCR_ACP_PARSER_API_KEY": "YOUR_PARSER_API_KEY"
}
```

Este exemplo usa um protocolo Chat Completions compatível com a OpenAI. Defina o provedor como `anthropic` para o protocolo Anthropic Messages. Para um gateway compatível, defina `OCR_ACP_PARSER_BASE_URL` como a URL base da API dele.

As regras de caminho da URL base dependem do protocolo:

| Protocolo | Exemplo de `OCR_ACP_PARSER_BASE_URL` | URL real da requisição |
| --- | --- | --- |
| `openai` | `https://gateway.example/v1` | `https://gateway.example/v1/chat/completions` |
| `anthropic` | `https://gateway.example` | `https://gateway.example/v1/messages` |

Você também pode informar uma URL completa terminando em `/chat/completions` ou `/v1/messages`; o adaptador não acrescenta o sufixo de novo. Na Anthropic, uma URL base terminando em `/v1` gera `/v1/v1/messages`; use o caminho exigido pelo gateway.

| Variável de ambiente | Flag de inicialização | Finalidade |
| --- | --- | --- |
| `OCR_ACP_PARSER_PROVIDER` | `--parser-provider` | `openai` ou `anthropic` |
| `OCR_ACP_PARSER_MODEL` | `--parser-model` | Modelo com suporte a chamada de ferramentas |
| `OCR_ACP_PARSER_BASE_URL` | `--parser-base-url` | Substituição opcional da URL base da API |
| `OCR_ACP_PARSER_API_KEY` | Nenhuma | Chave do modelo de interpretação, informada apenas pelo ambiente |

Os protocolos de interpretação suportados são `openai` e `anthropic`; `openai-responses` e `anthropic-bedrock` não são suportados.

As requisições de interpretação para a Anthropic desativam explicitamente o Thinking para que a chamada obrigatória à ferramenta `submit_intent` funcione. Isso não muda as configurações de Thinking do modelo de revisão do OCR.

Depois de configurar o modelo de interpretação, inicie uma nova conversa e experimente:

```text
Review the changes in my current workspace.
Review the latest checked-out commit.
Scan internal/agent for potential issues.
```

Quando um pedido é ambíguo, responda ao esclarecimento antes da execução. O modelo é instruído a perguntar e explicar no seu idioma; as mensagens fixas de validação e os rótulos do relatório continuam em inglês. Os slash commands continuam funcionando quando o modelo de interpretação não está disponível. Uma configuração incompleta do modelo de interpretação gera um erro claro na inicialização.

A frase "latest checked-out commit" corresponde a `/review --commit HEAD`. Uma sessão mantém um pedido de esclarecimento pendente. Campos conhecidos e compatíveis podem se acumular ao longo dos esclarecimentos, e um novo valor explícito substitui o anterior; campos de outro tipo de revisão não são misturados. A conclusão ou o cancelamento limpa o estado, que não é restaurado entre sessões.

## Leia os resultados e cancele tarefas {#read-results-and-cancel-work}

O progresso usa os logs existentes da CLI do OCR e o JSON final. Ele mostra a atividade mais recente relatada e o tempo total decorrido, sem deduzir etapas de grupos de arquivos, duração das etapas nem tempo de espera do modelo.

Uma única entrada **OCR review** ou **OCR scan** mostra o progresso e o tempo de execução medido localmente. Expanda-a para ver **Command:**, o diretório de trabalho e logs em texto simples com tamanho limitado. Os diagnósticos ficam nos detalhes e não substituem o título do progresso; comandos e logs não se repetem no corpo da conversa. O cliente controla se a entrada começa expandida.

O relatório final mostra primeiro o status de conclusão, a quantidade de arquivos e de apontamentos e a distribuição por severidade. Cada apontamento tem um título numerado com a severidade e a localização no arquivo, seguido da categoria, da explicação e de um bloco de código marcado com a linguagem. As correções sugeridas são claramente marcadas como não aplicadas. Cada apontamento aparece uma única vez. Localizações válidas viram links para os arquivos; arquivos ausentes, números de linha inválidos e caminhos fora da raiz de trabalho ficam como texto simples. A renderização exata e o comportamento do clique dependem da versão do cliente.

Os detalhes de falhas parciais e os avisos de limite de orçamento são mantidos. O rodapé do relatório mostra os tokens acumulados disponíveis e o tempo de execução informado pelo OCR. Os detalhes da execução também mostram, quando disponíveis, a quantidade de chamadas de ferramentas do OCR e os tokens de entrada, de saída e em cache. Dados ausentes são omitidos. O cronômetro ao vivo mede a execução local e pode diferir do tempo informado pelo OCR; os totais de tokens incluem todas as requisições ao modelo, e não apenas os tokens de resposta gerados.

Use o controle de cancelamento do cliente para interromper um pedido. O adaptador cancela a tarefa e espera os processos gerenciados terminarem a limpeza. Para limitar o turno inteiro, incluindo a interpretação, adicione `"--turn-timeout", "10m"` ao array `args` do Agent. O padrão é `0` (sem limite para o turno inteiro); as requisições de interpretação têm o próprio padrão de 15 segundos. Depois de um tempo esgotado, o adaptador pede que você tente de novo.

## Solução de problemas {#troubleshooting}

| Sintoma | O que verificar |
| --- | --- |
| O Agent não inicia | Verifique os dois caminhos de executáveis e as permissões. Execute `ocr llm test` para a configuração do OCR; remova configurações incompletas do modelo de interpretação ou informe todos os valores obrigatórios. |
| Slash commands funcionam, mas linguagem natural não | Configure as variáveis de ambiente `OCR_ACP_PARSER_*`, que são separadas, e confira o provedor, o modelo, a chave e a URL do gateway. |
| A interpretação de linguagem natural esgota o tempo | A interpretação tem um limite padrão próprio de 15 segundos e o OCR ainda não começou. Use a fase da requisição no diagnóstico, o status HTTP e a resposta do provedor para encontrar a causa; aumentar `--turn-timeout` não estende o limite da interpretação. Tente de novo ou use `/review` e `/scan` para dispensar a interpretação. |
| A revisão falha ou retorna resultados parciais | Expanda os detalhes do review/scan do OCR para ver os diagnósticos e leia a mensagem final de falha. Confira a configuração do modelo do OCR e a disponibilidade do provedor. |
| Uma tarefa demora demais | Cancele-a, inspecione os detalhes do progresso ou defina um tempo limite para o turno inteiro. Na revisão, `--round-effort low` reduz o número de rodadas. |
| Depois de recompilar, o comportamento antigo continua | Confira o caminho do binário configurado e inicie uma nova conversa do OpenCodeReview. Reinicie o Agent ou o cliente se ele reutilizar um processo antigo. |

Em erros de conexão, inspecione os logs de ACP do cliente e os diagnósticos do adaptador no stderr. Remova chaves e código-fonte privado antes de compartilhar logs.

## Atualização e limites do suporte {#upgrade-and-support-boundaries}

Depois de atualizar o código-fonte, execute `make -C acp build` de novo e inicie uma nova conversa do OpenCodeReview. Processos em execução e mensagens antigas não carregam a atualização. A restauração de sessões não é suportada; uma nova conversa não mantém um pedido de esclarecimento anterior.

Hoje o adaptador usa transporte stdio local. HTTP, várias raízes de workspace, edições automáticas de arquivos e pedidos com imagem ou áudio não são suportados. Outros clientes ACP exigem verificações de compatibilidade próprias; passar nos testes de protocolo não garante o comportamento da interface de todos os clientes.

## Veja também {#see-also}

- [Configuração](../../configuration/): o modelo de revisão e as configurações de provedor do OCR.
- [Referência da CLI](../../cli-reference/): detalhes das opções de revisão e de varredura.
- [Introdução ao ACP](https://agentclientprotocol.com/get-started/introduction): a introdução oficial ao Agent Client Protocol.
