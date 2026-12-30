<p align="center">
  <img src="docs/images/hero-ko.png" width="100%" alt="infrawalk — 클라우드 인프라를 3D 지도로 탐색하세요.">
</p>

<p align="center">
  <a href="https://catchmeif404.com/infrawalk/"><strong>웹 데모</strong></a> ·
  <a href="#데모-실행"><strong>빠른 시작</strong></a> ·
  <a href="#내-인프라로-시작하기">클라우드 연결</a> ·
  <a href="#벤치마크">벤치마크</a> ·
  <a href="docs/README.ko.md">사용 가이드</a> ·
  <a href="docs/ko/guide/cli.md">CLI</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <a href="https://github.com/catchmeif404/infrawalk/releases/latest"><img alt="GitHub release" src="https://img.shields.io/github/v/release/catchmeif404/infrawalk?style=flat-square"></a>
  <a href="LICENSE"><img alt="Apache 2.0" src="https://img.shields.io/badge/License-Apache_2.0-2F6BEB?style=flat-square"></a>
  <a href="go.mod"><img alt="Go 1.27.5+" src="https://img.shields.io/badge/Go-1.27.5%2B-1B2430?style=flat-square"></a>
  <a href="docs/ko/LANGUAGE.md"><img alt="HCL" src="https://img.shields.io/badge/Maps-HCL-1B2430?style=flat-square"></a>
  <a href="docs/ko/guide/mcp.md"><img alt="MCP" src="https://img.shields.io/badge/MCP-supported-2F6BEB?style=flat-square"></a>
</p>

**AWS·Cloudflare·Supabase·Railway를 하나의 로컬 3D 지도에**

