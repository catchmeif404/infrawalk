# 데모 실행

[읽기 전용 웹 데모](https://catchmeif404.com/infrawalk/)에서 **Store API → Order queue → 비교**를 선택하세요. [의견 남기기](https://github.com/catchmeif404/infrawalk/discussions/45). 실제 인프라는 아래 CLI를 설치해 로컬에서 탐색할 수 있습니다.

**Homebrew · macOS와 Linux**

```bash
brew install catchmeif404/tap/infrawalk
infrawalk demo
```

**Windows, macOS, Linux** · [릴리스 파일](https://github.com/catchmeif404/infrawalk/releases/latest)을 내려받아 실행 파일 4개를 같은 폴더에 풀고 해당 폴더를 PATH에 추가합니다. `infrawalk demo`를 실행하세요. Windows PowerShell에서는 압축을 푼 폴더에서 `.\infrawalk.exe demo`로 시작할 수 있습니다.

**Go 1.27.5 이상** · `go install github.com/catchmeif404/infrawalk/cmd/...@latest`로 CLI와 플러그인 3개를 설치하고 Go 실행 파일 폴더를 PATH에 추가합니다.

데모는 사용 가능한 로컬 포트에서 브라우저를 엽니다. 가짜 데이터를 사용하므로 클라우드 계정이 필요 없습니다. 자동으로 열지 않으려면 `infrawalk demo --no-open`을 실행한 뒤 출력된 주소를 사용하세요. Cloudflare Queues 권한 경고는 수집이 일부 누락된 상황을 보여 주는 예시입니다.

## 주문 처리 경로 따라가기

1. `/`를 누르고 **Store API**를 검색한 뒤 Enter를 누릅니다.
2. 오른쪽 패널에서 **Order queue**를 선택합니다. API가 주문을 보내고 **Order worker**가 읽는 흐름을 확인합니다.
3. **비교**를 누릅니다. **Order worker**가 **Core cluster**에서 **Batch cluster**로 옮겨진 것을 확인합니다.

> **작은 화면에서 비교가 가려진다면** 오른쪽 패널의 ×를 누르고 왼쪽 작업 공간 목록을 접은 뒤 **비교**를 누르세요. 변경 목록이 다시 열립니다.

![Batch cluster로 이동한 Order worker](../../images/compare-ko.png)

## CLI 설치

Ctrl+C로 데모 서버를 종료합니다.

소스에서 직접 설치하려면 Git과 Go 1.27.5 이상을 준비하세요.

```bash
git clone https://github.com/catchmeif404/infrawalk.git
cd infrawalk
go install ./cmd/...
infrawalk --version
```

[데이터 소스](sources.md)를 선택하거나 [사본 편집](spaces.md)을 연습하세요.
