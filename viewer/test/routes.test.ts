import { test } from 'node:test';
import assert from 'node:assert/strict';
import { selectedEdges, apiRoutes, traceSelection } from '../src/routes.ts';
import { withoutDNS } from '../src/layout.ts';
import type { Scene } from '../src/types.ts';

test('a website follows both configured hosts and skips unrelated shared ALB targets', () => {
  const scene: Scene = {
    name: 'current', title: 'demo', boxes: [],
    nodes: [{ key: 'record', title: 'api', kind: 'dns_record', origin: 'observed', box: 'edge',
      details: [{ label: 'record', value: 'API.demo.example.' }] }],
    edges: [
      { id: 'site', from: 'site', to: 'lb', kind: 'http', via: 'env', observed: true,
        hosts: ['api.demo.example', 'files.demo.example'] },
      { id: 'dns', from: 'record', to: 'lb', kind: 'dns', observed: true },
      ...['api', 'files', 'admin'].map(id => ({
        id, from: 'lb', to: id, kind: 'http', via: 'alb_rule', observed: true, hosts: [id + '.demo.example'],
      })),
    ],
  };
  const paths = apiRoutes(scene, 'site');
  assert.deepEqual(paths.map(p => p.forwards.map(e => e.to)), [['api'], ['files']]);
  const selected = (source: Scene) => [...selectedEdges(source, 'site', new Set())].map(e => e.id).sort();
  assert.deepEqual(selected(scene), ['api', 'dns', 'files', 'site']);
  assert.deepEqual(selected(withoutDNS(scene)), ['api', 'files', 'site']);
  assert.equal(selectedEdges(scene, 'site', new Set(['http'])).size, 0);
  scene.edges[0].hosts = ['unknown.demo.example'];
  assert.deepEqual(selected(scene), ['site']);
});

test('follow service calls and upstream deployments without crossing shared infrastructure', () => {
  const scene: Scene = {
    name: 'current', title: 'demo', boxes: [],
    nodes: Object.entries({web:'website', lb:'load_balancer', api:'service', worker:'service', db:'database',
      registry:'external', other:'service', cache:'cache'}).map(([key, kind]) => ({
        key, kind, title:key, origin:'observed', box:'account', details:[],
      })),
    edges: [
      {id:'entry', from:'web', to:'lb', kind:'http', via:'env', hosts:['app.example'], observed:true},
      {id:'rule', from:'lb', to:'api', kind:'http', via:'alb_rule', hosts:['app.example'], observed:true},
      {id:'unrelated', from:'lb', to:'other', kind:'http', via:'alb_rule', hosts:['other.example'], observed:true},
      {id:'db', from:'api', to:'db', kind:'sql', observed:false},
      {id:'job', from:'api', to:'worker', kind:'http', observed:true},
      {id:'loop', from:'worker', to:'api', kind:'http', observed:true},
      {id:'permission', from:'worker', to:'db', kind:'network_allow', observed:true},
      {id:'cache', from:'worker', to:'cache', kind:'cache', observed:true},
      {id:'image', from:'registry', to:'api', kind:'deploy', observed:true},
      {id:'build', from:'ci', to:'registry', kind:'deploy', observed:true},
      {id:'spill', from:'registry', to:'other', kind:'deploy', observed:true},
    ],
  };
  const trace = traceSelection(scene, 'web', new Set(['network_allow']));
  assert.deepEqual([...trace.highlighted].map(e => e.id).sort(), ['build','cache','db','entry','image','job','loop','rule']);
  assert.deepEqual([...trace.permissions].map(e => e.id), ['permission']);
  assert.equal(selectedEdges(scene, 'web', new Set()).size, 9);
  assert.equal(selectedEdges(scene, 'web', new Set(['http'])).size, 0);
});

test('reverse selection isolates websites by listener and host, even with DNS hidden', () => {
  const scene: Scene = {
    name: 'current', title: 'demo', boxes: [],
    nodes: Object.entries({ a:'website', b:'website', c:'website', other:'website', lb:'load_balancer',
      api:'service', files:'service', dns:'dns_record', domain:'dns_record', cache:'cache' })
      .map(([key, kind]) => ({ key, kind, title:key, origin:'observed', box:'account',
        details:[{label:'record',value:key === 'dns' ? 'API.example.' : 'web.example'}] })),
    edges: [
      { id:'api', from:'lb', to:'api', via:'alb_rule', hosts:['api.example'] },
      { id:'files', from:'lb', to:'files', via:'alb_rule', hosts:['files.example'] },
      { id:'a', from:'a', to:'lb', hosts:['files.example','api.example'] },
      { id:'b', from:'b', to:'lb', hosts:['api.example'] },
      { id:'c', from:'c', to:'lb', hosts:['files.example'] },
      { id:'other', from:'other', to:'other-lb', hosts:['api.example'] },
      { id:'dns', from:'dns', to:'lb', kind:'dns' },
      { id:'domain', from:'domain', to:'a' },
      { id:'cache', from:'api', to:'cache', kind:'cache' },
    ].map(e => ({kind:'http', observed:true, ...e})),
  };
  const trace = traceSelection(scene, 'api', new Set());
  assert.deepEqual(trace.websites.map(w => w.website), ['a','b']);
  assert.deepEqual([...trace.highlighted].map(e => e.id).sort(), ['a','api','b','cache','dns','domain']);
  assert.deepEqual([...selectedEdges(withoutDNS(scene), 'api', new Set())].map(e => e.id).sort(), ['a','api','b','cache']);
  assert.deepEqual(traceSelection(scene, 'api', new Set(['http'])).websites, []);
  scene.edges[0].change = 'removed';
  assert.deepEqual(traceSelection(scene, 'api', new Set()).websites, []);
});
