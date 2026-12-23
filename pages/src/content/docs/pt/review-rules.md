---
title: Regras de revisão
sidebar:
  order: 7
---

As regras dizem ao OCR **em que se concentrar** ao revisar cada arquivo. Elas ficam
em arquivos JSON em três camadas, mais um padrão de sistema embutido que vem
com o binário.

## Cadeia de prioridade {#priority-chain}

O OCR resolve as regras usando uma **cadeia de prioridade de quatro camadas**. Para cada
caminho de arquivo, as camadas são tentadas em ordem; o primeiro padrão que corresponde vence.

| Prioridade   | Origem              | Caminho                               | Observações                                       |
| ------------ | ------------------- | ------------------------------------- | ------------------------------------------------- |
| 1 (maior)    | flag `--rule`       | definido pelo usuário                 | Substituição pela CLI; sempre vence quando informada. |
| 2            | Config. do projeto  | `<repoDir>/.opencodereview/rule.json` | Regras por projeto; pode fazer commit com segurança. |
| 3            | Config. global      | `~/.opencodereview/rule.json`         | Preferências do usuário em todos os projetos.     |
| 4 (menor)    | Padrão do sistema   | `system_rules.json` embutido          | Regras embutidas cobrindo as linguagens comuns.   |

Se o arquivo de uma camada de prioridade mais alta não existe, ela é pulada em silêncio;
isso não é um erro. Então um projeto que nunca adiciona `.opencodereview/rule.json`
simplesmente cai nas camadas global / de sistema.

A camada de sistema está **sempre** presente (ela vem no binário), então
sempre há _alguma_ regra resolvida.

## Formato do arquivo de regras (camadas 1–3) {#rule-file-format-layers-1-3}

```json
{
  "include": ["src/**/*.{ts,tsx}", "src/**/*.go"],
  "exclude": ["**/*.test.ts", "**/generated/**"],
  "rules": [
    {
      "path": "src/api/**/*.go",
      "rule": "All exported handlers must validate request bodies before use."
    },
    {
      "path": "**/*mapper*.xml",
      "rule": "Check SQL for injection risks, parameter errors, and missing closing tags."
    }
  ]
}
```

Três campos independentes:

- `include`: opcional. Padrões glob que _contornam_ os padrões de exclusão
  embutidos (exclusões de arquivos de teste; veja abaixo) **e a
  lista de extensões permitidas**. Não é uma lista exclusiva: arquivos que não correspondem a nenhum
  padrão de `include` continuam passando pelas verificações `unsupported_ext` e
  `default_path` e ainda podem ser revisados.
- `exclude`: opcional. Padrões glob de arquivos que o OCR _não_ deve revisar.
  Tem a maior precedência entre os filtros configurados pelo usuário.
- `rules`: array de entradas `{path, rule}`, avaliadas **na ordem de
  declaração**. O primeiro `path` cujo glob corresponde ao arquivo determina o
  prompt que o OCR envia ao modelo para aquele arquivo.

`include` também é a forma de tornar revisável uma extensão fora da lista
embutida, por exemplo um contrato em Markdown que muda junto com o
código:

```json
{
  "include": ["**/*.md"]
}
```

Um arquivo que corresponde ao padrão pula a etapa `unsupported_ext`; arquivos fora
dele seguem as verificações normais. Uma entrada `rules[].path` não é um filtro de inclusão:
ela só seleciona qual texto de regra se aplica a um arquivo.

Cada entrada de `rules` também aceita um terceiro campo opcional:

- `merge_system_rule`: opcional, padrão `false`. Quando `false`
  (o padrão), uma entrada correspondente **substitui** a regra de sistema embutida
  daquele arquivo. Quando `true`, a regra de sistema correspondente é mantida e a
  regra do usuário é **combinada** com ela.

```json
{
  "rules": [
    {
      "path": "**/*",
      "rule": "Security review: flag hardcoded secrets, unvalidated redirects, and missing authz checks.",
      "merge_system_rule": true
    }
  ]
}
```

