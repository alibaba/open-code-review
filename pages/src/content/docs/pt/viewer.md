---
title: Visualizador de sessões
---

```bash
ocr viewer
```

Se o navegador não abrir, visite a URL exibida (`http://localhost:5483` por padrão). Escolha o repositório e o ID da sessão. Confira a branch, os arquivos e o uso de tokens. Pare com `Ctrl+C`.

## Comentários da revisão {#review-comments}

![Comentários da revisão](/images/viewer-finding.png)

Abaixo das faixas de tarefas, a página da sessão lista todos os apontamentos que a revisão
produziu como **cards de comentário**, agrupados por arquivo, mostrando o texto do
comentário, o código existente/sugerido quando houver e selos de severidade/categoria.
Os chips da barra de filtros restringem a lista por severidade ou categoria.
Cabem vinte comentários por página; o paginador fica oculto quando há
só uma. Mudar um filtro de severidade ou de categoria volta para a página 1;
marcar um apontamento, alternar **Hide marked** ou limpar as marcações mantém
a página atual quando ela ainda existe.

### Marcando os apontamentos enquanto você os corrige {#marking-findings-as-you-fix-them}

Cada card tem três botões, **Fixed** / **Ignored** /
**Clear**, que definem uma marcação por comentário:

- As marcações são mutuamente exclusivas: definir uma substitui a outra, e
  **Clear** a remove. O estado atual aparece como um chip colorido no
  card.
- **Hide marked** (ativado por padrão e lembrado por navegador) tira do caminho os
  cards marcados enquanto você trabalha no que falta. A barra de ferramentas
  conta quantos estão marcados e ocultos; desative a opção quando quiser
  para ver tudo de novo.
- **Clear all marks** zera a sessão inteira de uma vez.

As marcações são estado do visualizador, e não dados da revisão. O visualizador não expõe
API de escrita para dados da revisão nem modifica o JSONL da sessão, mas abrir a lista de
sessões de um repositório pode gravar um cache derivado:

- Elas ficam no `localStorage` do seu navegador, restritas à página da sessão. O visualizador
  não modifica o JSONL da sessão.
- Abrir a lista de sessões de um repositório pode gravar `.ocr-viewer-v1.cache` e seu arquivo
  de bloqueio `.guard` no diretório de sessões desse repositório. Só journals estáveis,
  encerrados e com pelo menos 64 KiB são elegíveis; um diretório somente leitura continua
  funcionando.
- A invalidação do cache é feita em regime de melhor esforço. Para reconstruir uma lista
  desatualizada, remova apenas `.ocr-viewer-v1.cache` e reabra a lista. Não remova o arquivo
  `.guard`, o JSONL da sessão nem o cache separado da CLI `.ocr-list-v1.cache`.
- As marcações pertencem a uma sessão **e a um navegador**: outro navegador ou
  máquina vê a sessão sem marcações, e limpar o armazenamento do navegador
  para o site recomeça do zero.
- Rodar de novo a revisão da mesma alteração gera uma nova sessão, que
  começa sem marcações.

## Compare duas revisões {#compare}

Selecione **Check** ao lado de uma sessão para compará-la à execução anterior. Compare o mesmo escopo. Sem registro de cobertura na segunda execução, achados que não foram revistos podem aparecer como resolvidos.

| Grupo | Significado |
|---|---|
| New | Só a execução mais recente o relatou. |
| Persisting | As duas execuções o relataram. |
| Resolved | Só a execução anterior o relatou, e a execução mais recente revisou aquele arquivo. |
| Not reviewed | Só a execução anterior o relatou, e a execução mais recente nunca olhou aquele arquivo. Ninguém o verificou de novo, então ele não está resolvido. |

## Privacidade {#privacy}

As sessões locais podem conter código, prompts e respostas. Restrinja o acesso ao diretório e mantenha o servidor em localhost se não quiser compartilhar o histórico.

## Abrindo o navegador {#opening-the-browser}

```bash
ocr viewer --open=never
```

`--open=auto` · `--open=always` · `--open=never`

> **Proteção contra DNS rebinding.** O visualizador confere o cabeçalho `Host`
> com uma lista de permissões de loopback (`localhost`, `127.0.0.1`, `::1`). Um
> host de bind concreto (por exemplo, `--addr 192.168.1.10:5483`) é adicionado
> automaticamente, mas binds **curinga** (`:3000`, `0.0.0.0`, `::`) não
> são; acessar a interface por um IP ou hostname da rede local retorna, então,
> `forbidden host`. Para expor um bind curinga, defina
> `OCR_VIEWER_ALLOWED_HOSTS` com uma lista separada por vírgulas de hostnames
> permitidos (por exemplo, `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

[Configuração avançada](../advanced-configuration/) · [Referência da CLI](../cli-reference/)
