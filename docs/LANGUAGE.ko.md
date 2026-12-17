# infrawalk 지도 작성법

[English](LANGUAGE.md)

infrawalk 지도 파일은 HCL 문법을 쓰고 이름은 `.iw`로 끝납니다. `project`, `service`, `connection` 같은 블록으로 인프라를 표현합니다. 지도를 열거나 동기화해도 클라우드 리소스는 그대로 유지됩니다.

기존 `.iw.hcl` 파일도 읽을 수 있습니다. 직접 작성한 파일의 확장자를 바꿀 때는 같은 블록이 두 번 선언되지 않도록 파일을 옮깁니다. 다음 동기화가 성공하면 해당 수집기의 기존 스냅샷은 `.iw` 파일로 교체됩니다.

## 빈 폴더에서 첫 지도 만들기

`infrawalk init my-map`을 실행한 뒤 아래 블록을 `my-map/infrawalk.iw`에 추가합니다. 클라우드 계정이나 인증 없이 실행할 수 있는 예제입니다.

```hcl
project "shop" {
  title = "Shop"
}

service "api" {
  title   = "Shop API"
  project = project.shop
}

database "orders" {
  title   = "Orders DB"
  project = project.shop
  engine  = "postgres"
}

connection "api-to-orders" {
  from = service.api
  to   = database.orders
  kind = "sql"
}
```

상위 폴더에서 다음 명령을 실행하고 `serve`가 출력한 주소를 엽니다.

```bash
infrawalk validate my-map
infrawalk serve my-map
```

## 블록 읽고 파일 나누기

- `service "api"`에서 `service`는 블록의 종류, `api`는 지도에서 참조할 이름입니다. `title`은 화면에 표시하는 이름입니다.
- `project.shop`과 `service.api`는 따옴표 없이 `종류.이름`으로 적는 참조입니다. `"Shop API"`처럼 화면에 표시할 문자열은 따옴표로 감쌉니다.
- `project = project.shop`은 리소스를 프로젝트 상자 안에 배치합니다. 연결의 `from`과 `to`에는 트래픽이나 의존 관계의 방향을 적습니다.
- 지도 폴더 바로 아래의 `*.iw` 파일은 함께 읽힙니다. 설정과 리소스는 `infrawalk.iw`에, 연결 블록은 `connections.iw`에 둘 수 있습니다. 각 블록은 한 번만 선언합니다.

## 수집한 리소스에 이름과 연결 붙이기

`source` 블록에 `infrawalk sync`가 어느 계정을 읽을지 설정합니다. [Railway 시작 방법](../README.ko.md#railway-계정을-지도로-보기), [AWS 설정](aws/README.md), [수집기 설정](PLUGINS.md)을 참고하세요. 설정에는 로컬 로그인 방식, 프로필 이름, 토큰 환경 변수 이름 등을 적고, 실제 인증은 해당 방식으로 제공합니다.

`observed/`는 자동 수집한 결과입니다. 직접 작성한 내용은 지도 폴더의 별도 파일에 두면 다시 동기화해도 보존됩니다. 수집한 리소스에 이름을 붙이려면 스냅샷에 있는 블록 이름을 복사해 **같은 종류**의 블록에 `id` 값으로 적습니다. 연결의 양 끝에는 따옴표 없는 로컬 참조나 따옴표로 감싼 수집 ID를 쓸 수 있습니다.

아래는 [데모의 가짜 Railway 스냅샷](../examples/demo/observed)을 사용하는 별도 예제입니다. 내 지도에서 쓸 때는 내 스냅샷에 있는 ID로 바꿉니다.

```hcl
service "search" {
  id    = "railway:project/prj-0001/service/svc-search"
  title = "Search API"
}

connection "search-to-db" {
  from = service.search
  to   = "railway:project/prj-0001/service/svc-pg"
  kind = "sql"
  via  = "manual"
}
```

## 리소스 묶고 변경안 보기

아래 블록은 첫 번째 지도에 이어서 붙일 수 있습니다. 기존 `service "api"` 블록 안에 `system = system.commerce`를 적으면 화면에서 API를 Commerce로 묶을 수 있습니다. `note`에는 리소스에 대한 설명을 적고, `target`에는 현재 지도 위에 표시할 변경안을 적습니다. 뷰어에서 목표를 선택하거나 **T**를 눌러 전환합니다.

```hcl
system "commerce" {
  title = "Commerce"
  color = "#2F6BEB"
}

note "orders-owner" {
  on   = database.orders
  text = "The commerce team maintains this database."
}

target "add-cache" {
  title = "Add an API cache"

  cache "sessions" {
    title   = "Session cache"
    project = project.shop
    engine  = "redis"
  }

  connection "api-to-cache" {
    from = service.api
    to   = cache.sessions
    kind = "cache"
  }
}
```

더 많은 블록 사용 예는 [데모 지도](../examples/demo)에 있습니다. MCP를 같은 지도 폴더에 연결했다면, 연결을 추가하고 근거를 기록한 뒤 검증해 달라고 요청할 수도 있습니다.
