import './tour.css';

const repo = 'https://github.com/catchmeif404/infrawalk';

export function startTour(choose: (key: string) => void) {
  const tour = document.createElement('nav');
  tour.id = 'tour';
  tour.setAttribute('aria-label', 'Demo · 데모');
  tour.innerHTML = `
    <strong><span lang="en">Read-only demo</span><span lang="ko">읽기 전용 데모</span></strong>
    <div class="tour-steps">
      <button data-step="service.api">1 &nbsp;Store API</button>
      <button data-step="queue.orders">2 &nbsp;Order queue</button>
      <button data-step="compare">3 &nbsp;<span lang="en">Compare</span><span lang="ko">비교</span></button>
    </div>
    <span class="tour-tip" aria-live="polite">
      <span class="api-tip"><span lang="en">Which queue does the API use?</span><span lang="ko">API가 주문을 보내는 큐는 어디일까요?</span></span>
      <span class="queue-tip"><span lang="en">Which worker reads from this queue?</span><span lang="ko">주문을 읽는 워커는 무엇일까요?</span></span>
      <span class="compare-tip"><span lang="en">Where did Order worker move?</span><span lang="ko">Order worker는 어디로 옮겨졌을까요?</span></span>
    </span>
    <a href="${repo}/discussions/45" target="_blank" rel="noopener noreferrer">
      <span lang="en">Give feedback ↗</span><span lang="ko">의견 남기기 ↗</span>
    </a>
    <a class="install" href="${repo}#try-the-demo" lang="en">Install locally</a>
    <a class="install" href="${repo}/blob/main/README.ko.md#데모-실행" lang="ko">로컬 설치</a>`;
  for (const button of tour.querySelectorAll('button')) {
    button.onclick = () => choose(button.dataset.step!);
  }
  document.querySelector('main')!.before(tour);
}
