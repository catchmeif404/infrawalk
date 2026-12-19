# infrawalk 설계 (v0, 2026-12-16 승인)

> HCL로 인프라를 적고, AWS를 읽기 전용으로 동기화해 '현재 구성'을 3D 탐색 지도로 보여 주는 오픈소스 도구.
> 라이선스 Apache-2.0 · 저장소 `catchmeif404/infrawalk` · 파일 확장자 `*.iw`

## 1. 무엇을 하는가

```
 AWS 계정 ──(읽기 전용: SSO 프로필 / GitHub OIDC)──▶ infrawalk sync ──▶ observed/*.iw   (자동 생성, 매번 덮어씀)
                                                                              │
 사람이 쓰는 *.iw (이름·묶음·메모·목표) ────────────────────────────────────┤ id로 연결
                                                                              ▼
                                      infrawalk validate / plan / serve / mcp
                                                                              │
                                                     3D 탐색 화면 (읽기 전용) ◀┘
```

- 실시간 감지는 하지 않습니다. `terraform plan`처럼 주기적으로 다시 읽고 비교합니다(로컬 수동 실행 또는 CI 스케줄).
- 웹 화면은 기본이 보기 전용입니다. 고치는 일은 HCL 파일을 직접 고치거나 MCP로 합니다. `serve --edit`로 띄우면(루프백 주소만, 실행마다 열쇠) 화면에서 사람이 쓴 파일만 고칠 수 있습니다(observed·클라우드는 그대로, docs/EDIT.md, 2026-12-18).
- AWS에는 `Describe*`/`List*`/`Get*` 계열만 부릅니다. 만들기·고치기·지우기 API는 코드에 들어가지 않으며, 테스트가 이를 검사합니다(§7).

## 2. 언어·라이브러리 선택

| 영역 | 선택 | 이유 |
| --- | --- | --- |
| 본체(CLI·해석기·수집기·서버·MCP) | **Go 1.27** | HCL 공식 구현(`hashicorp/hcl/v2`)이 Go입니다. 파일·줄·칸이 담긴 진단(`hcl.Diagnostic`)과 스키마 디코딩(`gohcl`/`hcldec`)을 그대로 쓸 수 있습니다. 바이너리 하나로 배포되고(brew·GitHub Releases), 뷰어도 `go:embed`로 함께 넣습니다 |
| HCL 해석 | `github.com/hashicorp/hcl/v2` (+ `hclsyntax`, `gohcl`) | Terraform·Packer·Nomad와 같은 파서를 씁니다. 문법은 새로 만들지 않고 블록 스키마만 정의합니다 |
| HCL 쓰기 | `hcl/v2/hclwrite` | `sync`가 observed 파일을 쓰고, MCP가 사람 파일을 고칠 때 주석·순서·형식을 보존합니다 |
| 값 타입 | `github.com/zclconf/go-cty` | HCL 값 모델(hcl/v2의 의존성) |
| AWS | `aws-sdk-go-v2` (`config.LoadDefaultConfig`) | SSO 프로필, `AWS_ROLE_ARN`+`AWS_WEB_IDENTITY_TOKEN_FILE`(OIDC)을 SDK가 바로 처리하므로 키를 다루는 코드가 필요 없습니다 |
| CLI | `github.com/spf13/cobra` | 하위 명령·도움말·자동 완성 |
| MCP | `github.com/modelcontextprotocol/go-sdk` (공식, v1.9) | stdio 서버 |
| 뷰어 | **TypeScript + three.js + Vite** | 빌드 결과(`internal/serve/dist`)를 Go 바이너리에 포함합니다. 상자 배치 계산은 사내 프로토타입의 선반식 배치를 옮겨 와 TS로 다시 씁니다(사용 허락 받음) |
| 테스트 | Go `testing` + golden 파일, 뷰어는 Vitest | 해석기 오류 메시지는 golden 파일로 고정 |

선택하지 않은 안: **Node/TS 단독**. JS에는 위치 정보가 담긴 진단을 주는 성숙한 HCL2 파서가 없습니다(`@cdktf/hcl2json` WASM은 JSON 변환만 합니다). 위치가 나오는 오류 메시지가 요구 사항이라 Go로 정했습니다.

**필요한 준비**: 이 Mac에 Go가 없습니다. `brew install go`(1.27.5)가 필요합니다.

## 3. 파일 나누기

