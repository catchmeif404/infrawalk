// Every visible string in English and Korean. The language follows the
// browser until the reader picks one; the choice is kept in localStorage.

export type Lang = 'en' | 'ko';

const STORAGE_KEY = 'infrawalk.lang';

const en = {
  current: 'Current',
  target: 'Target',
  search: 'Search (/)',
  searchHint: 'name, ID, image, role, secret name',
  back: 'Back',
  home: 'Whole map',
  readOnly: 'Read-only. Edit the *.iw files or use the MCP server.',
  id: 'ID',
  copy: 'Copy',
  copied: 'Copied',
  system: 'System',
  details: 'Details',
  securityGroups: 'Security groups',
  inbound: 'Inbound rules',
  noInbound: 'No inbound rules',
  credentials: 'Credentials (names only)',
  taskRole: 'Task role',
  executionRole: 'Execution role',
  secrets: 'Secrets',
  notes: 'Notes',
  outgoing: 'Connects to',
  incoming: 'Reached from',
  none: 'None',
  via: 'via',
  errors: 'The files have errors; the map may be incomplete:',
  warnings: (n: number) => `${n} warning${n === 1 ? '' : 's'} (run infrawalk validate)`,
  gapsBanner: 'The last sync could not read everything; these parts are missing from the map:',
  gapBadge: 'incomplete',
  gapTitle: 'Not read at the last sync',
  gapHint: 'Give the credentials read access, then run infrawalk sync.',
  pickHint: 'Click a box to walk into it. Click a resource to see its details and connections.',
  summary: (nodes: number, edges: number) => `${nodes} resource${nodes === 1 ? '' : 's'} · ${edges} connection${edges === 1 ? '' : 's'}`,
  found: (auto: number, written: number) => `${auto} found from configuration · ${written} written by hand`,
  connections: 'Connections',
  inside: 'Inside',
  connectionsHint: 'Open a kind to list its connections; untick it to hide them on the map. Hover a resource to light up its connections.',
  more: (n: number) => `and ${n} more`,
  addresses: 'Addresses',
  edgeKind: { http: 'HTTP', sql: 'Database (SQL)', cache: 'Cache', s3: 'S3', storage: 'Storage', kv: 'Key-value', queue: 'Queue',
    dns: 'DNS', deploy: 'Deploy', network_allow: 'Network allow', other: 'Other' } as Record<string, string>,
  keys: 'Click: enter or select · Esc: up one level · T: current/target · /: search',
  origin: { observed: 'synced, unnamed', named: 'synced + named', written: 'hand-written' },
  change: { '': '', added: 'added in target', removed: 'removed in target', moved: 'moved in target' },
  boxKind: {
    account: 'Account', project: 'Project', vpc: 'VPC', public: 'Public subnets', private: 'Private subnets',
    cluster: 'Cluster', global: 'Account-wide', outside: 'External',
  } as Record<string, string>,
  provider: { aws: 'AWS account', cloudflare: 'Cloudflare account', supabase: 'Supabase organization', railway: 'Railway workspace' } as Record<string, string>,
  kind: {
    account: 'Account', vpc: 'VPC', subnet: 'Subnet', nat: 'NAT gateway', security_group: 'Security group',
    load_balancer: 'Load balancer', cluster: 'Cluster', service: 'Service', database: 'Database', cache: 'Cache',
    bucket: 'Bucket', dns_record: 'DNS record', role: 'IAM role', external: 'External',
    project: 'Project', function: 'Function', kv: 'Key-value store', queue: 'Queue', resource: 'Other resource', instance: 'EC2 instance',
  } as Record<string, string>,
  language: '한국어',
  failedCount: (n: number) => `${n} failed`,
  health: { ok: 'Healthy', failed: 'Failed', pending: 'In progress' } as Record<string, string>,
  themeDark: 'Dark',
  themeLight: 'Light',
};

type Strings = typeof en;

