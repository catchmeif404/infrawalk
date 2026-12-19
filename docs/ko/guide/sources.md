# 지도 시작하기

| 목적 | 시작 방법 |
| --- | --- |
| 오프라인 설계 | `infrawalk init my-map`을 실행하고 [첫 지도](../LANGUAGE.md#빈-폴더에서-첫-지도-만들기)를 작성합니다. |
| AWS | [프로필과 리전](aws.md)을 지정하고 [수집 권한](../../aws/readonly-policy.json)을 확인합니다. |
| Cloudflare | [Cloudflare 설정](../PLUGINS.md#cloudflare)으로 Workers, Pages, DNS, D1, R2, KV, Queues를 수집합니다. |
| Supabase | [조직이나 프로젝트](../PLUGINS.md#supabase)를 선택해 Postgres, Edge Functions, Storage를 수집합니다. |
| Railway | [CLI 로그인](#railway-계정을-지도로-보기)이나 [토큰](../PLUGINS.md#railway)을 사용합니다. |

## Railway 계정을 지도로 보기

```bash
railway whoami
infrawalk init railway railway-map
cd railway-map
infrawalk plugins
infrawalk sync
infrawalk serve
```

워크스페이스가 여러 개라면 `init railway`에 `--workspace <id>`를 추가합니다.
기본 수집 환경은 `production`입니다. 다른 환경은 [Railway 설정](../PLUGINS.md#railway)에서 지정합니다.

## 여러 공급자를 한 지도에 표시하기

하나의 지도 폴더에 공급자별 파일을 둡니다. 예를 들어 `aws.source.iw` 옆에 `edge.iw`를 만들고
[Cloudflare 설정 예제](../PLUGINS.md)를 작성합니다. `infrawalk plugins`로 설치 상태를 확인한 뒤
`infrawalk sync --source edge`를 실행하면 이름이 `edge`인 소스만 갱신합니다.
전체 소스를 갱신하려면 `infrawalk sync`를 실행합니다.

| 위치 | 내용 | 갱신 방법 |
| --- | --- | --- |
| `*.iw` | 수집 설정, 이름, 메모, 직접 확인한 연결 | 파일, 뷰어 또는 MCP로 편집 |
| `observed/*.iw` | 수집한 설정과 누락 경고 | `sync` 실행 |
| `spaces/<name>/*.iw` | 별도로 관리하는 설계안 | 해당 작업 공간에서 편집 |
| `.infrawalk/github-*/` | GitHub에서 가져온 로컬 사본 | 저장된 폴더를 다시 열거나 최신 사본 가져오기 |

수집한 리소스의 `id`를 사용하면 로컬에서 이름을 붙일 수 있습니다.
참조 문법, 기존 `.iw.hcl` 파일 사용법, 직접 확인한 연결 기록은 [지도 작성법](../LANGUAGE.md)을 참고하세요.