| 파일 | 누가 쓰나 | 내용 |
| --- | --- | --- |
| `observed/<account>.<region>.iw` | `infrawalk sync`만 씀(매번 통째로 덮어씀, 첫 줄에 `DO NOT EDIT`) | AWS에서 읽은 리소스와 추정한 연결. 블록 이름표는 ID |
| `*.iw`(사람) | 사람·MCP | 친근한 이름, 묶음(`system`), 메모(`note`), 손으로 적는 리소스(AWS 밖 것), 목표(`target`), 수집 설정(`source`) |
| `.infrawalk/` | 도구 | 캐시. git에 넣지 않음 |

**연결 규칙**: 사람 파일의 리소스 블록에 `id`가 있으면, 같은 ID를 가진 observed 리소스와 **합쳐집니다**(사람 값이 화면 이름·묶음·메모를 덮고, 관측값은 관측값대로 남음). `sync`는 observed 폴더만 덮어쓰므로 사람이 쓴 내용은 그대로 남습니다.

- `id`가 없는 사람 블록 = 손으로 적은 리소스(Cloudflare, GitHub, 아직 sync하지 않은 것 등)
- `id`가 있는데 observed에 없음 = `plan`에 "AWS에서 사라짐"으로 나옵니다
- observed에만 있음 = 화면에는 AWS 이름으로 나오고, `plan`에서 "이름 안 붙음"으로 셉니다(정보 수준)

수집 파일에는 리소스 ID, 도메인, 네트워크 구성 등 민감할 수 있는 정보가 포함됩니다. 팀의 접근 범위를 확인한 비공개 저장소에서 파일을 검토한 뒤 변경 이력을 관리합니다.

## 4. 블록 스키마 초안

모든 리소스 블록의 형식: `<종류> "<이름>" { ... }`. 이름은 종류 안에서 고유합니다(`[a-z0-9][a-z0-9_-]*`). 참조는 Terraform처럼 `vpc.main`, `cluster.core` 형식의 식(traversal)이고, observed 안에서는 ID 문자열로 가리킵니다.

### 4.1 공통 속성 (모든 리소스)

| 속성 | 타입 | 설명 |
| --- | --- | --- |
| `id` | string | ARN 또는 리소스 ID. observed와 연결하는 열쇠 |
| `title` | string | 화면에 보일 이름 |
| `system` | ref(system) | 속한 묶음 |
| `tags` | map(string) | 자유 태그 |

### 4.2 리소스 블록

| 블록 | 놓이는 곳(부모) | 주요 속성 |
| --- | --- | --- |
| `account` | 최상위 | `aws_account_id`, `alias`, `regions` |
| `vpc` | `account` | `cidr`, `region` |
| `subnet` | `vpc` | `cidr`, `az`, `internet` (bool: 라우팅 테이블에 IGW 경로가 있으면 true), `nat` (ref(nat), 사설 서브넷의 나가는 길) |
| `nat` | `subnet` | `public_ips` (list) |
| `security_group` | `vpc` | `inbound { protocol, ports, from = ref(security_group) \| cidr = "…", description }` (여러 개) |
| `load_balancer` | `subnet`(여러 개: `subnets = [...]`) | `scheme`(internet-facing/internal), `listener { port, protocol, rule { host, path, forward = ref(service) } }` |
| `cluster` | `vpc` | `engine`(ecs) |
| `service` | `cluster` | `subnets`, `security_groups`, `image`, `desired`, `task_role`, `execution_role`(역할 **이름**), `secrets`(시크릿 **이름** 목록) |
| `database` | `subnets` | `engine`, `version`, `class`, `security_groups`, `public` (bool) |
| `cache` | `subnets` | `engine`, `version`, `node_type`, `security_groups` |
| `bucket` | `account`(VPC 밖) | `region`, `public_access_blocked` (bool) |
| `dns_record` | `account` | `zone`, `record`, `type`, `points_to` (ref), `value` (문자열) |
| `role` | `account` | IAM 역할 이름, `trusted_by`(서비스·OIDC 공급자 이름) |
| `external` | 최상위 | 수집기가 없는 바깥 것(GitHub, 인터넷 등). 손으로 적음 |
| `project` | `account` | 상자. Supabase 프로젝트 같은 묶음. `platform`, `region`, `status`, `url` |
| `service` | `cluster`·`project` 중 하나 | ECS 서비스 또는 Railway 서비스 같은 오래 도는 컨테이너. `platform`, `image`, `region`, `status`, `routes` 추가 |
| `function` | `project`·`account`·`cluster` 중 하나 | Cloudflare Worker·Pages, Supabase Edge Function 등. `platform`, `runtime`, `routes`, `secrets`(이름만) |
| `kv` | `project`·`account` 중 하나 | 키-값 저장소(Workers KV 등) |
| `queue` | `project`·`account`·`vpc` 중 하나 | 큐 |
| `resource` | `account`·`project`·`vpc`·`subnet`·`cluster` 중 하나 | 그 밖의 모든 리소스. sync가 목록으로만 읽음(`type` 예: `cloudfront:distribution`, `region`) |

