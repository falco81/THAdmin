'use strict';
/* What is in the hospitals: staff, patients, rooms, machines, land and diseases. */
const WORLD_TABS = ['staff', 'patients', 'rooms', 'machines', 'plots', 'diseases'];
async function loadWorld() {
  if (!S.game.script) return;
  const k = S.worldTab, args = S.worldOf || k === 'diseases' ? {hospital: S.worldOf || (S.companies[0] || {}).id || 1} : {};
  S.world[k] = (await ask1(k, args)).map((o) => ({...o, i: o.id}));
}
const showItems = (o) => [[t('show_on_map'), () => showOnMap(o.x, o.y)], [t('live_show'), () => liveShow(o.x, o.y)], companyById(o.hospital) ? [t('open_company', companyName(o.hospital)), () => pickCompany(o.hospital)] : false, null];
const patientDo = (o, field, value, done) => edit('patient', {item: o.id, field, value}, done || 'cheat_done');
const patientItems = (o) => [o.disease || t('patients'), ...showItems(o), [t('p_cure'), () => patientDo(o, 'cure'), '', o.cured || o.going_home || o.dead], [t('p_diagnose'), () => patientDo(o, 'diagnose'), '', o.diagnosed || o.dead], [t('p_health'), () => patientDo(o, 'health', 1), '', o.dead], [t('p_home'), () => patientDo(o, 'send_home'), '', o.going_home || o.dead], null, [t('p_kill'), () => patientDo(o, 'kill'), 'bad', o.dead]];
const roomInfoItems = (o) => [o.name, ...showItems(o)];
const machineItems = (o) => [o.name, ...showItems(o), [t('m_repair'), () => edit('machine', {item: o.id, field: 'repair'}, 'cheat_done')], [t('m_replace'), () => edit('machine', {item: o.id, field: 'replace'}, 'cheat_done')],
  [t('m_strength'), async () => { const r = await ask({title: o.name, ok: t('save'), fields: numberField('value', 'strength', o.strength, 1, 99)}); if (r) await edit('machine', {item: o.id, field: 'strength', value: +r.value}, 'cheat_done'); }], null,
  [t('m_explode'), async () => { if (await ask({title: t('m_explode_ask', o.name), ok: t('m_explode'), bad: true})) await edit('machine', {item: o.id, field: 'explode'}, 'cheat_done'); }, 'bad']];
async function plotOwner(o) { const r = await ask({title: t('plot_n', o.id), ok: t('save'), fields: pickField('value', 'owner', [[0, t('nobody')], ...S.companies.map((c) => [c.id, c.name])], o.owner)}); if (r) await edit('plot', {item: o.id, value: +r.value}, 'cheat_done'); }
const plotItems = (o) => [t('plot_n', o.id), [t('show_on_map'), () => showOnMap(o.x, o.y)], [t('live_show'), () => liveShow(o.x, o.y)], null, [t('plot_give'), () => plotOwner(o)]];
const diseaseDo = (o, field, value) => edit('disease', {hospital: S.worldOf || S.companies[0].id, item: o.id, field, value}, 'cheat_done');
const diseaseItems = (o) => [o.name, o.discovered ? false : [t('d_discover'), () => diseaseDo(o, 'discover')],
  [t('d_set_price'), async () => { const r = await ask({title: o.name, ok: t('save'), fields: numberField('value', 'd_price', Math.round(o.price * 100), 50, 200)}); if (r) await diseaseDo(o, 'price', r.value / 100); }],
  [t('d_set_eff'), async () => { const r = await ask({title: o.name, ok: t('save'), fields: numberField('value', 'effectiveness', o.effectiveness, 0, 100)}); if (r) await diseaseDo(o, 'effectiveness', +r.value); }]];
