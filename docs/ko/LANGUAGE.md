# infrawalk 지도 작성법

[English](../LANGUAGE.md)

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

`source` 블록에 `infrawalk sync`가 어느 계정을 읽을지 설정합니다. [Railway 시작 방법](guide/sources.md#railway-계정을-지도로-보기), [AWS 설정](aws/README.md), [수집기 설정](PLUGINS.md)을 참고하세요. 설정에는 로컬 로그인 방식, 프로필 이름, 토큰 환경 변수 이름 등을 적고, 실제 인증은 해당 방식으로 제공합니다.

`observed/`는 자동 수집한 결과입니다. 직접 작성한 내용은 지도 폴더의 별도 파일에 두면 다시 동기화해도 보존됩니다. 수집한 리소스에 이름을 붙이려면 스냅샷에 있는 블록 이름을 복사해 **같은 종류**의 블록에 `id` 값으로 적습니다. 연결의 양 끝에는 따옴표 없는 로컬 참조나 따옴표로 감싼 수집 ID를 쓸 수 있습니다.

아래는 [데모의 가짜 Railway 스냅샷](https://github.com/catchmeif404/infrawalk/tree/main/examples/demo/observed)을 사용하는 별도 예제입니다. 내 지도에서 쓸 때는 내 스냅샷에 있는 ID로 바꿉니다.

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

## 메모와 작업 공간

첫 지도 예제에 아래 메모를 추가합니다. 다른 파일의 블록도 같은 지도 폴더에서 이름으로 참조할 수 있습니다.

```hcl
note "orders-owner" {
  on   = database.orders
  text = "The commerce team maintains this database."
}
```

지도 폴더에서 `infrawalk space new "Add cache"`를 실행합니다. 생성된 `spaces/add-cache/`에
`cache.iw` 파일을 만들고 아래 내용을 넣습니다. 이 예제에서는 복제된 프로젝트와 서비스를 참조합니다.

```hcl
cache "sessions" {
  title   = "Session cache"
  project = project.shop
  engine  = "redis"
}

connection "api-to-cache" {
  from = service.api
  to   = cache.sessions
  kind = "cache"
  via  = "manual"
}
```

`infrawalk validate` 후 `infrawalk serve`를 실행하고 **Add cache**를 선택합니다.
현재 지도와 비교하면 캐시와 연결이 한 건씩 추가됩니다. 기존 `target` 블록은 계속 읽을 수 있습니다.
작업 공간으로 변환하면 원래 `target` 블록이 제거됩니다. [변경안 설계하기](guide/spaces.md)

## 연결 종류와 근거

`kind`에는 연결의 역할을, `via`에는 근거를 적습니다. 직접 확인한 연결에는 `via = "manual"`과 설명용 `note`를 사용하세요.
현재 지원하는 연결 종류는 다음과 같습니다.

`http`, `sql`, `cache`, `s3`, `storage`, `kv`, `queue`, `dns`, `deploy`, `secret`, `network_allow`, `other`.
