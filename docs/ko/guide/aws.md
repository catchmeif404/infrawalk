# AWS 연결하기

[읽기 전용 프로필](../aws/README.md)을 준비합니다. 저장소 밖에서 프로필과 리전을 바꿔 실행하세요.

```bash
infrawalk init my-map
cd my-map
infrawalk connect aws --profile my-readonly --region ap-northeast-2
infrawalk sync
infrawalk serve
```

## 수집 결과 확인

`observed/`에 생성된 파일에서 계정과 리전을 확인하세요. **일부 못 읽음**이 보이면 누락된 서비스와 권한을 먼저 확인합니다.

## 배포 후 갱신

`infrawalk plan --refresh`로 차이를 확인하고 `infrawalk sync`로 스냅샷을 갱신합니다. [연결 정확도 유지 방법](../aws/README.md#연결-정확도-유지하기)과 [종료 코드](drift.md)를 참고하세요.
