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

## serve

로컬 뷰어를 엽니다. 편집 서버는 루프백에서만 실행하고 인증 정보가 포함된 주소를 공유하지 마세요.

```bash
infrawalk serve
infrawalk serve --edit --addr 127.0.0.1:4330
```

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
