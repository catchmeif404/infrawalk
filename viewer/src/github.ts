import { glyph } from './glyph';
import { readHeaders } from './edit';
import { currentLang } from './i18n';

interface Repository {
  full_name: string;
  default_branch: string;
  permissions: { push: boolean };
}
interface Result {
  login: string;
  repos?: Repository[];
  repo: Repository;
  count: number;
  changes: { path: string; action: 'add' | 'modify' | 'delete'; size: number }[];
  head: string;
  version: string;
  history?: { sha: string; commit: { message: string; author: { date: string } } }[];
  open: string;
  directory: string;
}

const en = {
  disabled: 'Open a local map with infrawalk serve --edit to use GitHub.',
  login: 'Install GitHub CLI and sign in on the viewer host, then retry.',
  switchAccount: 'Switch accounts in the terminal',
  confirmDelete: 'I reviewed the files to be deleted on GitHub.',
  retry: 'Retry',
  loading: 'Checking GitHub…',
  pending: 'Working…',
  repository: 'Private repository',
  choose: 'Select a private repository',
  placeholder: 'Choose a repository',
  create: 'Create private repository',
  repoName: 'New repository name',
  review: 'Review changes',
  share: 'Manage access on GitHub',
  latest: 'Open latest map',
  history: 'Map history',
  restore: 'Restore as a copy',
  copy: 'Opens an editable local copy. Your current map stays in place.',
  scope:
    'This commit publishes all map files, including observed resources and workspaces, to the default branch under infrawalk/. Review the file list before pushing.',
  clean: 'Local and remote maps match.',
  empty: 'No map in infrawalk/ yet.',
  read: 'Read-only repository access.',
  add: 'Add',
  modify: 'Update',
  delete: 'Delete',
  message: 'Commit message',
  push: 'Commit and push',
  saved: 'Pushed',
  refresh: 'Refresh',
  changed: 'The account, remote branch or local files changed. Refresh and review again.',
  github_request: 'GitHub request failed. Check permissions and that the repository has an initial commit.',
  invalid_map: 'Check map validation, file paths, links and possible credentials.',
  private_required: 'Choose a private repository.',
  push_failed: 'Push not confirmed. Refresh to check the branch and your permissions.',
  map_limit: 'Map exceeds 500 files or 16 MiB, or the repository tree is incomplete.',
  bad_request: 'Check the repository name and commit message.',
  no_map: 'This revision has no map.',
  newHead: 'GitHub changed since you last opened or pushed this map. Open the latest copy before publishing edits.',
  account: 'Active account',
  changes: 'Local changes',
};
const ko: typeof en = {
  disabled: 'GitHub는 infrawalk serve --edit로 연 로컬 지도에서 사용할 수 있습니다.',
  login: '뷰어를 실행한 컴퓨터에 GitHub CLI를 설치하고 로그인한 뒤 다시 시도하세요.',
  switchAccount: '터미널에서 계정 전환',
  confirmDelete: 'GitHub에서 삭제될 파일을 확인했습니다.',
  retry: '다시 시도',
  loading: 'GitHub 확인 중…',
  pending: '처리 중…',
  repository: '비공개 저장소',
  choose: '비공개 저장소 선택',
  placeholder: '저장소를 선택하세요',
  create: '비공개 저장소 만들기',
  repoName: '새 저장소 이름',
  review: '변경 검토',
  share: 'GitHub에서 접근 권한 관리',
  latest: '최신 지도 가져오기',
  history: '지도 이력',
  restore: '사본으로 복원',
  copy: '편집 가능한 새 로컬 사본을 엽니다. 기존 지도는 그대로 보관됩니다.',
  scope:
    '수집 리소스와 작업 공간을 포함한 모든 지도 파일을 기본 브랜치의 infrawalk/ 아래에 올립니다. 푸시 전에 파일 목록을 확인하세요.',
  clean: '로컬과 GitHub 지도가 같습니다.',
  empty: '아직 infrawalk/에 지도가 없습니다.',
  read: '저장소에 읽기 권한만 있습니다.',
  add: '추가',
  modify: '수정',
  delete: '삭제',
  message: '커밋 메시지',
  push: '커밋하고 푸시',
  saved: '푸시 완료',
  refresh: '새로고침',
  changed: '계정, 원격 브랜치 또는 로컬 파일이 변경됐습니다. 새로고침 후 다시 검토하세요.',
  github_request: 'GitHub 요청 실패. 접근 권한과 저장소의 첫 커밋 여부를 확인하세요.',
  invalid_map: '지도 유효성, 파일 경로, 심볼릭 링크와 인증 정보 포함 여부를 확인하세요.',
  private_required: '비공개 저장소를 선택하세요.',
  push_failed: '푸시 결과를 확인하지 못했습니다. 새로고침 후 브랜치와 권한을 확인하세요.',
  map_limit: '지도 파일이 500개 또는 16MiB를 초과하거나 저장소 목록이 불완전합니다.',
  bad_request: '저장소 이름과 커밋 메시지를 확인하세요.',
  no_map: '해당 버전에 지도가 없습니다.',
  newHead: '마지막으로 열거나 푸시한 후 원격 지도가 변경됐습니다. 먼저 최신 사본을 가져오세요.',
  account: '사용 계정',
  changes: '로컬 변경',
};

