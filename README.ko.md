# infrawalk

인프라의 3D 지도입니다. **지금 돌아가는 것**은 클라우드(AWS, Cloudflare, Supabase, Railway …)에서 읽기 전용으로
읽어 오고, **그 의미**(이름, 묶음, 메모, API로는 안 보이는 연결, 앞으로의 변경 계획)는 사람이 HCL로 적어 git에 둡니다.
상자 안의 상자(계정 ⊃ VPC ⊃ 서브넷 ⊃ 클러스터 ⊃ 서비스)로 걸어 다니며 봅니다.

Terraform의 코드는 인프라를 만들고, infrawalk의 코드는 인프라에 대한 지식입니다. Terraform과 함께 써도 되고, 콘솔에서
만들었거나 플랫폼에 배포한 인프라에도 그대로 쓸 수 있습니다.

[English](README.md)

> 상태: 개발 초기입니다. 이 문서의 기능(언어, `validate`, `sync`, `plan`, 3D 뷰어, MCP 서버)은 모두 동작합니다. AWS·Railway·
> Cloudflare 실계정 동기화를 시험했습니다(AWS: 리소스 약 200개 계정, 읽기 전용 프로필, 약 10초). 토큰이나 역할이 못 읽는 부분은
> 경고를 남기고 지도에 표시합니다.

## 특징

- **새 문법이 아니라 HCL.** Terraform과 같은 문법을 쓰고, infrawalk는 자기 블록(`vpc`, `subnet`, `cluster`,
  `service`, `database`, `cache`, `bucket`, `security_group`, `connection` 등)만 정의합니다.
- **빠진 곳은 빠졌다고 보여 줍니다.** 권한 부족(HTTP 403 등)으로 일부를 못 읽으면 나머지는 그대로 쓰고, 못 읽은 부분을
  `observed/<계정>.sync.iw`(`sync_status`)에 남깁니다. `validate` 경고, 지도 위쪽 띠와 계정 상자의 "일부 누락" 배지,
  MCP `overview`에 나오고, 다음 sync가 다 읽으면 파일이 지워집니다.
- **읽기 전용.** `sync`는 AWS의 `Describe`/`List`/`Get` API만 부릅니다. 로컬은 SSO 프로필, CI는 GitHub Actions
  OIDC 역할을 씁니다. 오래 쓰는 키는 필요 없습니다.
- **연결은 AWS 설정에서.** 보안 그룹, 로드 밸런서 규칙, DNS뿐 아니라 Lambda 트리거, API Gateway 연동, CloudFront
  원본, ECS·Lambda **환경 변수**(값이 알려진 큐 URL·테이블·버킷·엔드포인트·ARN이면 연결)로 연결을 찾습니다.
  근거로는 변수 이름만 남기고 값은 파일에 쓰지 않습니다.
- **깊게 읽지 않는 서비스도 빠짐없이.** Lambda, SQS, DynamoDB, CloudFront, API Gateway 같은 나머지 리소스도 목록으로
  읽어 계정 상자에 둡니다(Resource Explorer가 켜져 있으면 전부, 아니면 태그가 붙은 것만). 어디에 놓이고 무엇과
  이어지는지는 사람이나 AI가 MCP(`annotate`의 `in`, `upsert_block`)로 적고, 손으로 적은 위치가 sync보다 우선합니다.
- **동기화해도 메모가 남습니다.** `sync`는 `observed/`만 덮어씁니다. 직접 쓴 파일은 `id`로 동기화된 리소스에
  연결되어 이름·묶음(`system`)·메모를 덧붙입니다.
- **설계는 작업 공간에.** 현재 지도를 `spaces/<이름>/`에 복제하거나(빈 공간도 가능) 그 안에서 무엇이든 바꿉니다. 화면이
  현재 지도와 비교해 추가·삭제·이동을 보여 줍니다(`infrawalk space new "<제목>"`).
- **파일에 비밀값을 두지 않습니다.** 시크릿은 이름만 적고, 자격 증명처럼 보이는 값은 검사에서 막습니다.

## 실행

