# 변경안 설계하기

데모 편집을 연습하려면 저장소 루트에서 다음 명령으로 임시 사본을 엽니다. macOS·Linux 셸 기준입니다.

```bash
demo_dir="$(mktemp -d)"
cp -R examples/demo "$demo_dir/store"
infrawalk serve --edit "$demo_dir/store"
```

터미널에서 `#token=…`까지 포함한 주소를 복사해 엽니다. 브라우저가 해당 탭에 인증 정보를 보관합니다.
`E`나 **편집**으로 편집 모드를 켭니다. 변경은 즉시 저장되며 상단에서 바뀐 파일 목록을 볼 수 있습니다.

## 편집과 비교

1. **+ 작업 공간 → 현재 지도 복제**로 비교할 사본을 만듭니다. **빈 공간에서 시작**은 독립적인 설계안을 만듭니다.
2. 강조된 상자에 부품을 끌어 놓거나 부품을 눌러 대상을 고릅니다. 오른쪽에서 이름을 바꿉니다.
3. 리소스 위 **+**를 목적지로 끌거나 패널에서 **잇기**를 선택합니다. 근거를 적은 뒤 연결 종류를 누릅니다.
4. 복제한 공간에서 **비교**를 눌러 추가·없앰·옮김을 확인합니다. 같은 서버 세션에서는 ⌘Z 또는 Ctrl+Z로 되돌릴 수 있습니다.

## 데모 비교 결과 읽기

![Order worker를 Batch cluster로 옮기고 Session cache를 교체하는 데모](../../images/compare-ko.png)

데모에서 추가된 3건은 클러스터, 교체할 캐시, 새 연결입니다. 기존 캐시는 삭제 표시되고 워커는 새 클러스터로 이동합니다.
작업 공간에서 바꾼 것은 로컬 설계 파일에 저장됩니다. 클라우드에는 배포되지 않습니다.

지도 폴더에서 CLI로 작업 공간을 만들 수도 있습니다.

```bash
infrawalk space new "Split batch"
infrawalk space new "Greenfield" --from empty
infrawalk space list
```
