---
title: Instalação
sidebar:
  order: 4
---

Há cinco formas suportadas de instalar a CLI `ocr`.

## NPM (recomendado) {#npm-recommended}

#### Instalar {#install}

```bash
npm install -g @alibaba-group/open-code-review
```

Para fixar uma versão específica:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

#### Atualização {#updating}

Quando instalado via NPM, o `ocr` se mantém atualizado automaticamente por
padrão (o binário estático fica fora desse mecanismo). A cada execução do `ocr`,
o wrapper verifica silenciosamente, em segundo plano, a versão mais recente no registro
e atualiza automaticamente quando encontra uma atualização, sem
afetar a revisão em andamento. Há um intervalo mínimo de 18 minutos entre as verificações,
ajustável com `OCR_UPDATE_INTERVAL` (em minutos).

Para atualizar sob demanda e verificar o resultado, execute `ocr update`. Ele atualiza apenas a cópia npm à qual pertence o comando `ocr` invocado; `OCR_NO_UPDATE` e `OCR_UPDATE_INTERVAL` continuam a controlar apenas as verificações em segundo plano.

Para desativar as atualizações automáticas, defina `OCR_NO_UPDATE` com qualquer valor não vazio:

```bash
export OCR_NO_UPDATE=1
```

Isso desativa as verificações em segundo plano e as atualizações automáticas. Um aviso de atualização já armazenado em cache ainda pode aparecer.

#### Desinstalação {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

## Homebrew (macOS / Linux) {#homebrew-macos-linux}

```bash
brew install open-code-review
```

A fórmula instala o binário `ocr` compilado a partir do código-fonte.

Para atualizar depois:

```bash
brew upgrade open-code-review
```

Você também pode executar `ocr update`. Ele atualiza a instalação Homebrew à qual pertence o comando `ocr` invocado e verifica a nova versão pela mesma entrada.

## Script de instalação (curl | sh) {#install-script-curl-sh}

Um instalador prático que encapsula o download do binário do GitHub Release
(com verificação de checksum), útil para imagens base de CI e máquinas
sem interface:

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

Ele respeita três variáveis de ambiente:

| Variável | Padrão | Finalidade |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | Onde colocar o binário `ocr`. |
| `OCR_VERSION` | release mais recente | Fixa uma tag de release específica (por exemplo, `v1.2.3`). |
| `OCR_GITHUB_MIRROR` | *(não definida)* | Baixa o binário do release e o checksum dele por um domínio espelho do GitHub (por exemplo, `gh-proxy.com`). |

O script suporta `darwin` e `linux` em `amd64` / `arm64`.

#### Usando um espelho do GitHub {#using-a-github-mirror}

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

No Windows (PowerShell 5.1+), use o instalador em PowerShell:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

Ele respeita as mesmas variáveis `OCR_INSTALL_DIR`, `OCR_VERSION` e
`OCR_GITHUB_MIRROR` (definidas via `$env:OCR_INSTALL_DIR` /
`$env:OCR_VERSION` / `$env:OCR_GITHUB_MIRROR`). O local de instalação
padrão é `%LOCALAPPDATA%\Programs\ocr`.

## Binário do GitHub Release {#github-release-binary}

