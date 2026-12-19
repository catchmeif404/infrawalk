// Run with npm run build:demo. Never accept a path to a user's infrastructure.
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { build } from 'vite';

const map = execFileSync('go', ['run', './scripts/demo'], { encoding: 'utf8' });
await build({ mode: 'showroom', build: { outDir: 'dist', emptyOutDir: true } });
writeFileSync('dist/store.json', map);
const licenses = ['../LICENSE', '../NOTICE', 'node_modules/three/LICENSE',
  'node_modules/@fontsource/outfit/LICENSE', 'node_modules/@fontsource/jetbrains-mono/LICENSE'];
writeFileSync('dist/licenses.txt', licenses.map(path => readFileSync(path, 'utf8')).join('\n\n'));

// Keep the fallback visible until both the map and WebGL renderer are ready.
const page = readFileSync('dist/index.html', 'utf8')
  .replace('<title>infrawalk</title>', `<title>infrawalk · Interactive 3D infrastructure demo</title>
    <meta name="description" content="Trace an order through a fictional store and compare cloud designs. No installation or cloud credentials required.">
    <meta name="referrer" content="no-referrer">
    <link rel="license" href="./licenses.txt">
    <link rel="stylesheet" href="./fallback.css">`)
  .replace('<body>', `<body>
    <section id="demo-fallback">
      <h1>infrawalk</h1>
      <p>Loading the 3D map… If it doesn’t open, use a browser with WebGL 2 and JavaScript enabled.</p>
      <p lang="ko">3D 지도를 여는 중입니다. 열리지 않으면 WebGL 2와 JavaScript를 지원하는 브라우저에서 다시 시도하세요.</p>
      <a href="./preview.png">View map · 예제 지도</a> ·
      <a href="https://github.com/catchmeif404/infrawalk#try-the-demo">Install · 설치</a>
    </section>`);
writeFileSync('dist/index.html', page);
writeFileSync('dist/preview.png', readFileSync('../docs/images/compare-en.png'));
writeFileSync('dist/fallback.css', `
  #actions { display:none !important; }
  body:has(#demo-fallback) > :not(#demo-fallback) { visibility:hidden; }
  #demo-fallback { position:fixed; inset:0; height:fit-content; width:min(90vw,520px); margin:auto; padding:24px; font:16px/1.6 system-ui; }
  #demo-fallback a { color:var(--accent); }
`);
