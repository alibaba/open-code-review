---
title: Instalação
---

Git 2.41+ · macOS / Linux / Windows

## NPM (recomendado) {#npm-recommended}

```bash
npm install -g @alibaba-group/open-code-review
```

Para fixar uma versão específica:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew (macOS / Linux) {#homebrew-macos-linux}

```bash
brew install open-code-review
```

## Script de instalação (curl | sh) {#install-script-curl-sh}

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

No Windows (PowerShell 5.1+), use o instalador em PowerShell:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

Ele respeita as mesmas variáveis `OCR_INSTALL_DIR`, `OCR_VERSION` e
`OCR_GITHUB_MIRROR` (definidas via `$env:OCR_INSTALL_DIR` /
`$env:OCR_VERSION` / `$env:OCR_GITHUB_MIRROR`). O local de instalação
padrão é `%LOCALAPPDATA%\Programs\ocr`.

<details>
<summary>Usando um espelho do GitHub</summary>

| Variável | Padrão | Finalidade |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | Onde colocar o binário `ocr`. |
| `OCR_VERSION` | release mais recente | Fixa uma tag de release específica (por exemplo, `v1.2.3`). |
| `OCR_GITHUB_MIRROR` | *(não definida)* | Baixa o binário do release e o checksum dele por um domínio espelho do GitHub (por exemplo, `gh-proxy.com`). |

Em regiões onde o acesso ao GitHub é lento, defina `OCR_GITHUB_MIRROR`
com o domínio de um espelho para baixar por ele o binário do release e o checksum:

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

O valor deve ser apenas o nome de domínio, sem o esquema `https://` e sem barra
no final (`gh-proxy.com`, e não `https://gh-proxy.com/`). Ele é usado como espelho de
*prefixo de caminho*: o binário é baixado de
`https://<mirror>/github.com/alibaba/open-code-review/releases/download/<version>/…`.
Espelhos que substituem o domínio (por exemplo, um que troca `github.com` por
`hub.example.org`) não seguem esse formato; use um espelho de prefixo de caminho.

O espelho cobre tanto o binário do release quanto o checksum `sha256sum.txt`.
A resolução da versão (quando `OCR_VERSION` não está definida) continua chamando a API do GitHub
diretamente, e não o espelho. Para pular a resolução de versão, fixe uma versão:

```bash
export OCR_VERSION='v1.2.3'
```

> **Nota de segurança:** o espelho é um serviço de terceiros, então, quando
> `OCR_GITHUB_MIRROR` está definida, tanto o binário quanto o `sha256sum.txt` são
> baixados dele. Um espelho malicioso pode, portanto, entregar um binário adulterado
> junto com um checksum correspondente; a garantia de integridade não
> vale no modo espelho. Confira o arquivo baixado com o `sha256sum.txt`
> original na
> [página de releases](https://github.com/alibaba/open-code-review/releases)
> se não puder confiar no espelho.

</details>

## Binário do GitHub Release {#github-release-binary}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — Baixe o binário para o sistema e a CPU e o `sha256sum.txt`. Confira a soma com o nome original e renomeie para `ocr` (`ocr.exe` no Windows). No macOS e Linux, dê permissão de execução e coloque no `PATH`.

## Verificando a instalação {#verifying-the-install}

```bash
ocr version
ocr review --help
```

[Ativar o autocompletar do shell (opcional)](../cli-reference/#ocr-completion)

## Compilar a partir do código-fonte {#build-from-source}

[Guia de contribuição](../contributing/)

## Atualização {#updating}

Quando instalado via NPM, o `ocr` se mantém atualizado automaticamente por
padrão (o binário estático fica fora desse mecanismo). A cada execução do `ocr`,
o wrapper verifica silenciosamente, em segundo plano, a versão mais recente no registro
e atualiza automaticamente quando encontra uma atualização, sem
afetar a revisão em andamento. Há um intervalo mínimo de 18 minutos entre as verificações,
ajustável com `OCR_UPDATE_INTERVAL` (em minutos).

Para desativar as atualizações automáticas, defina `OCR_NO_UPDATE` com qualquer valor não vazio:

```bash
export OCR_NO_UPDATE=1
```

Isso desativa as verificações em segundo plano e as atualizações automáticas. Um aviso de atualização já armazenado em cache ainda pode aparecer.

```bash
brew upgrade open-code-review
```

## Desinstalação {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[Início rápido](../quickstart/) · [Configuração do modelo](../configuration/) · [Configuração avançada](../advanced-configuration/) · [FAQ](../faq/)
