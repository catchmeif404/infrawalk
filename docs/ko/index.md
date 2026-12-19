<div class="eyebrow">INFRAWALK / DOCS</div>

# 인프라 지도 시작하기

주문이 API에서 큐를 거쳐 워커로 전달되는 경로를 따라가 보세요. 워커가 어디서 실행되는지, 다른 클러스터로 옮기면 어떤 연결이 바뀌는지 확인할 수 있습니다.

<div class="paths">
  <a href="./guide/start.html"><strong>데모 실행</strong>클라우드 계정 없이 예제 지도를 살펴봅니다.</a>
  <a href="./guide/sources.html"><strong>내 지도 만들기</strong>HCL로 설계하거나 클라우드에서 읽어 옵니다.</a>
  <a href="./guide/explore.html"><strong>연결 경로 탐색</strong>서비스와 DB 사이의 연결 근거를 확인합니다.</a>
  <a href="./guide/spaces.html"><strong>작업 공간 비교</strong>사본에서 리소스를 옮기고 차이를 검토합니다.</a>
</div>

## 지도 읽는 법

상자는 리소스가 속한 공간을 보여 줍니다. 연결선은 설정이나 메모를 근거로 그려집니다. 네트워크 규칙은 통신이 허용된 경로를 나타내며 실제 통신 여부는 별도로 확인해야 합니다.

![클러스터 분리 전후 비교](../images/compare-ko.png)

## 공유 방식 선택

검토용으로 [PNG나 JSON](guide/export.md)을 내보내고, 함께 편집하려면 [GitHub](guide/github.md)에 저장합니다. AI 클라이언트에서 로컬 지도를 조회하려면 [MCP](guide/mcp.md)를 연결하세요.