const ko: Strings = {
  current: '현재',
  target: '목표',
  search: '찾기 (/)',
  searchHint: '이름, ID, 이미지, 역할, 시크릿 이름',
  back: '뒤로',
  home: '전체 지도',
  readOnly: '읽기 전용입니다. *.iw 파일이나 MCP 서버로 고치세요.',
  id: 'ID',
  copy: '복사',
  copied: '복사함',
  system: '묶음',
  details: '정보',
  securityGroups: '보안 그룹',
  inbound: '들어오는 허용',
  noInbound: '들어오는 허용 없음',
  credentials: '자격 증명 (이름만)',
  taskRole: '태스크 역할',
  executionRole: '실행 역할',
  secrets: '시크릿',
  notes: '메모',
  outgoing: '나가는 연결',
  incoming: '들어오는 연결',
  none: '없음',
  via: '근거',
  errors: '파일에 오류가 있어 지도가 빠진 곳이 있을 수 있습니다:',
  warnings: (n: number) => `경고 ${n}개 (infrawalk validate로 확인)`,
  gapsBanner: '마지막 sync가 일부를 읽지 못해 지도에서 빠졌습니다:',
  gapBadge: '일부 누락',
  gapTitle: '마지막 sync에서 못 읽은 부분',
  gapHint: '자격 증명에 읽기 권한을 준 뒤 infrawalk sync를 다시 실행하세요.',
  pickHint: '상자를 누르면 안으로 들어갑니다. 리소스를 누르면 정보와 연결이 보입니다.',
  summary: (nodes: number, edges: number) => `리소스 ${nodes}개 · 연결 ${edges}개`,
  found: (auto: number, written: number) => `설정에서 찾은 연결 ${auto}개 · 손으로 적은 연결 ${written}개`,
  connections: '연결',
  inside: '안에 있는 것',
  connectionsHint: '종류를 누르면 목록이 펼쳐지고, 체크를 끄면 지도에서 숨깁니다. 리소스에 마우스를 올리면 연결이 밝아집니다.',
  more: (n: number) => `외 ${n}개`,
  addresses: '주소',
  edgeKind: { http: 'HTTP', sql: 'DB(SQL)', cache: '캐시', s3: 'S3', storage: '저장소', kv: '키-값', queue: '큐',
    dns: 'DNS', deploy: '배포', network_allow: '네트워크 허용', other: '기타' },
  keys: '클릭: 들어가기·고르기 · Esc: 한 단계 위로 · T: 현재/목표 · /: 찾기',
  origin: { observed: '동기화됨, 이름 없음', named: '동기화 + 이름', written: '직접 씀' },
  change: { '': '', added: '목표에서 추가', removed: '목표에서 삭제', moved: '목표에서 옮김' },
  boxKind: {
    account: '계정', project: '프로젝트', vpc: 'VPC', public: '공개 서브넷', private: '사설 서브넷',
    cluster: '클러스터', global: '계정 전체', outside: '외부',
  },
  provider: { aws: 'AWS 계정', cloudflare: 'Cloudflare 계정', supabase: 'Supabase 조직', railway: 'Railway 워크스페이스' },
  kind: {
    account: '계정', vpc: 'VPC', subnet: '서브넷', nat: 'NAT 게이트웨이', security_group: '보안 그룹',
    load_balancer: '로드 밸런서', cluster: '클러스터', service: '서비스', database: '데이터베이스', cache: '캐시',
    bucket: '버킷', dns_record: 'DNS 레코드', role: 'IAM 역할', external: '외부',
    project: '프로젝트', function: '함수', kv: '키-값 저장소', queue: '큐', resource: '기타 리소스', instance: 'EC2 인스턴스',
  },
  language: 'English',
  failedCount: (n: number) => `실패 ${n}`,
  health: { ok: '정상', failed: '실패', pending: '진행 중' },
  themeDark: '어둡게',
  themeLight: '밝게',
};

const tables: Record<Lang, Strings> = { en, ko };

function initial(): Lang {
  const saved = localStorage.getItem(STORAGE_KEY);
  if (saved === 'en' || saved === 'ko') return saved;
  return navigator.language.toLowerCase().startsWith('ko') ? 'ko' : 'en';
}

let lang: Lang = initial();

export function t(): Strings { return tables[lang]; }

export function currentLang(): Lang { return lang; }

export function toggleLang(): void {
  lang = lang === 'en' ? 'ko' : 'en';
  localStorage.setItem(STORAGE_KEY, lang);
  document.documentElement.lang = lang;
}

document.documentElement.lang = lang;
