# 수집기 플러그인

AWS는 CLI에 내장되어 있습니다. 나머지 공급자는 [설치 단계](guide/start.md#cli-설치)에서 받은 실행 파일을 사용합니다.
지도 폴더에서 `infrawalk plugins`로 설치 상태를 확인하세요. 인증 값은 환경 변수로 전달하고 지도에는 변수 이름만 적습니다.

## Cloudflare

읽기 권한이 있는 토큰을 준비하고 다음 예시의 계정 ID를 교체해 `edge.iw`에 저장합니다.

```hcl
source "cloudflare" "edge" {
  token_env = "CLOUDFLARE_API_TOKEN"
  config = {
    account_id = "0123456789abcdef0123456789abcdef"
  }
}
```

`infrawalk sync --source edge`로 이 소스만 갱신합니다. Pages는 웹사이트, Workers는 함수로 나타납니다.
일부 제품이 누락되면 [권한 목록](../PLUGINS.md#cloudflare)과 대조하세요.

## Supabase

조직과 프로젝트 범위를 제한한 읽기 토큰을 `SUPABASE_ACCESS_TOKEN`에 설정합니다.
여러 조직을 볼 수 있다면 `config`에 `organization_id`를, 프로젝트 하나만 수집하려면 `project_ref`를 지정합니다.
[필요한 권한](../PLUGINS.md#supabase)을 확인하세요. 외부 앱과 DB 사이의 연결은 [HCL](LANGUAGE.md)로 보완할 수 있습니다.

## Railway

[Railway CLI로 시작](guide/sources.md#railway-계정을-지도로-보기)하거나 [워크스페이스 토큰](../PLUGINS.md#railway)을 사용합니다.
기본 환경은 `production`입니다. 다른 환경을 보려면 `config`에서 `environment`를 바꿉니다.
플러그인은 서비스 이미지와 도메인을 읽고 환경 변수 값은 조회하지 않습니다.

## Across providers

도메인을 기준으로 서로 다른 공급자의 리소스가 연결됩니다. 예를 들어 Cloudflare CNAME 대상과 Railway 서비스의 도메인이 일치하면 지도를 열 때 연결선을 계산합니다. 와일드카드 경로는 제외됩니다.

새 수집기를 만들려면 [플러그인 규약](../PLUGINS.md#protocol-version-1)을 참고하세요.