const storageKey = (directory: string) => 'infrawalk.github:' + directory;
const copyPath = /^\/github\/github-[0-9]+\/$/;
export function githubCopy() {
  return copyPath.test(location.pathname);
}

function element<K extends keyof HTMLElementTagNameMap>(tag: K, text = '') {
  const el = document.createElement(tag);
  el.textContent = text;
  return el;
}

export function showGitHub(root: HTMLElement, enabled: boolean, directory: string) {
  const tr = currentLang() === 'ko' ? ko : en;
  const status = element('p');
  status.className = 'repo-status';
  status.setAttribute('role', 'status');
  const error = element('p');
  error.setAttribute('role', 'alert');
  const content = element('div');
  content.className = 'repo-body';
  root.replaceChildren(status, error, content);
  if (!enabled) {
    status.textContent = tr.disabled;
    return;
  }

  let login = '';
  let repositories: Repository[] = [];
  let pending = false;
  const storage = storageKey(directory);
  const previous = localStorage.getItem(storage);
  let binding: { repo: string; login: string; directory: string; head: string } | null = null;
  try {
    if (previous) binding = JSON.parse(previous);
  } catch {
    localStorage.removeItem(storage);
  }

  function icon(name: string, size = 16) {
    const el = element('span');
    el.className = 'repo-icon';
    el.innerHTML = glyph(name, size);
    return el;
  }

  function button(label: string, click: () => void, primary = false) {
    const el = element('button', label);
    el.type = 'button';
    el.onclick = click;
    if (primary) el.className = 'primary';
    return el;
  }

  async function request(action: string, fields: Record<string, string>, done: (result: Result) => void) {
    if (pending) return;
    pending = true;
    content.inert = true;
    status.classList.remove('signed-in');
    status.textContent = action === 'list' ? tr.loading : tr.pending;
    error.textContent = '';
    try {
      const res = await fetch('./api/github', {
        method: 'POST',
        headers: { ...readHeaders(), 'Content-Type': 'application/json' },
        body: JSON.stringify({ action, login, ...fields }),
      });
      const data = await res.json();
      if (!content.isConnected) return;
      if (!res.ok) {
        if (data.error === 'github_login') {
          content.replaceChildren(
            element('p', tr.login),
            element('pre', 'gh auth login --hostname github.com --web'),
            button(tr.retry, list, true),
          );
        } else {
          error.textContent = Object.hasOwn(tr, data.error) ? tr[data.error as keyof typeof tr] : tr.github_request;
        }
        return;
      }
      done(data);
    } catch {
      error.textContent = tr.github_request;
    } finally {
      status.classList.toggle('signed-in', !!login);
      status.title = tr.account;
      status.textContent = login ? '@' + login : '';
      content.inert = false;
      pending = false;
    }
  }

  function list() {
    content.replaceChildren(button(tr.retry, list));
    void request('list', {}, (data) => {
      login = data.login;
      repositories = data.repos ?? [];
      picker();
    });
  }

  function picker() {
    error.textContent = '';
    const select = element('select');
    select.setAttribute('aria-label', tr.choose);
    const field = element('label', tr.repository);
    field.htmlFor = select.id = 'repoSelect';
    field.prepend(icon('secret'));
    select.append(new Option(tr.placeholder, ''));
    for (const r of repositories) select.append(new Option(r.full_name, r.full_name));
    if (binding?.directory === directory && binding.login === login) select.value = binding.repo;
    const reviewButton = button(tr.review, () => review(select.value), true);
    reviewButton.append(icon('right'));
    select.onchange = () => {
      reviewButton.disabled = !select.value;
    };
    reviewButton.disabled = !select.value;
    const name = element('input');
    name.placeholder = tr.repoName;
    name.maxLength = 100;
    name.setAttribute('aria-label', tr.repoName);
    const create = button(tr.create, () => {
      void request('create', { repo: name.value.trim() }, (data) => {
        repositories.unshift(data.repo);
        picker();
        queueMicrotask(() => review(data.repo.full_name));
      });
    });
    create.disabled = true;
    name.oninput = () => {
      create.disabled = !name.value.trim();
    };
    const details = element('details');
    const summary = element('summary', tr.create);
    summary.prepend(icon('plus'));
    summary.append(icon('down'));
    details.append(summary, name, create);
    const account = element('details');
    const switcher = element('summary', tr.switchAccount);
    switcher.prepend(icon('compare'));
    switcher.append(icon('down'));
    account.append(
      switcher,
      element('pre', 'gh auth switch --hostname github.com'),
      button(tr.refresh, list),
    );
    content.replaceChildren(field, select, reviewButton, details, account);
  }

  function openMap(repo: string, revision: string) {
    void request('open', { repo, revision }, (data) => {
      if (!copyPath.test(data.open)) throw new Error();
      localStorage.setItem(
        storageKey(data.directory),
        JSON.stringify({ repo, login, head: data.head, directory: data.directory }),
      );
      location.assign(data.open);
    });
  }

  function review(repo: string, saved = '') {
    void request('review', { repo }, (data) => {
      const branch = data.repo.default_branch;
      const back = button('', picker);
      back.append(icon('back', 19));
      back.title = tr.choose;
      back.setAttribute('aria-label', tr.choose);
      const refresh = button('', () => review(repo));
      refresh.append(icon('refresh'));
      refresh.title = tr.refresh;
      refresh.setAttribute('aria-label', tr.refresh);
      const top = element('div');
      top.className = 'repo-line repo-location';
      const share = element('a', tr.share);
      share.append(icon('external', 14));
      share.href = 'https://github.com/' + repo + '/settings/access';
      share.target = '_blank';
      share.rel = 'noopener noreferrer';
      const title = element('strong', repo);
      const ref = element('code', branch);
      ref.prepend(icon('branch', 14));
      top.append(back, title, ref, refresh);
      content.replaceChildren(top);
      if (saved) content.append(element('strong', tr.saved + ' · ' + saved.slice(0, 8)));
      const actions = element('div');
      actions.className = 'repo-line repo-actions';
      if (data.count) {
        const latest = button(tr.latest, () => openMap(repo, ''));
        latest.prepend(icon('download'));
        latest.title = tr.copy;
        actions.append(latest);
      } else actions.append(element('p', tr.empty));
      actions.append(share);
      content.append(actions);
      const changes = element('div');
      changes.className = 'repo-changes';
      const tabs = element('div');
      tabs.className = 'repo-tabs';
      const local = button(tr.changes, () => switchView(false));
      local.prepend(icon('file'));
      local.append(element('b', String(data.changes.length)));
      tabs.append(local);
      const history = element('div');
      history.className = 'repo-history';
      const log = button(tr.history, () => switchView(true));
      log.prepend(icon('history'));
      function switchView(showHistory: boolean) {
        history.hidden = !showHistory;
        changes.hidden = showHistory;
        local.setAttribute('aria-pressed', String(!showHistory));
        log.setAttribute('aria-pressed', String(showHistory));
      }
      switchView(false);
      content.append(tabs, changes, history);
      if (data.history?.length) {
        tabs.append(log);
        history.append(element('p', tr.copy));
        for (const item of data.history) {
          const row = element('div');
          row.className = 'repo-line';
          const desc = element('div', item.commit.message);
          desc.append(
            element('small', item.sha.slice(0, 8) + ' · ' + new Date(item.commit.author.date).toLocaleDateString(currentLang() === 'ko' ? 'ko-KR' : 'en-US')),
          );
          row.append(
            icon('commit', 19), desc,
            button(tr.restore, () => openMap(repo, item.sha)),
          );
          history.append(row);
        }

      }

      if (!data.changes.length) {
        binding = { repo, login, head: data.head, directory };
        localStorage.setItem(storage, JSON.stringify(binding));
        changes.append(element('p', tr.clean));
        return;
      }
      if (binding?.repo === repo && binding.directory === directory && binding.head !== data.head) {
        changes.append(element('p', tr.newHead));
        return;
      }
      if (!data.repo.permissions.push) {
        changes.append(element('p', tr.read));
        return;
      }
      const files = element('ul');
      files.className = 'repo-files';
      for (const change of data.changes) {
        const row = element('li');
        row.className = change.action;
        const path = element('code');
        const start = change.path.lastIndexOf('/') + 1;
        path.append(element('span', change.path.slice(0, start)), change.path.slice(start));
        path.title = change.path;
        const size = change.size < 1024 ? change.size + ' B' : (change.size / 1024).toFixed(1) + ' KB';
        row.append(element('b', tr[change.action]), path, element('small', change.action === 'delete' ? '' : size));
        files.append(row);
      }
      const msg = element('input');
      msg.maxLength = 120;
      msg.placeholder = tr.message;
      msg.setAttribute('aria-label', tr.message);
      const push = button(
        tr.push,
        () => {
          void request(
            'push',
            { repo, branch, head: data.head, version: data.version, message: msg.value.trim() },
            (result) => {
              binding = { repo, login, head: result.head, directory };
              localStorage.setItem(storage, JSON.stringify(binding));
              content.replaceChildren(
                element('strong', tr.saved + ' · ' + result.head.slice(0, 8)),
                button(tr.refresh, () => review(repo, result.head)),
              );
            },
          );
        },
        true,
      );
      const deleting = data.changes.some((c) => c.action === 'delete');
      const consent = element('input');
      consent.type = 'checkbox';
      const label = element('label');
      label.append(consent, tr.confirmDelete);
      push.disabled = true;
      msg.oninput = consent.onchange = () => {
        push.disabled = !msg.value.trim() || (deleting && !consent.checked);
      };
      push.prepend(icon('upload'));
      const footer = element('div');
      footer.className = 'repo-line repo-commit';
      footer.append(msg, push);
      changes.append(files, element('p', tr.scope));
      if (deleting) changes.append(label);
      changes.append(footer);
    });
  }
  list();
}