Se você não quer usar Node.js, baixe o binário estático diretamente da
[página de releases](https://github.com/alibaba/open-code-review/releases):

```bash
# macOS (Apple Silicon)
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-darwin-arm64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# macOS (Intel)
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-darwin-amd64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Linux x86_64
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-linux-amd64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Linux ARM64
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-linux-arm64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Windows (AMD64)
curl -Lo ocr.exe https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-windows-amd64.exe

# Windows (ARM64)
curl -Lo ocr.exe https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-windows-arm64.exe
```

Cada release também publica um `sha256sum.txt` junto com os binários, para que você
possa verificar a integridade:

```bash
curl -LO https://github.com/alibaba/open-code-review/releases/latest/download/sha256sum.txt
shasum -a 256 -c sha256sum.txt --ignore-missing
```

## Compilar a partir do código-fonte {#build-from-source}

Você só precisa deste caminho se estiver mexendo no OCR ou rodando em uma plataforma
sem binário pré-compilado.

#### Pré-requisitos {#prerequisites}

- [Go ≥ 1.26.10](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

#### Compilar {#build}

```bash
git clone https://github.com/alibaba/open-code-review.git
cd open-code-review
make build              # writes dist/opencodereview (dist/opencodereview.exe on Windows)
sudo cp dist/opencodereview /usr/local/bin/ocr
```

#### Compilar para outra plataforma {#build-for-another-platform}

```bash
make build-linux-amd64
make build-linux-arm64
make build-darwin-amd64
make build-darwin-arm64
make build-windows-amd64   # Windows (x86_64)
make build-windows-arm64   # Windows (ARM64)
make build-all          # all six at once
make sha256sum          # also produce sha256sum.txt
```

O `make dist` executa `clean → build-all → sha256sum` e grava um arquivo `VERSION`
junto com os binários: é exatamente o que o pipeline de release
executa.

#### Executar os testes {#run-tests}

```bash
make test               # LC_ALL=C go test -v -race -count=1 ./...
```

## Verificando a instalação {#verifying-the-install}

Seja qual for a origem do binário:

```bash
ocr version             # prints version + git commit + build date
ocr --help              # top-level usage
ocr review --help       # full review-command flag list
```

Se aparecer um erro "command not found", confira se o local de
instalação está no seu `$PATH`:

```bash
which ocr
echo $PATH
```

## Ativar o autocompletar do shell (opcional) {#enable-shell-completion-optional}

O `ocr` suporta autocompletar com tab no bash, zsh, fish e PowerShell.

```bash
# bash
source <(ocr completion bash)

# zsh
ocr completion zsh > "${fpath[1]}/_ocr"
```

Veja a [Referência da CLI](../cli-reference/#ocr-completion) para fish,
PowerShell e instruções de configuração permanente.


## Onde o OCR guarda o estado {#where-ocr-stores-state}

A CLI usa `~/.opencodereview` quando `OCR_HOME` não está definida ou está vazia. Para usar outro diretório, defina `OCR_HOME` com um caminho absoluto antes de executar o OCR. Por exemplo, no macOS ou no Linux, execute `export OCR_HOME=/data/ocr`. Na tabela, `<storage>` é o diretório da CLI selecionado. O estado de atualização do npm e as regras do projeto mantêm os próprios locais.

Os dados existentes não são migrados automaticamente. Para mantê-los, copie a sua configuração e as sessões para o novo diretório antes de trocar.

| Caminho | O que guarda |
|---|---|
| `<storage>/config.json` | Endpoint do LLM, idioma e configuração de telemetria (gerenciados por `ocr config set`). |
| `<storage>/rule.json` | Regras de revisão globais opcionais. |
| `<storage>/sessions/<encoded-repo-path>/<session-id>.jsonl` | Transcrição em JSONL, gravada em streaming, de cada sessão de revisão, usada pelo `ocr viewer`. |
| `~/.opencodereview/{last-update-check,update.lock,update-available}` | Estado da verificação de atualizações em segundo plano do wrapper NPM. O wrapper procura um release mais novo (a cada ~18 min por padrão) e mostra uma dica de atualização. Desative as verificações em segundo plano com `OCR_NO_UPDATE=1` ou ajuste o intervalo com `OCR_UPDATE_INTERVAL` (em minutos). Não é gravado pelo binário estático. |
| `<repo>/.opencodereview/rule.json` | Regras de revisão opcionais por projeto; pode fazer commit com segurança. |

## Veja também {#see-also}

- [Início rápido](../quickstart/): configure um LLM e faça sua primeira revisão.
- [Configuração](../configuration/): todas as variáveis de ambiente e chaves de configuração que o OCR respeita.
- [Como contribuir](../contributing/): compile a partir do código-fonte, rode os testes e mexa no OCR.
