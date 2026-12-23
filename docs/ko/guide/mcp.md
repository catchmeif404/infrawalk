# AI 연결 (MCP)

로컬 뷰어의 **AI** 메뉴에서 Codex·Claude Code 등록 명령을 복사하거나 Cursor·Claude Desktop용 MCP 설정을
내려받습니다. `go run`이 만든 임시 실행 파일은 서버가 종료되면 사라질 수 있으므로 계속 사용할 연결에는
설치한 실행 파일을 사용하세요. 연결 범위는 지도 폴더와 그 안의 작업 공간입니다.

## 읽기 전용 설정

**로컬 조회 전용**으로 연결하려면 지도 폴더에서 사용하는 클라이언트에 맞춰 명령 하나를 실행합니다.

```bash
codex mcp add infrawalk -- infrawalk mcp --read-only "$PWD"
```

```bash
claude mcp add infrawalk -- infrawalk mcp --read-only "$PWD"
```

JSON 설정을 쓰는 클라이언트는 아래 경로를 실제 지도 폴더의 절대 경로로 바꾸고 기존 설정에 병합합니다.

```json
{
  "mcpServers": {
    "infrawalk": {
      "command": "infrawalk",
      "args": ["mcp", "--read-only", "/absolute/path/to/my-map"]
    }
  }
}
```

새 클라이언트 세션에서 `overview` 호출을 요청합니다. 조회 전용 서버는 `overview`, `list_resources`,
`get_resource`, `list_spaces`, `validate` 다섯 가지 도구를 제공합니다.

## Docker로 실행

공개 이미지에 읽기 전용 서버와 가상 예제 지도가 들어 있습니다. [공식 MCP 레지스트리](https://registry.modelcontextprotocol.io/v0.1/servers?search=infrawalk)에도 `io.github.catchmeif404/infrawalk`로 등록되어 있습니다.

```bash
claude mcp add infrawalk-demo -- docker run -i --rm ghcr.io/catchmeif404/infrawalk:0.2.0
```

내 지도를 보려면 읽기 전용으로 연결합니다.

```bash
claude mcp add infrawalk -- docker run -i --rm -v "$PWD:/map:ro" ghcr.io/catchmeif404/infrawalk:0.2.0
```

## 편집과 동기화 권한

전체 도구를 쓰려면 `serve --edit`로 시작한 뷰어의 **AI** 메뉴에서 **파일 편집 및 동기화 허용**을 선택하고
클라이언트 설정을 갱신합니다. 직접 실행하는 명령은 `infrawalk mcp /absolute/path/to/my-map`입니다.
MCP 서버의 권한은 실행 명령으로 정해지며 브라우저 탭에서 편집을 종료해도 유지됩니다.

| 추가 도구 | 하는 일 |
| --- | --- |
| `plan`, `sync` | 스냅샷 비교, 클라우드 조회 및 수집 결과 갱신 |
| `annotate`, `add_note`, `connect` | 이름과 위치 지정, 메모 추가, 연결과 근거 기록 |
| `upsert_block`, `remove_block`, `add_move` | HCL 블록 편집과 기존 목표의 이동 기록 |
| `new_space` | 독립 설계안 생성. 지원하는 편집 도구에서 `space`로 작업 공간 지정 |

전체 권한 서버에서는 `complete_map` 프롬프트도 사용할 수 있습니다. [데모](https://github.com/catchmeif404/infrawalk/tree/main/examples/demo)의 사본에 있는
가상 앱 폴더 `app/`을 근거로 지도를 보완해 보세요. 변경된 파일을 검토하고 `infrawalk validate`를 실행합니다.
