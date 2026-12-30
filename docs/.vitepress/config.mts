import { copyFileSync } from 'node:fs'
import { join } from 'node:path'
import { defineConfig } from 'vitepress'

function edition(ko: boolean) {
  const t = (en: string, kr: string) => ko ? kr : en
  const root = ko ? '/ko/' : '/'
  const page = (slug: string, en: string, kr: string) => ({
    text: t(en, kr), link: root + 'guide/' + slug
  })
  const cli = page('cli', 'CLI commands', 'CLI 명령어')
  const hcl = { text: t('Map language (HCL)', '지도 문법 (HCL)'), link: ko ? '/ko/LANGUAGE' : '/LANGUAGE' }
  return {
    label: t('English', '한국어'), lang: t('en-US', 'ko-KR'), link: root,
    themeConfig: {
      nav: [
        { text: t('Guides', '가이드'), link: root },
        cli, hcl
      ],
      sidebar: [
        { text: t('Get started', '시작하기'), items: [
          { text: t('Overview', '개요'), link: root },
          page('start', 'Run the demo', '데모 실행과 설치'),
          page('sources', 'Choose a source', '데이터 소스 선택'),
          page('aws', 'Connect AWS', 'AWS 연결')
        ] },
        { text: t('Work with maps', '지도 사용하기'), items: [
          page('explore', 'Trace connections', '연결 경로 탐색'),
          page('live', 'See live connections', '실시간 연결 보기'),
          page('benchmark', 'Map quality', '지도 품질'),
          page('spaces', 'Edit and compare', '편집과 작업 공간 비교'),
          page('drift', 'Check for drift', '실제 구성과 비교')
        ] },
        { text: t('Share and integrate', '공유와 연동'), items: [
          page('github', 'GitHub storage', 'GitHub 저장소'),
          page('export', 'Export and import', '내보내기와 가져오기'),
          page('mcp', 'AI clients and MCP', 'AI 클라이언트와 MCP')
        ] },
        { text: t('Reference', '레퍼런스'), items: [
          cli, hcl, { text: t('Collector plugins', '수집기 플러그인'), link: root + 'PLUGINS' },
          { text: t('AWS permissions', 'AWS 권한과 수집 범위'), link: root + 'aws/README' },
          page('troubleshooting', 'Troubleshooting', '문제 해결')
        ] }
      ],
      outline: { level: [2, 3] as [number, number], label: t('On this page', '이 페이지에서') },
      docFooter: { prev: t('Previous', '이전'), next: t('Next', '다음') },
      sidebarMenuLabel: t('Menu', '메뉴'), returnToTopLabel: t('Back to top', '맨 위로'),
      darkModeSwitchLabel: t('Appearance', '화면 모드')
    }
  }
}

export default defineConfig({
  buildEnd({ srcDir, outDir }) {
    for (const file of ['readonly-policy.json', 'github-oidc-trust.json', 'github-actions-sync.yml']) {
      copyFileSync(join(srcDir, 'aws', file), join(outDir, 'aws', file))
    }
  },
  // Keep Korean fragment identifiers in the same composed form as GitHub links.
  markdown: {
    anchor: {
      slugify: (s: string) => s.normalize('NFC').trim().toLowerCase()
        .replace(/[^\p{L}\p{N}_ -]/gu, '').replace(/ /g, '-')
    }
  },
  title: 'infrawalk',
  description: 'Explore infrastructure, trace dependencies and compare designs in a local 3D map.',
  srcExclude: ['LANGUAGE.ko.md', 'README*.md', 'reviews/**', 'BRAND.md', 'DESIGN.md', 'EDIT.md', 'LIVE.md', 'MAP.md', 'PANEL.md', 'SPACES.md'],
  locales: { root: edition(false), ko: edition(true) },
  themeConfig: {
    logo: '/mark.svg',
    siteTitle: 'infrawalk Docs',
    i18nRouting: true,
    socialLinks: [{ icon: 'github', link: 'https://github.com/catchmeif404/infrawalk' }],
    search: { provider: 'local', options: { locales: { ko: { translations: {
      button: { buttonText: '문서 검색', buttonAriaLabel: '문서 검색' },
      modal: { noResultsText: '검색 결과가 없습니다', resetButtonTitle: '지우기',
        footer: { selectText: '선택', navigateText: '이동', closeText: '닫기' } }
    } } } } }
  }
})
