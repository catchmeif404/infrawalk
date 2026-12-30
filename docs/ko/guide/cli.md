# CLI 레퍼런스

지도 폴더에서 실행합니다. 대부분의 명령은 마지막에 폴더 경로를 받을 수 있습니다. 기본값은 `infrawalk <명령> --help`로 확인하세요.

## demo

어느 폴더에서나 내장 지도 사본을 읽기 전용으로 엽니다. 브라우저가 자동으로 열립니다. 주소만 출력하려면 `--no-open`을 사용하세요. Ctrl+C로 종료하면 임시 지도가 삭제됩니다.

```bash
infrawalk demo
infrawalk demo --no-open
```

## init

폴더와 시작 파일을 만듭니다. Railway는 `--workspace`로 작업 공간을 고릅니다.

```bash
infrawalk init my-map
infrawalk init railway railway-map
```

## connect aws

수집 설정을 저장합니다. SDK 기본 인증 방식을 쓰려면 `--profile` 대신 `--env-credentials`를 지정합니다.

```bash
infrawalk connect aws --name aws --profile my-readonly --region ap-northeast-2
```

## plugins

설치된 수집기와 설정한 소스를 대조합니다.

```bash
infrawalk plugins
```

## validate

로컬 파일을 검사합니다. 자동화에는 JSON 출력을 사용하세요. 성공해도 경고가 있을 수 있습니다.

```bash
infrawalk validate --format json
```

## infer

파일을 직접 지정해 DB와 S3 참조를 로컬에서 찾습니다. 아래 예시는 현재 폴더에 지도 폴더와 설정 파일이 있는 경우입니다. `service.api` 대신 소유 서비스나 함수의 정확한 키, ID 또는 중복 없는 이름을 쓰세요. 파일마다 `--config`를 반복할 수 있습니다.

```bash
infrawalk infer ./my-map --config 'service.api=./application.yml'
infrawalk infer ./my-map --config 'service.api=./application.yml' --format hcl
```

예를 들어 아래 설정에서는 버킷 이름과 RDS 호스트를 찾습니다. 두 대상 모두 지도에 있어야 합니다.

```yaml
spring:
  datasource:
    url: jdbc:postgresql://demo-main.c1a2b3c4d5e6.ap-northeast-2.rds.amazonaws.com:5432/orders
aws:
  s3:
    bucket: demo-assets-111122223333
```

- 민감한 값이 없는 YAML·JSON·properties 파일을 지정하세요. 파일당 최대 256 KiB, 총 64개까지입니다. 파일은 로컬에서 읽고 정해진 항목만 대조합니다. 앱 실행, 환경 변수 치환, AWS 조회, 파일 수정은 하지 않습니다.
- **Definite**는 설정에서 대상을 직접 확인한 경우입니다. **Review**는 같은 리전에서 호스트와 일치하는 식별자가 하나이지만 계정을 확정할 수 없는 경우입니다. 둘 다 실제 통신 여부는 추가 확인이 필요합니다.
- 텍스트나 `--format json`으로 확인하세요. 결과에는 지도에 있는 이름과 ID가 포함되므로 비공개로 관리하세요. `--format hcl`은 검토가 필요한 후보를 주석 처리해 출력합니다. 확인한 블록만 수동 지도 파일에 복사하고 `infrawalk validate`를 실행하세요. [벤치마크](benchmark.md)에서는 수동 연결로 분류됩니다.

## benchmark

[자동화 비율](benchmark.md)을 확인합니다. 수집 결과의 정확도를 평가하려면 검증된 기준 지도를 지정하세요.

```bash
infrawalk benchmark ./my-map
infrawalk benchmark ./my-map --reference ./verified-map --format json
```

## serve

로컬 뷰어를 엽니다. 편집 서버는 루프백에서만 실행하고 인증 정보가 포함된 주소를 공유하지 마세요.

```bash
infrawalk serve
infrawalk serve --edit --addr 127.0.0.1:4330
infrawalk serve --live connections.ndjson --live-ttl 60s
```

`--live`는 [관측된 연결](live.md)을 World에 표시합니다.

## space

현재 지도를 복제하거나 빈 설계안을 만듭니다. 지도 폴더는 `--dir`로 지정합니다.

```bash
infrawalk space list
infrawalk space new "Split batch"
infrawalk space new "New design" --from empty
```

## plan

직전 스냅샷을 검사합니다. `--refresh`는 저장 없이 공급자를 다시 조회합니다. 종료 코드 0은 차이 없음, 2는 변경, 1은 오류입니다.

```bash
infrawalk plan --show-unnamed
infrawalk plan --refresh --source aws
```

## sync

수집 결과로 `observed/`를 갱신합니다. `--source`를 생략하면 모든 소스를 읽습니다. 배포 경로를 분석하려면 새로 조회할 때와 동기화할 때 같은 `--workflows` 경로를 사용하세요.

```bash
infrawalk sync --source aws
```

## mcp

[AI 클라이언트](mcp.md)용 표준 입출력 서버를 실행합니다. `--read-only`를 빼면 파일 편집과 동기화가 허용됩니다.

```bash
infrawalk mcp --read-only .
```