`account`에는 `provider`(aws·cloudflare·supabase …, 없으면 aws)가 있습니다. `database`·`cache`는 `vpc`·`project`·`account` 중 **하나**에, `bucket`은 `account`·`project` 중 하나에 놓입니다(2026-12-16 플러그인용으로 넓힘). 두 개를 동시에 적으면 오류입니다. `platform`은 어느 제품인지(예: `d1`, `r2`, `cloudflare-workers`) 적습니다.

부모는 속성으로 적습니다(`vpc = vpc.main`, `cluster = cluster.core`). 화면의 상자 안의 상자(계정 ⊃ VPC ⊃ 서브넷 ⊃ 클러스터 ⊃ 서비스)는 이 부모 관계로 만듭니다.

### 4.3 관계·사람용 블록

```hcl
connection "api-to-db" {
  from = service.api
  to   = database.main
  kind = "sql"            # http | sql | cache | s3 | queue | dns | deploy | secret | network_allow
  via  = "manual"         # 직접 확인한 SQL 연결. 접근 허용은 network_allow로 구분합니다.
  note = "읽기 전용 복제본은 아직 없음"
}

system "store" {
  title = "Store"
  color = "#2F6BEB"
}

note "callback" {
  on   = service.api       # 어느 리소스에 붙는 메모인지
  text = "결제사 콜백은 /pg/callback 으로만 들어옵니다."
}
```

### 4.4 목표 구성(`target`)

현재 위에 얹는 오버레이입니다. 화면에서 현재/목표를 바꿔 볼 수 있습니다.

```hcl
target "split-cache" {
  title = "캐시 분리 (2027 Q1)"

  remove = [cache.legacy]                # 목표에서 없어짐 (취소선)

  move {                                  # 다른 상자로 옮김 (to의 종류는 그 리소스의 부모 종류여야 함)
    resource = service.worker
    to       = cluster.batch
  }

  cluster "batch" {                       # 목표에서 새로 생김 (노란 상자)
    vpc = vpc.main
  }

  connection "worker-to-cache" {
    from = service.worker
    to   = cache.sessions
    kind = "cache"
  }
}
```

### 4.5 수집 설정(`source`)과 프로젝트 설정

```hcl
infrawalk {
  observed_dir = "observed"
}

source "aws" "prod" {
  profile = "demo-readonly"            # 로컬: SSO 프로필 이름 (값은 ~/.aws/config에)
  regions = ["ap-northeast-2", "us-east-1"]
  # role_arn = "arn:aws:iam::111122223333:role/infrawalk-readonly"  # 선택: 프로필 대신 맡을 역할
  # CI: 이 블록을 그대로 두고 GitHub Actions가 OIDC로 역할을 맡습니다(§6).
}
```

자격 증명 값(키·토큰)을 적는 속성은 스키마에 없습니다. 적으면 검증에서 오류가 납니다.

`aws` 말고 다른 `source` 종류는 플러그인입니다(§15). 플러그인 source에는 토큰이 든 **환경 변수 이름**(`token_env`)과 `config`(문자열 맵)만 적습니다.

```hcl
source "cloudflare" "edge" {
  token_env = "CLOUDFLARE_API_TOKEN"   # 값이 아니라 이름. 값을 적으면 오류
  config = {
    account_id = "0123456789abcdef0123456789abcdef"
  }
}
```

### 4.6 예시: 사람이 쓰는 파일과 observed가 합쳐지는 모습