[**설치 없이 3D 데모 열기 →**](https://catchmeif404.com/infrawalk/) · [로컬 설치](#데모-실행)

Cloudflare Pages 웹사이트에서 AWS의 API까지 연결을 따라가 보세요. Supabase와 Railway 리소스도 같은 지도에 모으고, 연결 근거를 확인한 뒤 빠진 관계는 HCL로 추가할 수 있습니다.

**기본 설정에서는 지도 데이터가 내 컴퓨터에만 남습니다.** infrawalk는 지도 파일을 로컬에 저장하고 뷰어를 내 컴퓨터에서 실행합니다. 지도를 infrawalk 서버로 전송하지 않습니다. [외부와 통신하는 경우](#보안과-개인정보)

![World에서 네트워크 공간을 펼치고 큐의 영향 범위와 변경안을 확인하는 과정](docs/images/walk-ko.gif)

[정지 화면 보기](docs/images/compare-ko.png) · [데모 파일 살펴보기](examples/demo)

## 데모 실행

**브라우저에서 바로 체험** · [가상 스토어 지도](https://catchmeif404.com/infrawalk/)에서 **Store API → Order queue → 비교** 순서로 눌러 보세요. Order worker는 어느 클러스터로 옮겨졌나요? 로그인이나 클라우드 계정이 필요 없습니다. 웹 데모는 예제 데이터만 표시하며 사이트 방문 통계에는 Cloudflare Web Analytics를 사용합니다. 실제 인프라는 아래 방법으로 설치해 로컬에서 탐색하세요.

**Homebrew · macOS와 Linux**

```bash
brew install catchmeif404/tap/infrawalk
infrawalk demo
```

**Windows, macOS, Linux** · [릴리스 파일](https://github.com/catchmeif404/infrawalk/releases/latest)을 내려받아 실행 파일 4개를 같은 폴더에 풀고 해당 폴더를 PATH에 추가합니다. `infrawalk demo`를 실행하세요. Windows PowerShell에서는 압축을 푼 폴더에서 `.\infrawalk.exe demo`로 시작할 수 있습니다.

**Go 1.27.5 이상** · `go install github.com/catchmeif404/infrawalk/cmd/...@latest`로 CLI와 플러그인 3개를 설치하고 Go 실행 파일 폴더를 PATH에 추가합니다.

데모는 사용 가능한 로컬 포트에서 브라우저를 엽니다. 가짜 데이터를 사용하므로 클라우드 계정이 필요 없습니다. 자동으로 열지 않으려면 `infrawalk demo --no-open`을 실행한 뒤 출력된 주소를 사용하세요. Cloudflare Queues 권한 경고는 수집이 일부 누락된 상황을 보여 주는 예시입니다.

### 워커가 옮겨 간 클러스터를 찾아보세요

1. `/`를 누르고 **Store API**를 검색한 뒤 Enter를 누릅니다.
2. 오른쪽 패널에서 **Order queue**를 선택하고 연결 항목 위에 마우스를 올려 보세요. 어느 쪽이 변수에서 발견한 연결이고, 어느 쪽이 사람이 기록한 연결일까요?
3. **비교**를 누르고 **옮김**에서 **Order worker**를 찾으세요.

> **작은 화면에서 비교가 가려진다면** 오른쪽 패널의 ×를 누르고 왼쪽 작업 공간 목록을 접은 뒤 **비교**를 누르세요. 변경 목록이 다시 열립니다.

<details>
<summary>정답과 근거 확인하기</summary>

Store API는 [ORDERS_QUEUE_URL](examples/demo/observed/111122223333.ap-northeast-2.iw#L236-L242) 변수로 큐를 참조합니다. 워커가 큐에서 주문을 읽는다는 사실은 [개발자가 HCL로 기록](examples/demo/store.iw#L114-L120)했습니다. 변경안에서 워커는 **Core cluster**에서 **Batch cluster**로 이동합니다.

</details>

**내 환경에서 확인하기** — 직접 관리하는 테스트 환경에서 [공급자 하나를 연결](docs/ko/guide/sources.md)하고 이미 알고 있는 의존성 하나가 지도에 보이는지 확인해 보세요.

[GitHub Discussions에 사용 경험 남기기](https://github.com/catchmeif404/infrawalk/discussions/45) · [오류 제보](https://github.com/catchmeif404/infrawalk/issues/new?template=bug.yml). 어느 단계까지 됐는지, 어디서 막혔는지만 알려 주세요. 실제 지도, 캡처, 로그는 올리지 마세요.

## 현재 구성에서 변경안까지

### World에서 공간 탐색하기

[World 열기](https://catchmeif404.com/infrawalk/world/)에서 **Main VPC**를 선택한 뒤 **층 펼치기**로 서브넷과 클러스터를 분리해 보세요. [Order queue 영향 범위](https://catchmeif404.com/infrawalk/world/#sel=queue.orders&impact=1)에서는 직접·간접 의존 관계를 확인합니다. 설정에 따른 예상 범위이므로 실제 장애 발생 여부는 따로 확인하세요. 로컬 설계를 편집하거나 작업 공간을 비교하려면 **Map**으로 돌아가세요.

### 실시간 연결 보기

v0.3.0에 추가됐습니다. 관측 데이터를 `infrawalk serve --live`로 넘기고 **World**에서 **실시간**을 누르세요. 리소스 위치는 그대로이고, 관측된 연결은 점선으로 나타났다가 마지막 관측 후 60초가 지나면 사라집니다. 최근 관측이 없는 피어와 한 방향으로만 관측된 연결은 패널에서 확인할 수 있습니다.

![가상 밸리데이터 사이의 실시간 연결을 점선으로 표시하고, 조용한 피어와 한 방향 연결을 목록으로 보여 주는 화면](docs/images/live-ko.png)

노드 로그, flow log, 메시 텔레메트리는 한 줄에 JSON 하나인 형식으로 직접 바꿔야 합니다. infrawalk가 로그를 수집하지는 않습니다. 저장소를 복제한 폴더에서 가상의 gossip 네트워크로 시험해 보세요.

```bash
go run ./examples/p2p/simulate | go run ./cmd/infrawalk serve examples/p2p --live - --live-ttl 15s
```

[입력 형식과 화면 읽는 법](docs/ko/guide/live.md)

### 연결 경로 따라가기

**Store API**를 선택하면 연결된 DB, 캐시, 큐가 보입니다. **Order queue**를 선택하면 주문을 보내는 서비스와 읽는 서비스를 함께 볼 수 있습니다.
연결 항목에 마우스를 올려 엔드포인트, 라우팅 규칙, 직접 작성한 메모를 확인하세요.
Cloudflare Pages의 API 호스트에서 AWS 로드 밸런서 규칙을 거쳐 ECS 서비스까지 따라갈 수도 있습니다. [연결 근거 읽기](docs/ko/guide/explore.md)

### 사본에서 편집하고 비교하기

지도 폴더에서 `infrawalk serve --edit`을 실행합니다. 출력된 전체 주소를 열고 `E`를 누른 뒤
**+ 작업 공간 → 현재 지도 복제**를 선택하세요. 새 서비스를 클러스터에 끌어 놓거나 기존 워커를 옮길 수 있습니다.
[임시 사본으로 연습하기](docs/ko/guide/spaces.md)

| Core cluster에 서비스 추가 | 데모의 변경안 비교 |
| --- | --- |
| ![팔레트에서 서비스 끌어 놓기](docs/images/edit-ko.gif) | ![추가 3건, 없앰 1건, 옮김 1건](docs/images/compare-ko.png) |

### 지도 공유와 AI 연결

| [GitHub](docs/ko/guide/github.md) | [MCP](docs/ko/guide/mcp.md) |
| --- | --- |
| 비공개 저장소에서 변경 이력을 검토하고 이전 버전을 로컬 사본으로 엽니다. | 조회 전용으로 연결한 뒤 어떤 서비스가 큐를 사용하는지 질문하세요. |
| ![가상 커밋을 사용한 지도 이력 예시](docs/images/ko-github.png) | ![예시 경로를 사용한 Codex 조회 전용 설정](docs/images/ko-mcp.png) |

화면의 커밋 이력과 경로는 예시입니다. 간단한 검토에는 [PNG 또는 읽기 전용 JSON 내보내기](docs/ko/guide/export.md)를 사용하세요.

## 동작 방식

![읽기 전용 수집기가 로컬 HCL 파일을 만들고 뷰어, GitHub, MCP에서 활용하는 흐름](docs/images/flow-ko.png)

수집 결과는 `observed/`에 저장됩니다. 이름, 메모와 직접 확인한 연결은 별도 `*.iw` 파일에 적어 두면 다음 동기화 후에도 유지됩니다.
작업 공간에서는 별도의 설계안을 만들고 현재 지도와 비교할 수 있습니다.

| 공급자 | 살펴볼 수 있는 항목 |
| --- | --- |
| [AWS](docs/ko/guide/aws.md) | VPC, 서브넷, 로드 밸런서, ECS 서비스, DB, 큐 |
| [Cloudflare](docs/ko/PLUGINS.md#cloudflare) | Pages, Workers, DNS, 스토리지와 큐 바인딩 |
| [Supabase](docs/ko/PLUGINS.md#supabase) | 프로젝트, Postgres DB, Edge Functions, 버킷 |
| [Railway](docs/ko/PLUGINS.md#railway) | 서비스, 도메인, 배포, DB, 캐시 |

## 내 인프라로 시작하기

Ctrl+C로 데모를 종료하고 `infrawalk --version`으로 설치된 버전을 확인합니다.

실제 지도는 소스 저장소 밖에서 관리하세요.

[서비스와 DB를 HCL로 작성](docs/ko/LANGUAGE.md)하거나 [Railway CLI](docs/ko/guide/sources.md#railway-계정을-지도로-보기) 또는 AWS 읽기 전용 프로필로 시작하세요.

### AWS 동기화

소스 저장소 밖에서 실행합니다. 프로필과 리전은 본인 환경에 맞게 바꾸세요.

```bash
infrawalk init my-map
cd my-map
infrawalk connect aws --profile my-readonly --region ap-northeast-2
infrawalk sync
infrawalk serve
```

`connect aws`는 로컬에 수집 설정을 만듭니다. `sync`는 AWS를 조회해 `observed/`의 자동 생성 파일을 갱신합니다.
이름, 메모, 직접 확인한 연결은 별도 `*.iw` 파일에 남습니다. 아래는 데모의 [store.iw](examples/demo/store.iw)에
정의한 큐와 워커가 어떻게 연결되는지 표현한 예입니다.

```hcl
connection "worker_reads_orders" {
  from = queue.orders
  to   = service.worker
  kind = "queue"
  via  = "manual"
  note = "워커가 큐에서 주문을 읽습니다."
}
```

[로컬 설정 파일 검사](docs/ko/guide/cli.md#infer)로 앱을 실행하지 않고 DB·S3 연결 후보를 더 찾을 수 있습니다. Map에서 **지도 품질**을 열면 자동화 비율과 수집 누락을 확인할 수 있습니다.

## 벤치마크

**채점 방법을 보여 주는 가상 예제입니다.** [후보 지도](examples/benchmark/candidate)에 오탐, 잘못 배치한 캐시, 수집 누락을 의도적으로 넣었습니다. [기준 지도](examples/benchmark/reference)와 비교하면 연결 7건이 일치하고 오탐 2건, 누락 1건이 있습니다. 후보 지도의 수동 보완은 채점에서 제외합니다. 이 비율은 실제 운영 환경의 정확도를 보장하지 않습니다.

| 지표 | 예제 결과 | 계산 |
| --- | ---: | ---: |
| 리소스 발견율 | **84.6%** | 11/13 |
| 연결 정밀도 | **77.8%** | 7/9 |
| 연결 재현율 | **87.5%** | 7/8 |
| 연결 F1 | **82.4%** | 14/17 |
| 배치 일치율 | **90.0%** | 9/10 |
| 영향 범위 F1 | **92.9%** | 26/28 |

Go 1.27.5 이상을 설치한 뒤 저장소 루트에서 실행하세요.

```bash
go run ./cmd/infrawalk benchmark examples/benchmark/candidate --reference examples/benchmark/reference
```

[채점 규칙과 버전별 비교](docs/ko/guide/benchmark.md)에서 기준 지도를 준비하는 방법을 확인하세요. 기준 지도가 없으면 자동화 비율만 계산합니다.

## 보안과 개인정보

- **클라우드 읽기 전용** — 지도 편집은 로컬 파일에 반영됩니다. 실제 배포는 기존 배포 도구로 진행하세요.
- **클라우드 조회** — `sync`와 `plan --refresh`는 설정한 공급자의 API에 접속합니다. 설치 후에는 저장한 지도와 데모를 오프라인에서도 탐색할 수 있습니다.
- **선택한 연동** — GitHub에 푸시하면 수집 결과와 작업 공간을 포함한 지도 파일이 선택한 저장소에 올라갑니다. MCP로 연결한 AI 클라이언트는 조회 전용 모드에서도 지도 데이터를 모델 제공자에게 보낼 수 있습니다.
- **접근 범위** — 기본 로컬 주소를 유지하세요. 외부 접속이 가능한 주소로 변경하면 다른 기기에서도 지도에 접근할 수 있습니다. 내보낸 파일을 공유하기 전에는 내부 호스트 이름, 리소스 ID와 메모를 확인하세요.
- **시크릿 참조** — 수집기는 시크릿 이름과 참조를 사용합니다. 인증 값은 HCL에 적지 마세요. DB 주소가 시크릿 안에만 있으면 연결을 찾지 못할 수 있습니다.
- **연결 근거** — 보안 그룹과 NAT 규칙은 허용된 경로를 보여 줍니다. 실제 통신은 운영 로그로 확인하고, 필요하면 `--live`로 지도에 겹쳐 보세요. 관측 데이터는 메모리에만 두며 지도 파일에 저장하지 않습니다.

## 문서

[사용 가이드](docs/README.ko.md) · [HCL 작성법](docs/ko/LANGUAGE.md) · [AWS 연결 정확도](docs/ko/aws/README.md) · [플러그인 개발](docs/PLUGINS.md#protocol-version-1) · [문제 해결](docs/ko/guide/troubleshooting.md)

현재 초기 개발 단계입니다. [변경 이력](CHANGELOG.md) · [기여 방법](CONTRIBUTING.md) · [보안 정책](SECURITY.md)

---

<p align="center"><strong>infrawalk</strong> · <a href="https://github.com/catchmeif404">catchmeif404</a> · <a href="LICENSE">Apache 2.0</a></p>