빈 폴더에서 리소스를 직접 정의하거나 수집한 리소스에 연결을 붙이려면 [지도 작성법](docs/LANGUAGE.ko.md)을 참고하세요.

릴리스 압축에 CLI와 공식 수집기가 함께 들어 있습니다. 같은 폴더에 압축을 풀고 그 폴더를 PATH에 추가합니다.

`infrawalk init my-map`을 실행하면 폴더와 빈 지도 설정 `infrawalk.iw`가 생깁니다. 이 파일에서 [지도를 직접 작성](docs/LANGUAGE.ko.md)하거나 [AWS 수집을 설정](docs/aws/README.md)할 수 있습니다.

지도 폴더에서 `infrawalk connect aws --profile my-readonly`를 실행하면 기존 AWS 프로필로 수집할 설정이 추가됩니다. 프로필에 리전이 없다면 `--region ap-northeast-2`를 붙입니다.

### Railway 계정을 지도로 보기

`railway whoami`로 로그인을 확인한 뒤 실행합니다.

```bash
infrawalk init railway my-map
cd my-map
infrawalk sync
infrawalk serve
```

출력된 주소를 엽니다. 기본 포트가 사용 중이면 비어 있는 로컬 포트를 선택합니다.
워크스페이스가 여러 개라면 `init`에 `--workspace <id>`를 주거나 생성된 설정에 `workspace_id`를 추가합니다.
MCP에서는 `infrawalk mcp /절대경로/my-map`을 같은 지도 폴더로 실행하도록 등록합니다.

```bash
codex mcp add infrawalk-my-map -- infrawalk mcp /절대경로/my-map
claude mcp add infrawalk-my-map -- infrawalk mcp /절대경로/my-map
```

### 소스에서 예제 실행하기

Go 1.27 이상이 필요합니다.

```bash
git clone https://github.com/catchmeif404/infrawalk && cd infrawalk
go run ./cmd/infrawalk validate examples/demo
```

오류는 파일·줄·칸을 가리키고, 비슷한 이름이 있으면 제안합니다. `--format json`은 CI와 도구용입니다.
종료 코드 0은 통과(경고는 있을 수 있음), 1은 오류입니다.

`infrawalk sync`는 `source "aws"` 블록의 프로필(SSO)로 계정을 읽어 `observed/`를 다시 씁니다. CI에서는
`--env-credentials`로 GitHub Actions OIDC 자격 증명을 씁니다. 필요한 IAM 권한과 OIDC 설정은
[`docs/aws`](docs/aws/README.md)에 있습니다.

`infrawalk plan`은 직접 쓴 파일을 마지막 sync와 비교해 AWS에서 사라진 이름과 깨진 메모·연결을 보여 주고,
`--refresh`를 붙이면 지금 AWS를 다시 읽어 마지막 sync 이후 바뀐 점(추가·삭제·변경)을 보여 줍니다(파일은 쓰지 않음).
종료 코드 0은 변경 없음, 2는 변경 있음, 1은 오류입니다. 매일 아침 plan을 돌려 바뀌면 PR을 여는 예시는
[`docs/aws/github-actions-sync.yml`](docs/aws/github-actions-sync.yml)에 있습니다.