Com essa entrada, `ocr rules check src/main/java/com/example/UserService.java`
mostra as duas metades:

```
$ ocr rules check src/main/java/com/example/UserService.java
Source: Project (.opencodereview/rule.json)
Pattern: **/*
Rule:
────────────────────────────────────────
## System-Specific Rules (Mandatory)

…contents of java.md…

---

## User-Specific Rules (Mandatory)

Security review: flag hardcoded secrets, unvalidated redirects, and missing authz checks.
────────────────────────────────────────
```

Vale saber duas coisas sobre como a combinação é montada:

- A **metade do sistema é resolvida por arquivo**, e não uma vez por execução. A
  entrada acima vale para tudo, mas um arquivo `.java` recebe `java.md`, um arquivo `.py`
  recebe `python.md` e uma extensão não reconhecida usa `default.md`.
  Assim, uma única entrada acrescenta a sua regra às regras da linguagem certa
  em todo lugar, sem repeti-la por extensão.
- Qualquer uma das metades pode estar vazia. Se a camada de sistema não resolver nada para
  um arquivo, você recebe só a sua regra; se o texto da sua regra estiver vazio, você recebe
  só a regra de sistema. Em nenhum dos casos a outra metade é substituída por um
  marcador.

O campo é lido das três camadas do usuário: `--rule`, o
`.opencodereview/rule.json` do projeto e `~/.opencodereview/rule.json`. A prioridade
das camadas não muda: a primeira entrada correspondente continua vencendo, e uma
camada correspondente continua encobrindo as camadas abaixo dela.

A limitação a ter em mente: a combinação só alcança a camada de **sistema**.
Se duas das suas próprias entradas correspondem ao mesmo arquivo, a primeira
continua vencendo sozinha; `merge_system_rule` não as combina
entre si.

### Recursos de glob {#glob-features}

O OCR usa [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4)
para a correspondência:

- `*`: corresponde a quaisquer caracteres, exceto `/`.
- `**`: atravessa diretórios (`src/**/*.go` cobre qualquer
  profundidade).
- `{a,b,c}`: expansão de chaves. `*.{ts,tsx,js,jsx}` é expandido em quatro
  padrões, testados em sequência.
- `?`: corresponde a um único caractere.
- `[abc]`: classe de caracteres.

> Os padrões são comparados **sem diferenciar maiúsculas de minúsculas** (o caminho do arquivo é convertido
> para minúsculas antes da comparação). Na dúvida, use `ocr rules check <path>` para confirmar.

## Como os arquivos são filtrados {#how-files-are-filtered}

O filtro é um algoritmo de seis etapas em
[`internal/agent/selection.go`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/selection.go).
Para cada diff, o OCR pergunta:

1. **`binary`**: o arquivo é binário? Excluído.
2. **`secret_exclude`**: algum dos caminhos corresponde a uma proteção embutida de
   caminhos de segredos? Excluído. Essa proteção roda antes das regras do usuário e não
   pode ser substituída por um padrão `include`; os padrões estão listados em
   [Caminhos de segredos embutidos](#built-in-secret-paths) abaixo.

3. **`user_exclude`**: o caminho corresponde a algum padrão `exclude` do usuário?
   Excluído.
4. **`user_include`**: se o usuário definiu `include`, o caminho
   corresponde? Se sim, é **mantido imediatamente** (contorna as etapas `unsupported_ext`
   e `default_path` abaixo).
5. **`unsupported_ext`**: a extensão do arquivo está na
   [lista de permissões](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/supported_file_types.json)?
   Excluído se não estiver.
6. **`default_path`**: o caminho corresponde a um padrão de exclusão embutido?
   Excluído. Eles cobrem arquivos de teste (`**/*_test.go`,
   `**/*.test.{js,jsx,ts,tsx,mts,cts}`, `**/*_spec.rb`, …) e diretórios de dependências ou de
   saída de build (`**/node_modules/**`, `**/vendor/**`,
   `**/target/**`, …).

Os arquivos que passam pelas seis etapas são enviados ao LLM, a menos que só o diff
já passe de 80% de `max_tokens`: o `selectFiles` aplica esse teto
depois das etapas e exclui o arquivo como `too_large`. Ele também marca como `deleted`
um arquivo cujo novo caminho é `/dev/null`; não há conteúdo novo
para revisar. Use `ocr review --preview` para mostrar o resultado deste filtro
sem gastar um token.

### Caminhos de segredos embutidos {#built-in-secret-paths}

Os caminhos de segredos embutidos não são revisados (veja
[`internal/config/allowlist/default_secret_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_secret_patterns.json)):

- `**/.ssh/**`
- `**/id_rsa`
- `**/id_dsa`
- `**/id_ecdsa`
- `**/id_ed25519`
- `**/.netrc`
- `**/_netrc`
- `**/.npmrc`
- `**/.pypirc`
- `**/.dockercfg`

`.env` e qualquer variante `.env.*` também são tratados como caminhos de segredos, exceto os templates `.env.example`, `.env.sample` e `.env.template`.

### Exclusões de caminho padrão {#default-path-exclusions}

A lista de exclusão embutida (veja
[`internal/config/allowlist/default_exclude_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json))
abrange arquivos de teste, fixtures, snapshots, código gerado, dependências,
caches e artefatos de build:

- `**/*_test.go`
- `**/src/test/java/**/*.java`
- `**/src/test/**/*.{kt,kts}`
- `**/*Test.fs`
- `**/*.test.{js,jsx,ts,tsx,mts,cts}`
- `**/*.spec.{js,jsx,ts,tsx,mts,cts}`
- `**/__tests__/**`
- `**/test/**/*_test.py`
- `**/tests/**/*_test.py`
- `**/*_test.py`
- `**/test_*.py`
- `**/*_spec.rb`
- `**/spec/**/*_spec.rb`
- `**/*Test.java`
- `**/*Tests.java`
- `**/*_test.rs`
- `**/*_tests.rs`
- `**/tests.rs`
- `**/tests/**/*.rs`
- `**/benches/**/*.rs`
- `**/*_{test,tests,unittest,benchmark}.{c,cc,cpp,cxx}`
- `**/{test,tests,unittests}/**/*.{c,h,cc,cpp,cxx,hpp,hxx}`
- `**/{bench,benchmarks}/**/*.{c,h,cc,cpp,cxx,hpp,hxx}`
- `**/oh_modules/**`
- `**/*.test.ets`
- `**/test/**/*.jl`
- `**/test/**/*.hs`
- `**/*Spec.hs`
- `**/test/**/*.lhs`
- `**/*Spec.lhs`
- `**/tests/**/*.nim`
- `**/tests/**/*.nu`
- `**/test/**/*.nu`
- `**/*_test.nu`
- `**/test_*.nu`
- `**/test-*.nu`
- `**/tests/**/*.R`
- `**/test/**/*.{clj,cljs,cljc}`
- `**/*_test.{clj,cljs,cljc}`
- `**/resources/public/js/compiled/**/*.{js,cljs,cljc,edn}`
- `**/.cpcache/**`
- `**/.shadow-cljs/**`
- `**/__snapshots__/**`
- `**/*.snap`
- `**/testdata/**`
- `**/fixtures/**`
- `**/.ipynb_checkpoints/**`
- `**/*.generated.*`
- `**/*.gen.go`
- `**/*.pb.go`
- `**/*.pb.cc`
- `**/*.pb.h`
- `**/*Test.swift`
- `**/*Tests.swift`
- `**/Tests/**/*.swift`
- `**/tests/**/*.elm`
- `**/test/**/*.zig`
- `**/*_test.zig`
- `**/kitex_gen/**/*.go`
- `**/*.capnp.h`
- `**/*.capnp.go`
- `**/*.capnp.ts`
- `**/*_capnp.rs`
- `**/*_capnp.py`
- `**/build/**/*.move`
- `**/tests/**/*.move`
- `**/*_test.move`
- `**/*_tests.move`
- `**/test/**/*.ml`
- `**/tb_*.{v,sv,vhd,vhdl}`
- `**/*_tb.{v,sv,vhd,vhdl}`
- `lib/**/*.sol`
- `**/*.t.sol`
- `**/test/**/*.sol`
- `**/tests/**/*.sol`
- `**/test/**/*.vy`
- `**/tests/**/*.vy`
- `**/node_modules/**`
- `**/bower_components/**`
- `**/.pnpm-store/**`
- `**/.yarn/{cache,unplugged,releases,sdks,patches}/**`
- `**/.pnp.cjs`
- `**/.pnp.loader.mjs`
- `**/package-lock.json`
- `**/pnpm-lock.yaml`
- `**/npm-shrinkwrap.json`
- `**/*.min.{js,css}`
- `**/dist/**`
- `**/.next/**`
- `**/.nuxt/**`
- `**/.svelte-kit/**`
- `**/.astro/**`
- `**/.turbo/**`
- `**/.angular/**`
- `**/.parcel-cache/**`
- `**/.docusaurus/**`
- `**/vendor/**`
- `**/.bundle/**`
- `**/target/**`
- `**/.gradle/**`
- `**/__pycache__/**`
- `**/.venv/**`
- `**/venv/**`
- `**/site-packages/**`
- `**/*.egg-info/**`
- `**/.tox/**`
- `**/.mypy_cache/**`
- `**/.pytest_cache/**`
- `**/.ruff_cache/**`
- `**/Pods/**`
- `**/Carthage/**`
- `**/.build/**`
- `**/obj/**`
- `**/.dart_tool/**`
- `**/.terraform/**`
- `**/.terraform.lock.hcl`
- `**/.stack-work/**`
- `**/coverage/lcov-report/**`

`**/build/**` e `**/bin/**` ficam de fora de propósito: há projetos que guardam
código escrito à mão nos dois.

Os mesmos diretórios ruidosos também são filtrados antes, no nível do diff, em
[`internal/diff/git.go`](https://github.com/alibaba/open-code-review/blob/main/internal/diff/git.go).
Essa lista compara pelo prefixo do caminho, então só pega um diretório na
**raiz do repositório**. `vendor/pkg/x.go` nunca chega ao filtro por arquivo e
é informado como `provider_directory`; `api/vendor/pkg/x.go` chega a ele e
é informado como `default_path`. Só o segundo pode ser trazido de volta por uma
regra `include`.

Para **revisar** um arquivo que corresponde a um desses padrões, adicione-o
à lista `include` do usuário; isso substitui a etapa de caminho padrão (e, para
um arquivo cuja extensão não está na lista de permissões embutida, a etapa
`unsupported_ext`).

## Resolução da regra por arquivo {#rule-resolution-per-file}

Depois que a filtragem decide que um arquivo _será_ revisado, o OCR escolhe o texto
da regra que o agente deve seguir:

1. Tenta a camada `--rule` (personalizada), na ordem de declaração.
2. Tenta `<repo>/.opencodereview/rule.json`, na ordem de declaração.
3. Tenta `~/.opencodereview/rule.json`, na ordem de declaração.
4. Recorre à camada de regras de sistema embutida.

Todos os padrões do `system_rules.json` embutido estão listados abaixo, na ordem
relativa de correspondência:

| Padrão                                          | Documento de regras                                                                                   |
| ----------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `**/*.properties`                               | `properties.md`: arquivos de i18n / configuração.                                                     |
| `**/*{mapper,dao}*.xml`                         | `mapper_dao_xml.md`: SQL de mappers no estilo MyBatis.                                                |
| `**/pom.xml`                                    | `pom_xml.md`: dependências do Maven.                                                                  |
| `**/build.gradle`                               | `build_gradle.md`: dependências do Gradle.                                                            |
| `**/package.json`                               | `package_json.md`: dependências / scripts do NPM.                                                     |
| `**/Cargo.toml`                                 | `cargo_toml.md`: manifesto do Rust.                                                                   |
| `**/Move.toml` | `move_toml.md`: manifesto de pacote Move. |
| `**/*.move` | `move.md`: código-fonte Move. |
| `**/composer.json`                              | `composer_json.md`: dependências, autoload, scripts, plugins e configuração de pacotes do Composer.   |
| `**/*.{json,json5,jsonc}`                       | `json.md`: JSON genérico (também corresponde a `.json5` e `.jsonc`). |
| `.github/workflows/**/*.{yaml,yml}`             | `github_workflows.md`: YAML de workflows do GitHub Actions.                                           |
| `.github/**/*.{yaml,yml}`                       | `github_config.md`: outros YAML de configuração em `.github`.                                         |
| `**/*.{yaml,yml}`                               | `yaml.md`                                                                                             |
| `**/*.java`                                     | `java.md`                                                                                             |
| `**/*.go`                                       | `go.md`: código-fonte Go.                                                                             |
| `**/*.{ftl,ftlh,ftlx}`                          | `freemarker.md`: templates FreeMarker (SSTI / XSS / tratamento de nulos).                             |
| `**/*.{hbs,mustache}`                           | `handlebars_mustache.md`: templates Handlebars e Mustache.                                            |
| `**/*.{jinja2,j2}`                              | `jinja.md`: templates Jinja                                                                           |
| `**/*.tera`                                     | `tera.md`: templates Tera                                                                             |
| `**/*.pug`                          | `pug.md`: templates Pug.                                                                              |
| `**/*.{ejs,liquid,njk}`                         | `ejs_liquid_njk.md`: templates EJS, Liquid e Nunjucks (SSTI / XSS / escape). |
| `**/*.{haml,slim}`                              | `haml_slim.md`: templates HAML e Slim (SSTI / XSS / escape / semântica de indentação). |
| `**/*.erb`                                      | `erb.md`: templates ERB (SSTI / XSS / escape / espaços em branco e estrutura da saída). |
| `**/*.ets`                                      | `arkts.md`: ArkTS / HarmonyOS.                                                                        |
| `**/*.astro`                                    | `astro.md`: componentes e islands do Astro.                                                           |
| `**/*.vue`                                      | `vue.md`: Single-File Components do Vue.                                                              |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}`          | `ts_js_tsx_jsx.md`                                                                                    |
| `**/*.{kt,kts}`                                 | `kotlin.md`                                                                                           |
| `**/*.scala`                                    | `scala.md` |
| `**/*.{fs,fsi,fsx}`                             | `fsharp.md`: arquivos de implementação, assinatura e script em F#.                                    |
| `**/*.cs`                                       | `csharp.md`: código-fonte C#. |
| `**/*.rs`                                       | `rust.md`                                                                                             |
| `**/*.{cpp,cc,cxx,hpp,hxx}`                     | `cpp.md`                                                                                              |
| `**/*.c`                                        | `c.md`                                                                                                |
| `**/*.{cu,cuh}`                                 | `cuda_hip.md`: kernels e headers CUDA.                                                                |
| `**/*.hip`                                      | `cuda_hip.md`: kernels HIP (AMD ROCm).                                                                |
| `**/*.{py,pyi,ipynb}`                           | `python.md`: código-fonte Python.                                                                     |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md`: código-fonte Ruby, tarefas Rake, gemspecs, Gemfile e Rakefile. |
| `**/*.{php,phtml}`                              | `php.md`: código-fonte e templates PHP.                                                               |
| `**/*.proto`                                    | `protobuf.md`: compatibilidade de wire do Protocol Buffers.                                           |
| `**/*.po`                                       | `po.md`: catálogos de tradução do gettext.                                                            |
| `**/*.pot`                                      | `pot.md`: arquivos de template do gettext.                                                            |
| `**/*.{graphql,gql}`                            | `graphql.md`: schema e operações GraphQL.                                                             |
| `**/*.prisma`                                   | `prisma.md`: schema Prisma.                                                                           |
| `**/*.jl`                                       | `julia.md`: código-fonte Julia.                                                                       |
| `**/*.R`                                        | `r.md`                                                                                                |
| `**/*.{tf,tofu,hcl,tfvars}`                     | `terraform.md`: Terraform / HCL.                                                                      |
| `**/*.bicep`                                    | `bicep.md`: templates Bicep (Azure).                                                                  |
| `**/*.dhall` | `dhall.md`: linguagem de configuração Dhall. |
| `**/*.nix`                          | `nix.md`: expressões e flakes Nix.                                                                    |
| `**/*.{hs,lhs}`                     | `haskell.md`: código-fonte Haskell.                                                                   |
| `**/*.{nim,nims,nimble}`            | `nim.md`: código-fonte e manifestos de pacote Nim.                                                    |
| `**/*.swift`                        | `swift.md`: código-fonte Swift.                                                                       |
| `**/*.nu`                                       | `nushell.md`: scripts Nushell.                                                                        |
| `**/*.elm`                                      | `elm.md`: código-fonte Elm.                                                                           |
| `**/*.{jsonnet,libsonnet}`                      | `jsonnet.md`: templates e bibliotecas de configuração Jsonnet.                                        |
| `**/*.zig`                          | `zig.md`: código-fonte Zig.                                                                           |
| `**/*.thrift`                                   | `thrift.md`: compatibilidade de wire da IDL Apache Thrift.                                            |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md`: Starlark e design de builds, macros e regras do Bazel.                                 |
| `**/*.capnp`                                    | `capnp.md`: compatibilidade de wire de schemas Cap'n Proto.                                           |
| `**/*.{ml,mli}`                     | `ocaml.md`: código-fonte OCaml.                                                                       |
| `**/*.{re,rei}`                     | `ocaml.md`: código-fonte ReasonML.                                                                    |
| `**/*.{v,sv,vh}`                                | `verilog.md`: RTL em Verilog e SystemVerilog.                                                         |
| `**/*.{vhd,vhdl}`                               | `vhdl.md`: RTL em VHDL.                                                                               |
| `**/*.m`                                        | `matlab.md` (ou `objc.md` via [inspeção do conteúdo](#content-sniffing-for-m-files))                  |
| `**/*.mm`                                       | `objc.md`: código-fonte Objective-C++.                                                                |
| `**/*.sol`                                      | `solidity.md`: smart contracts em Solidity.                                                           |
| `**/*.vy`                                       | `vyper.md`: smart contracts em Vyper.                                                                 |
| `**/*.rego`                                     | `rego.md`: políticas Rego (OPA).                                                                      |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md`: shaders GLSL, HLSL, WGSL e Metal.                                                        |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md`: scripts, módulos e arquivos de dados/manifesto do PowerShell.                        |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md`: código-fonte Clojure / ClojureScript e dados EDN. |
| `**/*.sql`                                      | `sql.md`: migrações e consultas SQL. |
| _(alternativa)_                                 | `default.md`                                                                                          |

O conteúdo da regra resolvida vira o marcador `{{system_rule}}` nos
prompts das tarefas de planejamento e principal.

### Inspeção do conteúdo de arquivos `.m` {#content-sniffing-for-m-files}

A extensão `.m` é usada tanto pelo MATLAB quanto pelo Objective-C. O OCR olha a primeira
linha não vazia do arquivo para desambiguar: se ela parece Objective-C (por exemplo, `#import`,
`@implementation`, um comentário no estilo C), usa `objc.md` em vez de
`matlab.md`. Quando o conteúdo não pode ser lido, a resolução recorre a
`matlab.md`.

> **Nota de estabilidade.** A heurística de inspeção pode mudar entre versões do OCR. Se
> você precisa de um roteamento determinístico para `.m`, defina uma regra explícita no projeto para
> os seus caminhos `.m`; as regras do projeto sempre têm prioridade sobre a camada de sistema.

## Inspecionando qual regra vence: `ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

```bash
$ ocr rules check src/main/java/com/example/UserService.java
File: src/main/java/com/example/UserService.java
Source: System built-in
Pattern: **/*.java
Rule:
────────────────────────────────────────
…contents of java.md…
────────────────────────────────────────
```

```bash
$ ocr rules check --rule custom.json src/main/resources/mapper/UserMapper.xml
File: src/main/resources/mapper/UserMapper.xml
Source: Custom (--rule)
Pattern: **/*mapper*.xml
Rule:
────────────────────────────────────────
…contents of your custom rule…
────────────────────────────────────────
```

Use isto sempre que uma regra não se comportar como você esperava: ele mostra
a **camada** e o **padrão** que venceram.

## Receitas {#recipes}

### No projeto: impor um padrão de código {#project-level-enforce-a-coding-standard}

Salve como `<repo>/.opencodereview/rule.json` e faça commit:

```json
{
  "rules": [
    {
      "path": "src/api/**/*.go",
      "rule": "Every public handler must `defer tx.Rollback()` immediately after starting a transaction."
    },
    {
      "path": "**/*mapper*.xml",
      "rule": "Check SQL for injection risks, missing parameter binding, and unclosed XML tags."
    }
  ]
}
```

### No projeto: ignorar código gerado e focar em src {#project-level-skip-generated-code-focus-on-src}

```json
{
  "include": ["src/**/*.{ts,tsx,js,jsx}"],
  "exclude": ["**/*.gen.ts", "**/generated/**"]
}
```

Com `include` definido, os arquivos dentro de `src/` são mantidos mesmo que, de outra forma,
fossem descartados por um padrão de exclusão embutido (por exemplo, um arquivo de teste).
Os arquivos fora de `src/` continuam passando pelas verificações normais de extensão / padrão;
`include` é um atalho, e não uma lista exclusiva.

### Substituição por PR {#per-pr-override}

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

Contorna as camadas do projeto e global; prático quando um único PR
precisa de um checklist de revisão totalmente diferente (por exemplo, uma revisão só de segurança).

### Preferências pessoais globais {#global-personal-preferences}

Coloque-as em `~/.opencodereview/rule.json` para que todo repositório na sua máquina
as herde:

```json
{
  "rules": [
    {
      "path": "**/*.{ts,tsx,js,jsx}",
      "rule": "Always check for unhandled promise rejections; warn on `// eslint-disable` without a reason comment."
    }
  ]
}
```

### Regras de segurança globais somadas às regras de linguagem embutidas {#global-security-rules-on-top-of-the-built-in-language-rules}

Uma regra de usuário que vale para tudo **substitui** as regras embutidas por linguagem
por padrão, então adicionar uma entrada para `**/*` descartaria silenciosamente `java.md`,
`python.md` e as demais em todo lugar. Defina `merge_system_rule` para manter
as duas:

```json
{
  "rules": [
    {
      "path": "**/*",
      "rule": "Security review: flag hardcoded secrets, unvalidated redirects, and missing authz checks.",
      "merge_system_rule": true
    }
  ]
}
```

Salve em `~/.opencodereview/rule.json` para aplicar a todos os repositórios, ou
em `<repo>/.opencodereview/rule.json` para aplicar a um só. Como a
metade do sistema é resolvida por arquivo, cada linguagem continua recebendo as próprias
regras embutidas junto com as suas, sem precisar listar extensões.

O arquivo global é a camada **mais baixa** das três camadas do usuário. Se `--rule`
ou o `.opencodereview/rule.json` do projeto tiver uma entrada que corresponda
ao mesmo arquivo, essa entrada vence e a global nunca é alcançada; então
coloque a regra que vale para tudo em um único lugar.

## Veja também {#see-also}

- [Referência da CLI](../cli-reference/): `ocr review --rule`, `--preview` e `ocr rules check`.
- [Configuração](../configuration/): locais dos arquivos de configuração e a cadeia de resolução em camadas.
- [Arquitetura](../architecture/): como a regra resolvida alimenta o prompt do agente.