```hcl
# observed/111122223333.ap-northeast-2.iw  (sync가 씀)
service "arn:aws:ecs:ap-northeast-2:111122223333:service/core/api" {
  cluster         = "arn:aws:ecs:ap-northeast-2:111122223333:cluster/core"
  task_role       = "demo-api-task"
  secrets         = ["demo/api/db-password"]   # 이름만
  security_groups = ["sg-0a1b2c3d4e5f60718"]
}

# store.iw  (사람이 씀)
service "api" {
  id = "arn:aws:ecs:ap-northeast-2:111122223333:service/core/api"
  title  = "Store API"
  system = system.store
}
```

## 5. 해석기와 `validate`

1. 디렉터리의 `*.iw`과 `observed/*.iw`을 `hclparse`로 읽습니다(문법 오류는 HCL이 위치와 함께 알려 줌).
2. 블록 스키마(`hcl.BodySchema`)로 알 수 없는 블록·속성, 빠진 필수 속성, 타입 오류를 잡습니다.
3. 참조 해석: `vpc.main` 같은 식을 `hcl.AbsTraversalForExpr`로 읽어 없는 대상, 잘못된 종류(예: `vpc = subnet.a`), 부모 순환을 잡습니다.
4. `id` 중복, 같은 종류 안의 이름 중복을 잡습니다.
5. 비밀값 검사: 모든 문자열 값에 패턴 검사(아래). 걸리면 오류입니다.

출력 예:

```
Error: Unknown reference
  on store.iw line 12, in service "api":
  12:   cluster = cluster.cor
  No cluster named "cor". Did you mean "core"?
```

`--format json`으로 CI·MCP가 읽기 좋은 진단을 냅니다. 종료 코드: 0 성공, 1 오류.

### 비밀값 차단

AWS 액세스 키 ID 전체(`AKIA…`/`ASIA…`), 40자 시크릿 형태, 개인 키, GitHub·Slack 토큰, JWT, 서명된 URL(`X-Amz-Signature`) 패턴을 막습니다(사내 프로토타입의 목록을 가져와 Go로 옮김). 키 ID는 앞 8자까지만 둘 수 있습니다. `sync`는 쓰기 직전에 같은 검사를 하고, 걸리면 파일을 쓰지 않습니다.

## 6. `sync` (AWS 수집기, 2단계)

- 범위: VPC·서브넷(라우팅 테이블로 공개/사설 판정)·NAT·보안 그룹·RDS·ECS(서비스·태스크 정의·역할 이름·시크릿 이름)·ALB(리스너 규칙 → 대상 그룹 → 서비스)·ElastiCache·S3·Route 53·IAM 역할 이름.
- 연결 추정: 보안 그룹 참조(A의 SG가 B의 inbound에 있음), NAT 공인 IP 허용, ALB 규칙, DNS 레코드가 가리키는 대상.
- 자격 증명: 로컬은 `--profile`(SSO), CI는 GitHub Actions OIDC로 읽기 전용 역할을 맡습니다(`aws-actions/configure-aws-credentials` 또는 SDK 환경 변수). 저장소에 `docs/aws/readonly-policy.json`(필요한 Describe/List/Get 권한)과 OIDC 신뢰 정책 예시, 매일 sync하고 `plan` 결과를 PR로 올리는 워크플로 예시를 둡니다.
- 시크릿은 이름만, 키 ID는 앞 8자까지만 기록합니다.
- 목록 수집(2026-12-16): 깊게 읽지 않는 나머지 리소스는 Resource Explorer(리전 기본 보기가 있을 때, 전부) 또는 태그 API(태그 붙은 것만)로 목록만 읽습니다. Lambda는 `function`, SQS는 `queue`, DynamoDB는 `database`, 나머지는 `resource`로 계정 상자에 둡니다. 스냅샷·로그 그룹·태스크 정의 같은 잡음과 이미 깊게 읽은 종류는 뺍니다.
- 설정에서 연결 찾기(2026-12-16): Lambda(VPC 위치·환경 변수·트리거), API Gateway 연동, CloudFront 원본을 깊게 읽고, ECS·Lambda 환경 변수 값이 알려진 리소스(큐 URL·테이블·버킷 이름·DB/캐시/ALB 호스트·ARN)와 맞으면 연결로 둡니다(`via = "env"`, 근거는 변수 이름만). 이미 같은 두 리소스 사이 연결이 있으면 근거만 덧붙입니다. 찾은 후보는 모든 리소스를 읽은 뒤(목록 수집 포함) 한 번에 맞춥니다.
- 부분 수집(2026-12-18): 한 공급자에서 일부(권한 없는 제품·리전)를 못 읽으면 나머지는 쓰고, 못 읽은 목록을 `observed/<계정>.sync.iw`의 `sync_status "<source>" { type, account, skipped }`로 남깁니다. 사람 파일에 쓰면 오류, observed에 있으면 `validate` 경고(Incomplete sync), 뷰어 띠·계정 배지·패널, MCP `overview.incomplete_sources`. 전부 읽은 sync는 이 파일을 만들지 않아 예전 파일이 지워집니다. 값이 바뀌지 않는 한 파일 내용도 같아서 git diff를 어지럽히지 않습니다(시각은 적지 않음).
- 위치와 연결은 사람이나 AI(MCP)가 적습니다. 사람 파일이 `id`로 연결한 리소스에 부모 속성을 적으면 sync가 찾은 부모보다 우선합니다.

