# World · local preview

Run `npm ci && npm run build` inside `viewer/` before building the Go binary. In the repository root, run
`go run ./cmd/infrawalk serve examples/demo` or substitute a local map folder. Click **World** on the top bar.
Switch back to **Map** before editing. Switching views keeps the selected resource and work space.
World loads the scene when opened. Refresh it after changing files on disk.

For the standalone fictional demo only:

```sh
npm run build:world
python3 -m http.server 4399 --bind 127.0.0.1 --directory dist
```

Open [World](http://127.0.0.1:4399/world/) or [queue impact](http://127.0.0.1:4399/world/#sel=queue.orders&impact=1).
The static build only reads the bundled store. No cloud account is required.

## 한국어

`viewer/`에서 `npm ci && npm run build`를 실행하고 저장소 루트에서
`go run ./cmd/infrawalk serve examples/demo`를 실행하세요. 로컬 지도 폴더도 지정할 수 있습니다.
상단 **World**로 들어가고, 편집은 **Map**에서 합니다. 화면 전환 시 선택한 리소스와 작업 공간이 유지됩니다.
파일을 외부에서 바꿨다면 World를 새로고침하세요. 독립형 웹 데모는 내장 예제만 읽습니다.

[Controls and limitations](../docs/guide/explore.md) · [조작과 분석 범위](../docs/ko/guide/explore.md)
