---
title: 설치
---

Git 2.41+ · macOS / Linux / Windows

## NPM (권장) {#npm-recommended}

```bash
npm install -g @alibaba-group/open-code-review
```

특정 버전으로 고정:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew (macOS / Linux) {#homebrew-macos-linux}

```bash
brew install open-code-review
```

## 설치 스크립트 (curl | sh) {#install-script-curl-sh}

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

Windows(PowerShell 5.1 이상)에서는 PowerShell 인스톨러를 사용하세요:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

같은 `OCR_INSTALL_DIR`, `OCR_VERSION`, `OCR_GITHUB_MIRROR` 변수를 인식합니다(`$env:OCR_INSTALL_DIR` / `$env:OCR_VERSION` / `$env:OCR_GITHUB_MIRROR`로 설정). 기본 설치 위치는 `%LOCALAPPDATA%\Programs\ocr`입니다.

<details>
<summary>GitHub 미러 사용</summary>

| 변수 | 기본값 | 용도 |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | `ocr` 바이너리를 둘 위치. |
| `OCR_VERSION` | 최신 릴리스 | 특정 릴리스 태그로 고정(예: `v1.2.3`). |
| `OCR_GITHUB_MIRROR` | *(설정 안 함)* | 릴리스 바이너리와 체크섬을 GitHub 미러 도메인(예: `gh-proxy.com`)을 통해 내려받습니다. |

GitHub 접속이 느린 지역에서는 `OCR_GITHUB_MIRROR`에 미러 도메인을 지정해 릴리스 바이너리와 체크섬을 미러를 통해 내려받을 수 있습니다:

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

값은 `https://` 스킴과 끝 슬래시가 없는 순수 도메인 이름이어야 합니다(`https://gh-proxy.com/`이 아니라 `gh-proxy.com`). 이 값은 *경로 접두사* 미러로 사용하므로, 바이너리는 `https://<mirror>/github.com/alibaba/open-code-review/releases/download/<version>/…`에서 받습니다. 도메인 치환 방식 미러(예: `github.com`을 `hub.example.org`로 바꾸는 형태)는 이 형태와 맞지 않으므로 경로 접두사 미러를 사용하세요.

미러는 릴리스 바이너리와 `sha256sum.txt` 체크섬 모두에 적용됩니다. `OCR_VERSION`이 설정되지 않았을 때의 버전 확인은 미러가 아니라 GitHub API를 직접 호출합니다. 버전 확인 자체를 건너뛰려면 버전을 고정하세요:

```bash
export OCR_VERSION='v1.2.3'
```

> **보안 참고:** 미러는 서드파티 서비스이므로 `OCR_GITHUB_MIRROR`를 설정하면 바이너리와 `sha256sum.txt`를 모두 미러에서 내려받습니다. 따라서 악의적인 미러는 변조된 바이너리와 그에 맞는 체크섬을 함께 내려줄 수 있으며, 미러 모드에서는 무결성 보장이 성립하지 않습니다. 미러를 신뢰할 수 없다면 [릴리스 페이지](https://github.com/alibaba/open-code-review/releases)의 원본 `sha256sum.txt`로 내려받은 파일을 검증하세요.

</details>

## GitHub Release 바이너리 {#github-release-binary}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — OS와 CPU에 맞는 바이너리와 `sha256sum.txt`를 내려받아 원래 파일명으로 체크섬을 확인한 뒤 `ocr`(Windows는 `ocr.exe`)로 변경하세요. macOS와 Linux에서는 실행 권한을 주고 `PATH`에 넣으세요.

## 설치 확인 {#verifying-the-install}

```bash
ocr version
ocr review --help
```

[셸 자동 완성 활성화 (선택)](../cli-reference/#ocr-completion)

## 소스에서 빌드 {#build-from-source}

[기여 가이드](../contributing/)

## 업데이트 {#updating}

NPM으로 설치하면 `ocr`은 기본적으로 자동 업데이트를 유지합니다(정적 바이너리는 이 메커니즘을 사용하지 않습니다). `ocr`을 실행할 때마다 래퍼가 백그라운드에서 조용히 레지스트리의 최신 버전을 확인하고, 업데이트가 있으면 진행 중인 리뷰에 영향을 주지 않고 자동으로 업그레이드합니다. 확인 사이에는 18분의 쿨다운이 있으며 `OCR_UPDATE_INTERVAL`(분 단위)로 조정할 수 있습니다.

자동 업데이트를 끄려면 `OCR_NO_UPDATE`에 비어 있지 않은 아무 값이나 설정합니다:

```bash
export OCR_NO_UPDATE=1
```

백그라운드 업데이트 확인과 자동 업그레이드는 중지되지만, 이전에 캐시된 업그레이드 안내는 표시될 수 있습니다.

```bash
brew upgrade open-code-review
```

## 제거 {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[빠른 시작](../quickstart/) · [모델 설정](../configuration/) · [고급 설정](../advanced-configuration/) · [FAQ](../faq/)
