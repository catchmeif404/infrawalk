<div class="eyebrow">INFRAWALK / DOCS</div>

# 여러 클라우드를 로컬 지도 하나로

Cloudflare Pages 웹사이트에서 AWS의 API까지 연결을 따라가 보세요. Supabase와 Railway 리소스도 같은 지도에 모으고, 연결 근거를 확인한 뒤 빠진 관계는 HCL로 추가할 수 있습니다.

**기본 설정에서는 지도 데이터가 내 컴퓨터에만 남습니다.** infrawalk는 지도 파일을 로컬에 저장하고 뷰어를 내 컴퓨터에서 실행합니다. 지도를 infrawalk 서버로 전송하지 않습니다.

[World 체험](https://catchmeif404.com/infrawalk/world/) · [큐 영향 분석](https://catchmeif404.com/infrawalk/world/#sel=queue.orders&impact=1) · [벤치마크 재현](guide/benchmark.md)

<div class="paths">
  <a href="./guide/start.html"><strong>데모 실행</strong>클라우드 계정 없이 예제 지도를 살펴봅니다.</a>
  <a href="./guide/sources.html"><strong>내 지도 만들기</strong>HCL로 설계하거나 클라우드에서 읽어 옵니다.</a>
  <a href="./guide/explore.html"><strong>연결 경로 탐색</strong>서비스와 DB 사이의 연결 근거를 확인합니다.</a>
  <a href="./guide/spaces.html"><strong>작업 공간 비교</strong>사본에서 리소스를 옮기고 차이를 검토합니다.</a>
</div>

## 지도 읽는 법

상자는 리소스가 속한 공간을 보여 줍니다. 연결선은 설정이나 메모를 근거로 그려집니다. 네트워크 규칙은 통신이 허용된 경로를 나타내며 실제 통신 여부는 별도로 확인해야 합니다.

![클러스터 분리 전후 비교](../images/compare-ko.png)

## 외부와 통신하는 경우

- **클라우드 조회** — `sync`와 `plan --refresh`는 설정한 공급자의 API에 접속합니다. 설치 후에는 저장한 지도와 데모를 오프라인에서도 탐색할 수 있습니다.
- **선택한 연동** — GitHub에 푸시하면 수집 결과와 작업 공간을 포함한 지도 파일이 선택한 저장소에 올라갑니다. MCP로 연결한 AI 클라이언트는 조회 전용 모드에서도 지도 데이터를 모델 제공자에게 보낼 수 있습니다.
- **접근 범위** — 기본 로컬 주소를 유지하세요. 외부 접속이 가능한 주소로 변경하면 다른 기기에서도 지도에 접근할 수 있습니다. 내보낸 파일을 공유하기 전에는 내부 호스트 이름, 리소스 ID와 메모를 확인하세요.

검토용으로 [PNG나 JSON](guide/export.md)을 내보내고, 함께 편집하려면 [GitHub](guide/github.md)에 저장합니다. AI 클라이언트에서 로컬 지도를 조회하려면 [MCP](guide/mcp.md)를 연결하세요.