const patientState = (o) => [o.dead ? 'dead' : o.cured ? 'cured' : o.going_home ? 'home' : o.diagnosed ? 'diagnosed' : 'ill', o.infected && 'infected', o.emergency && 'emergency'].filter(Boolean).map((x) => t('ps_' + x)).join(', ');
PAGES.world = () => {
  const k = S.worldTab = WORLD_TABS.includes(S.worldTab) ? S.worldTab : 'staff', rows = S.world[k];
  const text = (key, label, get) => [key, label, 'text', get], count = (key, label, get, show) => [key, label, 'num', get, show || num], of = ['o', 'company', 'node', (o) => companyName(o.hospital), (o) => (companyById(o.hospital) ? companyTag(o.hospital) : '–')];
  const setup = {
    staff: [[text('n', 'name', (o) => o.name), of, text('t', 'kind', (o) => t(o.kind) + (abilities(o) ? ` (${abilities(o)})` : '')), count('s', 'skill', (o) => o.skill, asPercent), count('f', 'fatigue', (o) => o.fatigue, asPercent), count('w', 'wage', (o) => o.wage, money), text('r', 'where', (o) => o.room || t('corridor'))], vehicleItems],
    patients: [[text('n', 'disease', (o) => o.disease || '–'), of, text('s', 'p_state', patientState), count('h', 'health', (o) => o.health, asPercent), count('p', 'happiness', (o) => o.happiness, asPercent), text('r', 'where', (o) => o.room || t('corridor'))], patientItems],
    rooms: [[text('n', 'name', (o) => o.name), of, count('q', 'queue', (o) => o.queue), text('s', 'room_state', (o) => t(o.crashed ? 'rs_crashed' : 'rs_ok')), text('at', 'place', (o) => `${o.x} × ${o.y}`)], roomInfoItems],
    machines: [[text('n', 'name', (o) => o.name), of, count('l', 'uses_left', (o) => o.left), count('s', 'strength', (o) => o.strength), text('r', 'where', (o) => o.room || t('corridor'))], machineItems],
    plots: [[count('n', 'number', (o) => o.id), ['o', 'owner', 'node', (o) => companyName(o.owner), (o) => (companyById(o.owner) ? companyTag(o.owner) : t('nobody'))], count('t', 'tiles_n', (o) => o.tiles), count('p', 'price', (o) => o.price, money)], plotItems],
    diseases: [[text('n', 'name', (o) => o.name), text('k', 'known', (o) => t(o.discovered ? 'yes' : 'no')), count('p', 'd_price', (o) => o.price, asPercent), count('e', 'effectiveness', (o) => o.effectiveness || 0, (v) => v + ' %'), count('r', 'cured', (o) => o.recoveries || 0), count('f', 'deaths', (o) => o.fatalities || 0)], diseaseItems]
  }[k];
  const name = (o) => o.name || o.disease || String(o.id), q = plainText(S.worldFind.trim());
  const find = h('input', {type: 'search', id: 'world-find', placeholder: t('search_name'), 'aria-label': t('search_name'), value: S.worldFind, oninput: (e) => { S.worldFind = e.target.value; const p = e.target.selectionStart; drawView(); $('world-find').focus(); $('world-find').setSelectionRange(p, p); }});
  const whose = h('select', {'aria-label': t('company'), onchange: (e) => { S.worldOf = +e.target.value || null; S.world = {}; loadView().catch(report); }}, k === 'diseases' ? null : h('option', {value: ''}, t('all_hospitals')), S.companies.map((c) => h('option', {value: String(c.id), selected: S.worldOf === c.id}, c.name)));
  return [header(t('world'), k === 'staff' ? button(t('staff_hire'), () => { toast(t('staff_hire_here')); go('map'); }, '', {disabled: !S.game.script}) : null), offlineNote(), editingNote(), S.game.script ? h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('div', {class: 'grow'}, segment(k, WORLD_TABS.map((x) => [x, t(x)]), (v) => { S.worldTab = v; drawView(); loadView().catch(report); })), k === 'plots' ? null : whose, find, button(t('refresh'), act(loadView), 'small', {'data-focus': 'wref'})),
    rows ? dataTable(k, q ? rows.filter((o) => plainText(name(o)).includes(q)) : rows, setup[0], setup[1], 'none_here') : h('div', {class: 'empty'}, t('working'))) : null];
};
