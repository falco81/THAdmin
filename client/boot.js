'use strict';
/* Loads OpenTH into the page. Everything heavy happens here, in the browser: the
 * server only sends files (once, they stay in the cache of the browser) and passes
 * the lines of the game on. Address: ?mode=watch|play&token=...&name=...&lang=... */
const Q = new URLSearchParams(location.search), $ = (id) => document.getElementById(id);
const CS = (Q.get('lang') || '') === 'cs';
const T = CS ? {load: 'Načítání hry…', data: 'Načítání dat Theme Hospital…', start: 'Spouštění…', join: 'Připojování ke hře…', end: 'Hra skončila', again: 'Připojit znovu', old: 'Prohlížeč neumí spustit hru (potřebuje WebAssembly a WebGL 2).'}
  : {load: 'Loading the game…', data: 'Loading the Theme Hospital data…', start: 'Starting…', join: 'Joining the game…', end: 'The game has ended', again: 'Join again', old: 'This browser cannot run the game (it needs WebAssembly and WebGL 2).'};
const say = (text, part) => { $('info').hidden = false; $('text').textContent = text; $('bar').hidden = part == null; if (part != null) $('bar').firstChild.style.width = Math.round(part * 100) + '%'; };
const tell = (what, data) => { if (parent !== window) parent.postMessage({thadmin: what, data}, location.origin); };
let over = false;
function stop(text) {
  if (over) return;
  over = true;
  say(text || T.end);
  const b = document.createElement('button');
  b.textContent = T.again;
  b.onclick = () => { if (parent !== window) tell('again'); else location.reload(); };
  $('info').append(b);
  tell('end', text || '');
}
/** Downloads a gzipped tar once and keeps it in the browser until its tag changes. */
async function pack(url, label) {
  const head = await fetch(url, {method: 'HEAD', cache: 'no-store'});
  if (!head.ok) throw new Error(`${url}: ${head.status}`);
  const tag = head.headers.get('ETag') || '', size = +head.headers.get('X-Size') || 0;
  let store = null, res = null;
  try { store = await caches.open('thadmin-game'); res = await store.match(url); } catch (e) { /* no cache in this browser */ }
  if (!res || res.headers.get('ETag') !== tag) {
    res = await fetch(url);
    if (!res.ok) throw new Error(`${url}: ${res.status}`);
    const parts = [], from = res.body.getReader();
    for (let n = 0; ;) {
      const {done, value} = await from.read();
      if (done) break;
      parts.push(value); n += value.length;
      say(label, size ? Math.min(1, n / size) : 0);
    }
    const body = new Blob(parts);
    if (store) try { await store.put(url, new Response(body, {headers: {ETag: tag}})); } catch (e) { /* storage is full */ }
    res = new Response(body);
  }
  return new Uint8Array(await new Response(res.body.pipeThrough(new DecompressionStream('gzip'))).arrayBuffer());
}
function untar(FS, data, to) {
  const text = (a, n) => { let e = a; while (e < a + n && data[e]) e++; return new TextDecoder().decode(data.subarray(a, e)); };
  const made = new Set();
  for (let at = 0, long = ''; at + 512 <= data.length && data[at];) {
    const size = parseInt(text(at + 124, 12), 8) || 0, kind = String.fromCharCode(data[at + 156]), body = at + 512;
    let name = long || [text(at + 345, 155), text(at, 100)].filter(Boolean).join('/');
    long = '';
    if (kind === 'L') long = text(body, size);
    else if (kind === '0' || kind === '\0') {
      name = to + '/' + name.replace(/^\.\//, '');
      const dir = name.slice(0, name.lastIndexOf('/'));
      if (!made.has(dir)) { FS.mkdirTree(dir); made.add(dir); }
      FS.writeFile(name, data.subarray(body, body + size), {canOwn: false});
    }
    at = body + Math.ceil(size / 512) * 512;
  }
}
function cardOf(canvas) {
  const gl = canvas.getContext('webgl2'), e = gl.getExtension('WEBGL_debug_renderer_info');
  const name = String(gl.getParameter(e ? e.UNMASKED_RENDERER_WEBGL : gl.RENDERER));
  const lose = gl.getExtension('WEBGL_lose_context');
  if (lose) lose.loseContext();
  return name;
}
function line(text) {
  const m = /^THADMIN (\w+) ?(.*)/.exec(text);
  if (!m) { console.log(text); return; }
  if (m[1] === 'state' && m[2] === 'connected') say(T.join);
  else if (m[1] === 'state') { $('info').hidden = true; $('canvas').focus(); tell('running'); }
  else stop(m[2]);
}
(async () => {
  const probe = document.createElement('canvas');
  if (typeof WebAssembly !== 'object' || !window.DecompressionStream || !probe.getContext('webgl2')) { say(T.old); return; }
  const slow = /swiftshader|llvmpipe|software|basic render/i.test(cardOf(probe)); // no graphics card: drawing in the game itself is faster
  say(T.load, 0);
  const game = await pack('game.tar.gz', T.load), data = await pack('../api/game/data', T.data);
  // Czech needs letters which the original game does not have.
  const font = CS ? await pack('../api/game/data?font=1', T.data).catch(() => null) : null;
  say(T.start);
  const script = document.createElement('script');
  script.src = 'corsix-th.js';
  await new Promise((ok, no) => { script.onload = ok; script.onerror = () => no(new Error('corsix-th.js')); document.head.append(script); });
  const canvas = $('canvas'), ratio = 1;
  const w = Math.max(640, Math.round(innerWidth * ratio)), h = Math.max(480, Math.round(innerHeight * ratio));
  window.game = await createGame({
    canvas, print: line, printErr: line, noInitialRun: true, onGameEnd: () => stop(''),
    preRun: [(M) => { Object.assign(M.ENV, {THADMIN_MODE: Q.get('mode') || 'watch', THADMIN_TOKEN: Q.get('token') || '', THADMIN_NAME: Q.get('name') || 'Admin', THADMIN_DIR: '/game/', THADMIN_SOCKET: '../ws/game', ...(slow ? {SDL_RENDER_DRIVER: 'software'} : {}), HOME: '/home/user', XDG_CONFIG_HOME: '/home/user', LUA_PATH_5_5: '/game/?.lua;/game/lua/?.lua;;', LUA_PATH: '/game/?.lua;/game/lua/?.lua;;'}); }]
  });
  const FS = window.game.FS;
  untar(FS, game, '/game'); untar(FS, data, '/th'); if (font) untar(FS, font, '/game'); FS.mkdirTree('/home/user/saves');
  const sound = Q.get('sound') !== '0';
  FS.writeFile('/home/user/config.txt', `theme_hospital_install = [[/th]]\nsavegames = [[/home/user/saves]]\nplayer_name = [[${(Q.get('name') || 'Admin').replace(/[\]\n]/g, '')}]]\nfullscreen = false\nwidth = ${w}\nheight = ${h}\nlanguage = [[${CS ? 'Czech' : 'English'}]]\naudio = ${sound}\nplay_sounds = ${sound}\nplay_announcements = ${sound}\nplay_music = false\nmovies = false\nplay_intro = false\nplay_demo = false\ncheck_for_updates = false\nallow_user_actions_while_paused = false\n`);
  window.game.callMain(['--interpreter=/game/start.lua', '--config-file=/home/user/config.txt']);
})().catch((e) => { console.error(e); stop(String(e.message || e)); });
window.addEventListener('message', (e) => {
  if (e.origin !== location.origin || !window.game || over) return;
  const d = e.data || {}, run = (code) => window.game.ccall('thadmin_lua', null, ['string'], [code]);
  if (d.goto) run(`thadmin("goto", ${+d.goto[0]}, ${+d.goto[1]})`);
  if (d.hospital) run(`thadmin("hospital", ${+d.hospital})`);
});
window.addEventListener('contextmenu', (e) => e.preventDefault());
