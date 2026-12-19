# 데모 실행

Git과 Go 1.27.5 이상이 필요합니다. Go 실행 파일에 뷰어가 포함되어 있습니다.
데모는 가짜 데이터로 구성돼 있어 클라우드 계정, GitHub CLI, AI 클라이언트 없이 실행할 수 있습니다.

```bash
git clone https://github.com/catchmeif404/infrawalk.git
cd infrawalk
go run ./cmd/infrawalk serve examples/demo
```

터미널에 출력된 주소를 엽니다. 기본 주소는 `http://127.0.0.1:4310`입니다.
데모에 표시되는 Cloudflare Queues 권한 경고는 수집이 일부 누락된 상황을 보여주는 예시입니다.

## 주문 처리 경로 따라가기

1. `/`를 누르고 **Store API**를 검색한 뒤 Enter를 누릅니다.
2. 오른쪽 패널에서 **Order queue**를 선택합니다. API가 주문을 보내고 **Order worker**가 읽는 흐름을 확인합니다.
3. **비교**를 누릅니다. **Order worker**가 **Core cluster**에서 **Batch cluster**로 옮겨진 것을 확인합니다.

![Batch cluster로 이동한 Order worker](../../images/compare-ko.png)

## CLI 설치

Ctrl+C로 데모 서버를 종료합니다.

저장소 루트에서 CLI와 수집기 플러그인 3개를 설치합니다. Go 실행 파일 설치 경로(`GOBIN`, 기본 설정에서는
`$HOME/go/bin`)가 `PATH`에 포함되어 있어야 합니다.

```bash
go install ./cmd/...
infrawalk --version
```

[데이터 소스](sources.md)를 선택하거나 [사본 편집](spaces.md)을 연습하세요.