## 7. CLI

| 명령 | 하는 일 |
| --- | --- |
| `infrawalk init [dir]` | 지도 폴더와 기본 `infrawalk.iw` 생성. `init railway [dir]`는 Railway 수집 설정도 추가 |
| `infrawalk validate [dir]` | 문법·스키마·참조·비밀값 검사 |
| `infrawalk sync [--source prod]` | AWS를 읽어 observed 파일을 덮어씀 |
| `infrawalk plan [--refresh]` | 사람 HCL·메모 vs 마지막 observed 비교. `--refresh`는 AWS를 새로 읽어 메모리에서 비교(파일은 안 씀). 바뀐 점이 있으면 종료 코드 2 (`terraform plan -detailed-exitcode`와 같음) |
| `infrawalk serve [--addr 127.0.0.1:4310]` | 읽기 전용 웹 뷰어. 파일이 바뀌면 화면이 다시 그려짐(SSE) |
| `infrawalk mcp` | stdio MCP 서버 |

`plan` 출력 예:

```
  - service.worker      id not found in AWS (removed?)
  ~ database.main       engine_version 16.4 → 16.6
  ! note.callback       points at service.old, which no longer exists
  + 3 observed resources have no name yet (infrawalk plan --show-unnamed)
```

**읽기 전용 보장**: `internal/collect/aws` 안에서 AWS 클라이언트 메서드 호출을 모두 찾아 `Describe`/`List`/`Get` 접두어만 허용하는 테스트를 둡니다. 새 호출이 이 규칙을 어기면 CI가 실패합니다.

## 8. 뷰어 (`serve`)

- three.js 3D 탐색: VPC 안에 각 서브넷을 공간으로 그립니다. 모든 서비스가 한 서브넷에 속한 클러스터만 그 안에 두며, 여러 서브넷을 쓰거나 위치가 불확실하면 VPC에 둡니다. DNS 레코드와 연결선은 기본 배치에서 제외하고 필요할 때 표시합니다. 누르면 안으로 들어가고(카메라 이동), 연결을 따라갑니다. URL의 `#box=…&sel=…`에 현재 위치와 선택을 기록합니다.
- `T`로 지도와 작업 공간을 순환합니다. 복제한 공간은 현재 지도와 대조해 추가·삭제·이동을 표시합니다. 기존 목표도 읽을 수 있습니다.
- 패널: 보안 그룹 inbound, 역할·시크릿 이름, 메모, 연결 근거(`via`).
- 기본 서버는 `GET`과 `HEAD`를 받습니다. 기본 주소는 127.0.0.1입니다. 루프백 주소에서는 `Host`가 127.0.0.1·localhost·[::1]이 아니면 거절합니다(DNS 리바인딩으로 다른 사이트가 지도를 읽지 못하게).
- `--edit`일 때만 `POST /api/edit`를 받습니다: 열쇠 헤더, `Host`·`Origin`, JSON, 64KB, 파일 버전(바뀌었으면 409)을 검사하고 한 번에 하나씩 `internal/edit`로 고칩니다(docs/EDIT.md).
- `--edit`에서 `POST /api/github`는 로컬 GitHub CLI로 비공개 저장소의 지도 파일을 관리합니다. 원격 이력에서 가져온 지도는 별도 폴더에서 엽니다.
- PNG 내보내기와 읽기 전용 JSON 교환은 브라우저에서 처리합니다. [사용 가이드](ko/guide/export.md)
- 화면 문구는 영어·한국어 두 가지입니다.

### 연결 추론 범위