`infrawalk serve examples/demo`로 3D 지도를 엽니다(http://127.0.0.1:4310). 상자(계정 ⊃ VPC ⊃ 공개/사설 서브넷 ⊃
클러스터 ⊃ 서비스)를 누르면 안으로 들어가고, 리소스를 누르면 정보·보안 그룹 규칙·역할과 시크릿 이름·메모·연결(sync가
추정한 근거 포함)이 보이며 연결된 리소스가 밝아집니다. `T`로 현재와 각 작업 공간을 바꿔 보고(현재를 복제한 공간은 현재와 비교해 삭제 빨강·이동 파랑·
추가 노랑), `/`로 찾습니다. 리소스를 누르면 카메라가 그 리소스와 연결된 것 전부가 한 화면에 들어오게 움직이고, 나머지는 흐려지며, 연결선마다
종류(HTTP·DB·큐 …)가 붙습니다. Esc로 돌아갑니다. 처음 연 전체 지도는 조용합니다: 연결은 계정·VPC 사이 묶음 선으로만 보이고 아이콘은 크게 그려지며,
상자에 들어가거나 마우스를 올리면 선이 하나씩 보입니다. 창 크기가 바뀌면 지도를 다시 맞춥니다. 패널에는 상자 안의 리소스·연결 수와 종류별(HTTP·SQL·큐·DNS …) 연결 목록이 나오고, 종류를 끄면
지도에서 숨겨집니다. 리소스에 마우스를 올리면 그 연결이 밝아지고, 공개 주소(routes·URL)는 링크로 보입니다. 파일이 바뀌면 화면이 다시 그려지고, 서버는 `GET`만 받는 읽기 전용입니다. `infrawalk serve --edit`(루프백 주소만, 출력된 주소로 열기)로 띄우면 화면에서 고칠 수 있습니다: **편집**(`E`)을 누르고 부품 줄의 VPC·클러스터·서비스·DB 등을 상자로 끌어 놓아 만들기, 이름 바꾸기, 묶음 고르기, 메모 달기·지우기, 리소스를 끌어 상자에 넣기, 고른 리소스 위의 +를 다른 리소스로 끌어 잇기(종류와 근거 고르기), 직접 적은 연결 지우기, ⌘Z로 되돌리기. 사람이 쓴 `*.iw` 파일만 바뀌고 observed 파일과 클라우드는 그대로이며, 바뀐 것은 `git diff`로 봅니다. **+ 작업 공간**은 현재 지도를 복제하거나 빈 공간을 만들고, 공간 안에서는 무엇이든 바꿀 수 있습니다: 상자에 추가, 리소스를 가리키는 것까지 함께 지우기, 공간 이름 바꾸기·지우기. 예전 `target` 블록에는 작업 공간으로 옮기는 단추가 생깁니다(docs/SPACES.md, docs/EDIT.md). 영어·한국어를 지원합니다.

`claude mcp add infrawalk -- infrawalk mcp /경로`로 MCP 서버를 등록하면 AI가 지도를 읽고(`overview`·`list_resources`·
`get_resource`), 검사·비교·동기화하고(`validate`·`plan`·`sync`), 이름·메모·묶음·연결을 고치고 작업 공간을 만들어 그 안을 고칠 수 있습니다(`annotate`·
`add_note`·`connect`·`upsert_block`·`remove_block`·`add_move`·`list_spaces`·`new_space`, 편집 도구의 `space` 인자). 고칠 때는 주석과 형식을 지키고, 비밀값처럼 보이는 값은 거부하며,
observed 파일은 건드리지 않고, 검사를 깨뜨리는 수정은 되돌립니다.

**`complete_map` 프롬프트**(Claude Code에서는 `/mcp__infrawalk__complete_map app/ infra/`)를 읽을 폴더와 함께 실행하면,
AI가 sync가 목록만 읽은 리소스를 찾아 설정·IaC·문서에서 근거를 찾고, 이름과 위치를 정하고, 근거를 적은 연결을 추가하고,
확실하지 않으면 메모로 남긴 뒤 검사까지 합니다. Claude Desktop·Cursor는 설정 파일에
`{"mcpServers": {"infrawalk": {"command": "infrawalk", "args": ["mcp", "/경로"]}}}`를 넣습니다. `examples/demo/app`의 가짜 앱으로
데모에서 바로 해 볼 수 있습니다.

AWS는 내장이고, 다른 곳은 플러그인(`infrawalk-plugin-<종류>` 실행 파일)이 읽습니다. `source "<종류>"` 블록마다
플러그인을 부르며, 토큰은 환경 변수에만 두고 블록에는 변수 이름(`token_env`)만 적습니다. 규약과 규칙은
[docs/PLUGINS.md](docs/PLUGINS.md)에 있습니다.

가짜 데이터로 만든 전체 예시는 [`examples/demo`](examples/demo)에 있습니다.

## 라이선스

[Apache-2.0](LICENSE)
