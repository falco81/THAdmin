'use strict';
/* The map of the running game. The server sends only numbers (which picture is on which tile) and
 * the game's own pictures once; the browser draws everything. */
const M = {data: null, blocks: null, scale: 0, x: 0, y: 0, goal: null, page: null, mark: null, carry: null, show: {people: true, names: true, owners: true}, follow: false};
const TW = 32, TH = 16;
const tilePixel = (x, y) => [(x - y) * TW, (x + y) * TH];
const pixelTile = (px, py) => [Math.floor((px / TW + py / TH) / 2), Math.floor((py / TH - px / TW) / 2)];
function showOnMap(x, y) { M.goal = [x, y]; if (S.view === 'map' && M.page) M.page.goal(); else go('map'); }
const unpackRow = (text) => { const out = []; for (const p of text.split(',')) { const [v, n] = p.split('*'); for (let i = +(n || 1); i > 0; i--) out.push(+v); } return out; };
/** The pictures of tiles: a palette, a table of places and sizes, and rows of runs of pixels. */
async function loadBlocks() {
  const get = async (f) => { const r = await fetch('api/game/graphics?file=' + f); if (!r.ok) throw new ApiError(t('e_no_data')); return new Uint8Array(await r.arrayBuffer()); };
  const [pal, tab, dat] = await Promise.all(['MPalette.dat', 'VBlk-0.tab', 'VBlk-0.dat'].map(get)), list = [];
  for (let i = 0; i + 6 <= tab.length; i += 6) {
    const w = tab[i + 4], hh = tab[i + 5];
    if (!w || !hh) { list.push(null); continue; }
    const img = new ImageData(w, hh), px = new Uint32Array(img.data.buffer);
    let at = (tab[i] | tab[i + 1] << 8 | tab[i + 2] << 16 | tab[i + 3] << 24) >>> 0;
    // Runs of pixels go on from one row to the next; 0 ends a row, unless the row has just ended by itself.
    for (let i = 0, ended = false; i < px.length && at < dat.length;) {
      const n = dat[at++];
      if (n === 0) { if (i % w || !ended) i += w - i % w; ended = false; continue; }
      ended = true;
      if (n >= 128) { i += 256 - n; continue; }
      for (let j = 0; j < n && i < px.length; j++, i++) { const c = dat[at + j] * 3; px[i] = 0xff000000 | (pal[c + 2] * 255 / 63) << 16 | (pal[c + 1] * 255 / 63) << 8 | (pal[c] * 255 / 63); }
      at += n;
    }
    const c = h('canvas', {width: w, height: hh}); c.getContext('2d').putImageData(img, 0, 0); list.push(c);
  }
  return list;
}
const directionField = (keep) => pickField('direction', 'direction', [...(keep ? [['', t('dir_same')]] : []), ...['north', 'east', 'south', 'west'].map((k) => [k, t('dir_' + k)])], keep ? '' : 'north');
function tileItems(d) {
  const at = {x: d.x, y: d.y}, whose = companyById(d.owner), items = [d.room ? d.room.name : t('tile', d.x, d.y), [t('live_show'), () => liveShow(d.x, d.y)], [t('copy_place'), () => copyText(`${d.x} ${d.y}`)], whose ? [t('open_company', whose.name), () => pickCompany(d.owner)] : false];
  for (const o of d.items) {
    const more = {staff: vehicleItems, patient: patientItems, machine: machineItems}[o.type];
    if (more) items.push([(o.name || o.disease || t('patients')) + '…', (ev) => popup(ev, more(o).filter((x) => !Array.isArray(x) || ![t('show_on_map'), t('live_show')].includes(x[0])))]);
    else if (!d.room) items.push([`${t('object_remove')}: ${o.name}`, () => edit('object', {field: 'remove', item: o.id}, 'cheat_done'), 'bad']);
  }
  if (d.room) items.push([d.room.name + '…', (ev) => popup(ev, placeItems(d.room).filter((x) => !Array.isArray(x) || ![t('show_on_map'), t('live_show')].includes(x[0])))]);
  for (const o of d.items.filter((x) => x.type === 'object' && !d.room)) items.push([`${t('object_move')}: ${o.name}`, () => { M.carry = {what: 'object', id: o.id, name: o.name}; toast(t('carry_help', o.name)); }]);
  items.push(null);
  if (M.carry) items.push([t('carry_put', M.carry.name), async () => {
    const {what, id, name} = M.carry;
    let direction;
    if (what === 'object') { const r = await ask({title: t('carry_put', name), ok: t('object_move'), fields: directionField(true)}); if (!r) return; direction = r.direction || undefined; }
    await (what === 'object' ? edit('object', {field: 'move', item: id, direction, ...at}, 'cheat_done') : edit('staff', {item: id, field: 'move', value: at}, 'cheat_done'));
    M.carry = null;
  }], [t('carry_drop'), () => { M.carry = null; }], null);
  if (whose && d.inside && d.passable) items.push([t('staff_hire_here'), () => hire(at, d.owner)], d.room ? false : [t('put_object'), async () => {
    const list = (await gameCatalogue()).objects.filter((o) => ['bench', 'plant', 'radiator', 'extinguisher', 'drinks_machine', 'bin', 'reception_desk'].includes(o.id));
    const r = await ask({title: t('put_object'), ok: t('put_object'), fields: [pickField('kind', 'object', list.map((o) => [o.id, o.name])), directionField()]}); if (r) await edit('object', {hospital: d.owner, kind: r.kind, direction: r.direction, ...at}, 'cheat_done');
  }]);
  if (d.plot) items.push([`${t('plot_n', d.plot)}: ${t('plot_give')}`, () => plotOwner({id: d.plot, owner: d.owner})]);
  return items;
}
PAGES.map = () => {
  const cv = h('canvas', {tabindex: '0', 'aria-label': t('map')}), info = h('div', {class: 'coords', hidden: true}), label = h('span', {class: 'soft'}), wait = h('div', {class: 'gate', hidden: true});
  const box = h('div', {class: 'map'}, cv, wait, info, h('div', {class: 'zoom'}, h('button', {type: 'button', 'aria-label': t('zoom_in'), title: t('zoom_in'), onclick: () => zoomTo(1.5)}, '+'), h('button', {type: 'button', 'aria-label': t('zoom_out'), title: t('zoom_out'), onclick: () => zoomTo(1 / 1.5)}, '−')));
  const ctx = cv.getContext('2d', {alpha: false});
  let dead = false, asked = 0, busy = false, layer = null, ratio = 1;
  const paint = () => { if (!asked && !dead) asked = requestAnimationFrame(() => { asked = 0; render(); }); };
  const point = (e) => { const r = cv.getBoundingClientRect(); return [(e.clientX - r.left) * ratio, (e.clientY - r.top) * ratio]; };
  const world = ([px, py]) => [M.x + (px - cv.width / 2) / M.scale, M.y + (py - cv.height / 2) / M.scale];
  const tileAt = (e) => { const [x, y] = pixelTile(...world(point(e))); return [x + 1, y + 1]; };
  /** Draws all tiles once into a picture; people and marks go on top of it in every frame. */
  function draw() {
    const d = M.data, W = (d.width + d.height) * TW, H = (d.width + d.height) * TH + 100, k = Math.min(1, 8000 / W);
    layer = h('canvas', {width: Math.ceil(W * k), height: Math.ceil(H * k)}); layer.k = k; layer.left = d.height * TW; layer.top = 100;
    const c = layer.getContext('2d', {alpha: false}); c.fillStyle = '#10180f'; c.fillRect(0, 0, layer.width, layer.height); c.setTransform(k, 0, 0, k, layer.left * k, layer.top * k);
    // The high byte of a number says how the picture is drawn: 1 mirrored, 4 and 8 seen through.
    const put = (n, x, y) => {
      const b = M.blocks[n & 255], how = n >> 8; if (!b) return;
      c.globalAlpha = how & 4 ? 0.5 : how & 8 ? 0.25 : 1;
      if (how & 1) { c.save(); c.translate(x - 32 + b.width, y + TH * 2 - b.height); c.scale(-1, 1); c.drawImage(b, 0, 0); c.restore(); } else c.drawImage(b, x - 32, y + TH * 2 - b.height);
      c.globalAlpha = 1;
    };
    for (let y = 0; y < d.height; y++) for (let x = 0; x < d.width; x++) { const [px, py] = tilePixel(x, y); put(d.floor[y * d.width + x], px, py); }
    if (M.show.owners) for (let y = 0; y < d.height; y++) for (let x = 0; x < d.width; x++) {
      const o = d.own[y * d.width + x] & 15; if (!o || !(d.own[y * d.width + x] & 16)) continue;
      const [px, py] = tilePixel(x, y); c.globalAlpha = 0.18; c.fillStyle = livery(companyById(o)).style.background || '#888'; c.beginPath(); c.moveTo(px, py); c.lineTo(px + TW, py + TH); c.lineTo(px, py + TH * 2); c.lineTo(px - TW, py + TH); c.fill(); c.globalAlpha = 1;
    }
    for (let y = 0; y < d.height; y++) for (let x = 0; x < d.width; x++) { const i = y * d.width + x, [px, py] = tilePixel(x, y); if (d.north[i]) put(d.north[i], px, py); if (d.west[i]) put(d.west[i], px, py); }
  }
  function render() {
    if (dead || !M.data || !M.blocks) return;
    ratio = devicePixelRatio || 1; const w = Math.round(cv.clientWidth * ratio), hh = Math.round(cv.clientHeight * ratio); if (!w) return;
    if (cv.width !== w || cv.height !== hh) { cv.width = w; cv.height = hh; }
    if (!layer) draw();
    const d = M.data, all = [layer.width / layer.k, layer.height / layer.k], fit = Math.min(w / all[0], hh / all[1]);
    if (!M.scale) { M.scale = Math.max(fit, 0.5 * ratio); const own = d.own.findIndex((v) => v & 16); [M.x, M.y] = tilePixel(own % d.width + 12, Math.floor(own / d.width) + 12); }
    M.scale = Math.max(fit, Math.min(4, M.scale)); M.x = Math.max(-layer.left, Math.min(all[0] - layer.left, M.x)); M.y = Math.max(-layer.top, Math.min(all[1] - layer.top, M.y));
    ctx.setTransform(1, 0, 0, 1, 0, 0); ctx.fillStyle = '#10180f'; ctx.fillRect(0, 0, w, hh);
    ctx.setTransform(M.scale, 0, 0, M.scale, w / 2 - M.x * M.scale, hh / 2 - M.y * M.scale); ctx.imageSmoothingEnabled = M.scale < 1;
    ctx.drawImage(layer, -layer.left, -layer.top, all[0], all[1]);
    const size = Math.max(3, 4 / M.scale);
    for (const o of d.objects) { if (['door', 'entrance_left_door', 'entrance_right_door', 'swing_door_left', 'swing_door_right', 'litter'].includes(o[3])) continue; const [x, y] = tilePixel(o[1] - 1, o[2] - 1); ctx.fillStyle = '#d8c89a'; ctx.strokeStyle = '#5c4f2c'; ctx.lineWidth = 1 / M.scale; ctx.beginPath(); ctx.rect(x - size, y + TH - size, size * 2, size * 1.6); ctx.fill(); ctx.stroke(); }
    if (M.show.people) for (const p of d.people) { const [x, y] = tilePixel(p[1] - 1, p[2] - 1); ctx.beginPath(); ctx.arc(x, y + TH, size * 1.1, 0, 7); ctx.fillStyle = p[5] ? {Doctor: '#4c8cff', Nurse: '#f48cc4', Handyman: '#f0a030', Receptionist: '#b48cf0'}[p[3]] || '#4c8cff' : '#7ce07c'; ctx.fill(); ctx.strokeStyle = '#101010'; ctx.lineWidth = 1 / M.scale; ctx.stroke(); }
    if (M.mark) { const [x, y] = tilePixel(M.mark[0] - 1, M.mark[1] - 1); ctx.strokeStyle = '#fff'; ctx.lineWidth = 2 / M.scale; ctx.beginPath(); ctx.moveTo(x, y); ctx.lineTo(x + TW, y + TH); ctx.lineTo(x, y + TH * 2); ctx.lineTo(x - TW, y + TH); ctx.closePath(); ctx.stroke(); }
    if (M.show.names && M.scale > 0.3) { ctx.textAlign = 'center'; ctx.font = `600 ${13 * ratio / M.scale}px system-ui,sans-serif`; ctx.lineWidth = 4 * ratio / M.scale; ctx.strokeStyle = '#000'; ctx.lineJoin = 'round'; for (const r of d.rooms) { const [x, y] = tilePixel(r.x - 1 + r.w / 2, r.y - 1 + r.h / 2); ctx.strokeText(r.name, x, y); ctx.fillStyle = r.crashed ? '#ff8c7c' : '#fff'; ctx.fillText(r.name, x, y); } }
  }
  const zoomTo = (k, e) => { const at = e ? point(e) : [cv.width / 2, cv.height / 2], [wx, wy] = world(at); M.scale = Math.max(0.05, Math.min(4, M.scale * k)); const [nx, ny] = world(at); M.x += wx - nx; M.y += wy - ny; paint(); };
  const goal = () => { if (!M.goal || !M.data) return; M.mark = M.goal; [M.x, M.y] = tilePixel(M.goal[0] - 1, M.goal[1] - 1); M.scale = Math.max(M.scale, ratio); M.goal = null; paint(); };
  async function load() {
    if (busy || !S.game.script) return;
    busy = true;
    if (!M.data) { wait.hidden = false; wait.textContent = t('map_wait'); }
    try {
      if (!M.blocks) M.blocks = await loadBlocks();
      const d = await ask1('map'); if (dead) return;
      const key = d.layers.join() + d.owners, same = M.data && M.data.key === key && layer;
      M.data = same ? {...M.data, ...d} : {...d, key, floor: unpackRow(d.layers[0]), north: unpackRow(d.layers[1]), west: unpackRow(d.layers[2]), own: unpackRow(d.owners)};
      if (!same) layer = null;
      label.textContent = `${gameDate(d.date)} · ${num(d.people.length)} ${t('map_people').toLowerCase()}`; wait.hidden = true; goal(); paint();
    } catch (e) { wait.hidden = false; wait.textContent = e.message; } finally { busy = false; }
  }
  const menu = act(async (e) => { const [x, y] = tileAt(e), at = {clientX: e.clientX, clientY: e.clientY}; if (!M.data || x < 1 || y < 1 || x > M.data.width || y > M.data.height) return; M.mark = [x, y]; paint(); popup(at, tileItems(await ask1('tile', {x, y}))); });
  const down = new Map(); let moved = 0, pinch = 0;
  cv.onpointerdown = (e) => { cv.setPointerCapture(e.pointerId); down.set(e.pointerId, [e.clientX, e.clientY]); moved = 0; pinch = 0; };
  cv.onpointermove = (e) => {
    if (!down.has(e.pointerId)) { const [x, y] = tileAt(e); info.hidden = !M.data; info.textContent = `${x} × ${y}`; return; }
    const [px, py] = down.get(e.pointerId); down.set(e.pointerId, [e.clientX, e.clientY]);
    if (down.size === 2) { const [a, b] = [...down.values()], far = Math.hypot(a[0] - b[0], a[1] - b[1]); if (pinch) zoomTo(far / pinch, {clientX: (a[0] + b[0]) / 2, clientY: (a[1] + b[1]) / 2}); pinch = far; moved = 99; return; }
    moved += Math.abs(e.clientX - px) + Math.abs(e.clientY - py); M.x -= (e.clientX - px) * ratio / M.scale; M.y -= (e.clientY - py) * ratio / M.scale; paint();
  };
  cv.onpointerup = (e) => { down.delete(e.pointerId); if (moved < 6 && e.button === 0) menu(e); };
  cv.onpointercancel = (e) => down.delete(e.pointerId);
  cv.oncontextmenu = (e) => { e.preventDefault(); menu(e); };
  cv.addEventListener('wheel', (e) => { e.preventDefault(); zoomTo(e.deltaY < 0 ? 1.2 : 1 / 1.2, e); }, {passive: false});
  cv.onkeydown = (e) => { const step = {ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1]}[e.key]; if (step) { e.preventDefault(); M.x += step[0] * 120 / M.scale; M.y += step[1] * 120 / M.scale; paint(); } else if (e.key === '+') zoomTo(1.5); else if (e.key === '-') zoomTo(1 / 1.5); };
  const sizes = new ResizeObserver(paint); sizes.observe(cv);
  const timer = setInterval(() => { if (M.follow && !document.hidden) load(); }, 2000);
  M.page = {load, goal, paint}; pageCleanup = () => { dead = true; clearInterval(timer); sizes.disconnect(); M.page = null; };
  setTimeout(load);
  const sw = (k, text) => h('label', {class: 'row nowrap'}, h('input', {type: 'checkbox', checked: M.show[k], onchange: (e) => { M.show[k] = e.target.checked; if (k === 'owners') layer = null; paint(); }}), t(text));
  return [h('div', {class: 'bar'}, h('h2', {}, t('map')), h('span', {class: 'grow'}, label), sw('people', 'map_people'), sw('names', 'map_names'), sw('owners', 'map_owners'), h('label', {class: 'row nowrap'}, h('input', {type: 'checkbox', checked: M.follow, onchange: (e) => { M.follow = e.target.checked; if (M.follow) load(); }}), t('map_auto')), button(t('map_refresh'), act(load), 'small')), S.game.script ? box : h('div', {class: 'gate'}, t(S.game.connected ? S.game.room ? 'e_th_no_referee' : 'room_none' : 'e_offline'))];
};
