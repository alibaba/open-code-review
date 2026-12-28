---
title: Regras de revisão
---

Crie `.opencodereview/rule.json` na raiz do repositório. Este exemplo ignora código gerado e acrescenta uma verificação de API às regras internas de Go.

```json
{
  "exclude": ["**/generated/**", "**/*.gen.go"],
  "rules": [
    {
      "path": "src/api/**/*.go",
      "rule": "Validate request parameters before processing an order.",
      "merge_system_rule": true
    }
  ]
}
```

Vale o primeiro `rules[].path` que corresponder. Por padrão ele substitui a regra interna. Use `merge_system_rule: true` para manter ambas. A regra define o que verificar, não quais arquivos selecionar.

## Inspecionando qual regra vence: `ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

```bash
ocr rules check src/api/user.go
```

Confira os arquivos selecionados e as exclusões sem chamar o modelo:

```bash
ocr review --preview
```

## Como os arquivos são filtrados {#how-files-are-filtered}

Use `exclude` para ignorar arquivos. `include` não restringe a seleção: inclui arquivos ignorados por extensão ou caminho padrão, sem excluir outros nem anular `exclude` ou a proteção de caminhos sensíveis.

```json
{ "include": ["**/*.test.ts"] }
```

| Motivo | Solução |
|---|---|
| **`binary`** | Nada a fazer: arquivos binários não têm texto para revisar. |
| **`secret_exclude`** | Nada a fazer: caminhos de credenciais como `.env`, `id_rsa` e `.netrc` nunca são revisáveis, mesmo quando incluídos. |
| **`user_exclude`** | Remova o padrão da sua lista `exclude`. |
| **`unsupported_ext`** | Adicione a extensão à sua lista `include` para contornar a lista de permissões. |
| **`default_path`** | Adicione o arquivo a `include`; isso substitui os padrões de exclusão de arquivos de teste embutidos. |
| **`provider_directory`** | Nada a fazer: diretórios de provider como `vendor/` e `node_modules/` nunca são revisáveis, mesmo quando incluídos. |
| **`gitignore`** | O `.gitignore` do seu repositório corresponde ao arquivo, e uma regra `include` não consegue substituí-lo. Remova ou restrinja o padrão se o arquivo deve ser revisado. Em revisões de commit e de intervalo, arquivos rastreados também são comparados, então um arquivo commitado antes de a regra ser adicionada continua excluído. Revisões do workspace não aplicam o `.gitignore` a alterações rastreadas. |
| **`deleted`** | Nada a fazer: não há conteúdo novo para revisar. |
| **`unchanged`** | Se só o nome ou o modo do arquivo mudou, ou se o arquivo novo está vazio, não há linhas alteradas para revisar. |
| **`too_large`** | Só o diff já passa de 80% de `max_tokens`. Aumente `--max-tokens` (ou o `max_tokens` salvo) ou divida a alteração em commits menores. |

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

<details>
<summary>default_exclude_patterns.json</summary>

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

</details>

## Resolução da regra por arquivo {#rule-resolution-per-file}

<details>
<summary>Regras internas por padrão de arquivo</summary>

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

### Inspeção do conteúdo de arquivos `.m` {#content-sniffing-for-m-files}

A extensão `.m` é usada tanto pelo MATLAB quanto pelo Objective-C. O OCR olha a primeira
linha não vazia do arquivo para desambiguar: se ela parece Objective-C (por exemplo, `#import`,
`@implementation`, um comentário no estilo C), usa `objc.md` em vez de
`matlab.md`. Quando o conteúdo não pode ser lido, a resolução recorre a
`matlab.md`.

> **Nota de estabilidade.** A heurística de inspeção pode mudar entre versões do OCR. Se
> você precisa de um roteamento determinístico para `.m`, defina uma regra explícita no projeto para
> os seus caminhos `.m`; as regras do projeto sempre têm prioridade sobre a camada de sistema.

</details>

[Revisão de código](../review/) · [Revisão com base em requisitos](../reviewing-requirements/) · [FAQ](../faq/)