엔드포인트·리스너 규칙·바인딩 등 설정에서 확인한 의존성과 보안 그룹·NAT의 접근 허용을 구분합니다.
시크릿 내부에만 있는 접속 주소는 확인할 수 없습니다. [연결 정확도 유지하기](aws/README.md#연결-정확도-유지하기)

### 큰 지도 (2026-12-18)

- 아이콘은 종류·색마다 한 번 만들고(부품은 재질별로 합침) 노드마다 복사해 모양을 공유합니다. 재질만 노드마다 따로 둡니다(흐리게 하기 때문).
- 그림자는 지도를 만들 때 한 번만 그리고, 화면은 카메라·초점·투명도가 바뀔 때만 다시 그립니다.
- 보이는 연결이 150개를 넘으면 두 끝이 처음 갈라지는 상자 단위로 묶어 굵은 선과 개수로 보여 줍니다. 리소스를 고르거나 마우스를 올리면 그 리소스의 연결은 하나씩 보입니다.
- 측정(리소스 1,376·연결 1,600 가짜 지도): 한 장 그리는 시간 40ms → 11~17ms, 메모리 559MB → 120MB.

## 9. MCP 서버 (`infrawalk mcp`)

`--read-only`에서는 `overview`, `list_resources`, `get_resource`, `validate`, `list_spaces`만 등록합니다.
아래는 전체 권한으로 실행했을 때의 도구입니다. [설정 예시](ko/guide/mcp.md)

| 도구 | 하는 일 |
| --- | --- |
| `overview` | 계정·VPC·개수, 이름 안 붙은 리소스, 목표 요약 |
| `list_resources` / `get_resource` | 거르기 / 한 리소스의 합쳐진 값·연결·메모 |
| `annotate` | 사람 파일에 `id` 블록을 만들거나 `title`·`system`·`in`(놓일 상자)을 고침(`hclwrite`로 주석 보존) |
| `add_note` | 메모 추가 또는 수정 |
| `connect` | 손으로 적는 연결(`via = "manual"`, 근거는 `note`). 값을 평범한 글자로 받아 AI가 따옴표를 틀리지 않게 함 |
| 프롬프트 `complete_map` | 목록만 읽은 리소스를 설정·IaC·문서 근거로 이름 짓고·놓고·잇게 하는 작업 순서. 근거가 없으면 메모만 남김 |
| `upsert_block` / `remove_block` | 직접 작성한 블록 편집·삭제 |
| `list_spaces` / `new_space` | 작업 공간 조회·생성 |
| `add_move` | 기존 목표의 이동 설정 |
| `validate` / `plan` / `sync` | CLI와 같음 |

MCP는 사람 파일만 고칩니다. observed 파일은 `sync`만 씁니다.

## 10. 디렉터리 구조

```
infrawalk/
  cmd/infrawalk/main.go          CLI 진입점 (cobra)
  internal/
    lang/                        블록 스키마, 파일 읽기, 디코딩, 참조 해석 → 진단
    model/                       표준 모델(리소스·연결·메모·목표), observed+사람 파일 합치기
    secrets/                     비밀값 패턴 검사
    validate/                    validate 명령 로직
    collect/aws/                 sync 수집기 (서비스별 파일), connections.go = 연결 추정
    observed/                    observed HCL 쓰기 (hclwrite)
    plan/                        비교와 출력
    serve/                       HTTP 서버, go:embed 뷰어
    githubmap/                   비공개 저장소의 지도 파일과 이력 관리
    mcpserver/                   MCP 도구
  viewer/                        TypeScript + three.js + Vite → viewer/dist
  examples/demo/                 가짜 데이터 예시 (*.iw, observed/*.iw)
  docs/DESIGN.md, docs/LANGUAGE.md, docs/aws/
  testdata/                      해석기 golden 파일 (정상·오류 사례)
  LICENSE (Apache-2.0), NOTICE, README.md (EN·KO)
```

## 11. 회사 데이터 차단

- 예시는 모두 가짜입니다: 계정 ID `111122223333`(AWS 문서용 예시 번호), 사설 IP, `demo-*` 이름만 씁니다.
- 사내 프로토타입에서 가져오는 것은 코드(배치 알고리즘·비밀값 패턴)뿐이고, `data/` 폴더는 열지 않습니다.
- 이 저장소의 `.gitignore`는 `examples/` 밖의 `observed/`와 `*.iw`을 모두 막습니다. 실제 계정은 이 저장소 밖 폴더(사용자의 인프라 저장소)에서 sync합니다.
- 공개 전에 `gitleaks` 등으로 기록 전체를 한 번 훑습니다.

## 12. 단계

| 단계 | 내용 | 완료 기준 |
| --- | --- | --- |
| **1 (완료 2026-12-16)** | HCL 해석기 + 블록 스키마 + 예시 HCL + `validate` | `infrawalk validate examples/demo` 통과, 오류 사례 20개 golden 테스트 통과 |
| **2 (완료 2026-12-16)** | `sync`(AWS 수집기) + observed 쓰기 + 읽기 전용 테스트 + IAM 정책·OIDC 예시 | 가짜 AWS 응답으로 observed 생성·validate 통과, 정책-코드 일치 테스트. 실제 계정 시험은 개인 테스트 계정이 생기면 |
| **3 (완료 2026-12-16)** | `plan` | 드리프트·빠진 이름·깨진 메모 golden 테스트, 종료 코드 2, 매일 plan→PR 워크플로 예시 |
| **4 (완료 2026-12-16)** | `serve` + 뷰어 | 예시 데이터로 탐색·선택·현재/목표 전환을 브라우저에서 확인, 배치·목표 장면·읽기 전용·변경 알림 테스트 |
| **5 (완료 2026-12-16)** | `mcp` | 주석 보존·되돌리기·비밀값 거부·observed 보호 테스트, 메모리 안 전송으로 도구 호출 테스트, stdio 실행 확인 |
| 6 (준비 완료 2026-12-16) | 공개 준비 | README(EN·KO)·CONTRIBUTING·SECURITY·CHANGELOG, gitleaks 기록 전체 검사(문서용 예시 키 1건만, 허용 처리), 공개 후에만 도는 CI·태그 릴리스(goreleaser) |

## 15. 플러그인 (2026-12-16)

AWS 말고 다른 곳(Cloudflare, Supabase …)은 **별도 실행 파일 플러그인**(`infrawalk-plugin-<종류>`, kubectl·git 플러그인 방식)이
읽습니다. 본체가 `describe`·`collect`를 부르고 JSON으로 주고받으며, 플러그인은 본체의 **공통 종류**(account·project·function·
database·cache·kv·queue·bucket·dns_record·connection)로 블록을 돌려줍니다. 그래서 플러그인이 없어도 validate·뷰어가 그대로 동작합니다.
GitHub OIDC로 토큰 없이 인증하는 방법은 Cloudflare·Supabase 모두 아직 공식으로 없어서, 읽기 전용 토큰을 **환경 변수**로 받습니다
(블록에는 이름만). 규약: `docs/PLUGINS.md`, SDK: `plugin/`, 실행기: `internal/pluginrun`.

## 13. 정한 것 (2026-12-16)

1. Go 1.27을 설치해 씁니다.
2. observed 블록 이름표는 ID(ARN 또는 리소스 ID)입니다. 이름은 사람이 쓰는 파일에서 붙입니다.

## 14. 1단계에서 정한 세부 규칙

- **참조**: 사람 파일은 `kind.name` 또는 ID 문자열을 쓸 수 있고, observed 파일은 ID 문자열만 씁니다.
- **없는 대상**: `kind.name`이 없으면 오류(비슷한 이름 제안), ID 문자열이 없으면 경고입니다(아직 sync하지 않은 리소스일 수 있음).
- **부모**: 부모가 필요한 종류(서브넷·클러스터·서비스 등)는 합친 뒤에도 부모가 없으면 오류입니다. 단 `id`가 있는데 observed에 아직 없으면 경고("Not placed yet")입니다.
- **observed 파일**: `system`·`note`·`target`·`source`·`infrawalk` 블록과 `id` 속성, `kind.name` 참조를 쓸 수 없습니다.
- **target**: 안의 리소스는 계획이라 `id`를 가질 수 없고, 현재 있는 이름과 겹치면 오류입니다(`move {}`를 쓰라고 안내).
- **비밀값 오류**는 위치만 알려 주고 해당 줄을 출력하지 않습니다(CI 로그에 값이 남지 않게).
- **40자 시크릿 패턴**은 `[A-Za-z0-9/+]` 40자이면서 대문자·소문자·숫자가 섞인 경우만 잡습니다(긴 경로 오탐 방지, `KEY=값` 형태도 잡음).
