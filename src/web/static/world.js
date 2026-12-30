'use strict';
/* What is in the hospitals: staff, patients, rooms, machines, land and diseases. */
const WORLD_TABS = ['staff', 'patients', 'rooms', 'machines', 'plots', 'diseases', 'research', 'game'];
const ONE_HOSPITAL = ['diseases', 'research'];
async function loadWorld() {
  if (!S.game.script) return;
  const k = S.worldTab;
  if (k === 'game') { S.world.game = await ask1('world', {}); return; }
  const args = S.worldOf || ONE_HOSPITAL.includes(k) ? {hospital: pickedHospital()} : {}, d = await ask1(k, args), number = (l) => l.map((o) => ({...o, i: o.id}));
  S.world[k] = k === 'research' ? {...d, items: number(d.items)} : number(d);
}
const showItems = (o) => [[t('show_on_map'), () => showOnMap(o.x, o.y)], [t('live_show'), () => liveShow(o.x, o.y)], companyById(o.hospital) ? [t('open_company', companyName(o.hospital)), () => pickCompany(o.hospital)] : false, null];
const patientDo = (o, field, value, done) => edit('patient', {item: o.id, field, value}, done || 'cheat_done');
const patientItems = (o) => [o.disease || t('patients'), ...showItems(o), [t('edit'), () => editPatient(o), '', o.dead], [t('p_cure'), () => patientDo(o, 'cure'), '', o.cured || o.going_home || o.dead], [t('p_diagnose'), () => patientDo(o, 'diagnose'), '', o.diagnosed || o.dead], [t('p_health'), () => patientDo(o, 'heal'), '', o.dead], [t('p_reception'), () => patientDo(o, 'reception'), '', o.going_home || o.dead], [t('p_home'), () => patientDo(o, 'send_home'), '', o.going_home || o.dead], null, [t('p_kill'), () => patientDo(o, 'kill'), 'bad', o.dead]];
async function editPatient(o) {
  const all = (await gameCatalogue()).diseases;
  const r = await ask({title: o.disease || t('patients'), help: t('p_edit_help'), ok: t('save'), wide: true, fields: h('div', {class: 'form2'}, pickField('disease', 'disease', all.map((d) => [d.id, d.name]), o.disease_id), hospitalField(o.hospital), ['health', 'happiness', 'thirst', 'warmth'].map((k) => percentField(k, k, o[k] || 0)), percentField('progress', 'p_progress', o.progress || 0, 0, 200))});
  if (!r) return;
  const values = changed(r, o, {number: ['hospital'], percent: ['health', 'happiness', 'thirst', 'warmth', 'progress']});
  if (r.disease !== o.disease_id) values.disease = r.disease;
  if (Object.keys(values).length) await edit('patient', {item: o.id, values}, 'cheat_done');
}
const placeDo = (o, field, value) => edit('room', {item: o.id, field, value}, 'cheat_done');
const placeItems = (o) => [o.name, ...showItems(o), o.crashed ? [t('r_clear'), () => placeDo(o, 'clear')] : false,
  o.crashed ? false : [t('r_queue'), async () => { const r = await ask({title: o.name, ok: t('save'), fields: numberField('value', 'r_queue_max', o.queue_max, 0, 30)}); if (r) await placeDo(o, 'queue_max', +r.value); }],
  o.crashed ? false : [t('r_queue_home'), () => placeDo(o, 'queue_home'), '', !o.queue], o.crashed ? false : null,
  o.crashed ? false : [t('r_destroy'), async () => { if (await ask({title: t('r_destroy_ask', o.name), help: t('r_destroy_help'), ok: t('r_destroy'), bad: true})) await placeDo(o, 'destroy'); }, 'bad']];
const machineItems = (o) => [o.name, ...showItems(o), [t('m_repair'), () => edit('machine', {item: o.id, field: 'repair'}, 'cheat_done')], [t('m_replace'), () => edit('machine', {item: o.id, field: 'replace'}, 'cheat_done')],
  [t('edit'), async () => { const r = await ask({title: o.name, ok: t('save'), check: (x) => (+x.used >= +x.strength ? t('m_used_less') : ''), fields: [numberField('strength', 'strength', o.strength, 1, 99), numberField('used', 'm_used', o.used, 0, 98)]}); if (!r) return; const values = changed(r, o, {number: ['strength', 'used']}); if (Object.keys(values).length) await edit('machine', {item: o.id, values}, 'cheat_done'); }], null,
  [t('m_explode'), async () => { if (await ask({title: t('m_explode_ask', o.name), ok: t('m_explode'), bad: true})) await edit('machine', {item: o.id, field: 'explode'}, 'cheat_done'); }, 'bad']];
async function plotOwner(o) { const r = await ask({title: t('plot_n', o.id), ok: t('save'), fields: pickField('value', 'owner', [[0, t('nobody')], ...S.companies.map((c) => [c.id, c.name])], o.owner)}); if (r) await edit('plot', {item: o.id, value: +r.value}, 'cheat_done'); }
const plotItems = (o) => [t('plot_n', o.id), [t('show_on_map'), () => showOnMap(o.x, o.y)], [t('live_show'), () => liveShow(o.x, o.y)], null, [t('plot_give'), () => plotOwner(o)]];
const pickedHospital = () => S.worldOf || (S.companies[0] || {}).id || 1;
const diseaseDo = (o, values) => edit('disease', {hospital: pickedHospital(), item: o.id, values}, 'cheat_done');
const diseaseItems = (o) => [o.name, o.discovered ? false : [t('d_discover'), () => diseaseDo(o, {discover: true})],
  [t('edit'), async () => {
    const r = await ask({title: o.name, ok: t('save'), fields: [percentField('price', 'd_price', o.price, 50, 200), numberField('effectiveness', 'effectiveness', o.effectiveness || 0, 0, 100, 'any'), o.drug ? numberField('drug_cost', 'd_drug_cost', o.drug_cost, 0, 10000) : null]});
    if (!r) return;
    const values = changed(r, o, {percent: ['price'], number: ['effectiveness', ...(o.drug ? ['drug_cost'] : [])]}); if (Object.keys(values).length) await diseaseDo(o, values);
  }], [t(o.concentrate ? 'd_calm' : 'd_concentrate'), () => diseaseDo(o, {concentrate: !o.concentrate}), '', !o.discovered]];

/* ---- research ---- */
const researchDo = (o, values) => edit('research', {hospital: pickedHospital(), item: o.id, values}, 'cheat_done');
const researchItems = (o) => [o.name, o.discovered ? false : [t('d_discover'), () => researchDo(o, {discover: true})],
  [t('edit'), async () => {
    const r = await ask({title: o.name, help: t('rs_edit_help'), ok: t('save'), fields: [numberField('cost', 'price', o.cost, 0, 1e6), o.strength ? numberField('strength', 'rs_strength', o.strength, 1, 99) : null, numberField('points', 'rs_points', o.points, 0, 1e7)]});
    if (!r) return;
    const values = changed(r, o, {number: ['cost', 'points', ...(o.strength ? ['strength'] : [])]}); if (Object.keys(values).length) await researchDo(o, values);
  }]];
async function researchShares(areas) {
  const r = await ask({title: t('rs_shares'), help: t('rs_shares_help'), ok: t('save'), check: (x) => (areas.reduce((n, a) => n + +x[a.id], 0) > 100 ? t('rs_shares_help') : ''), fields: areas.map((a) => numberField(a.id, 'rs_' + a.id, a.share, 0, 100))});
  if (r) await edit('research', {hospital: pickedHospital(), field: 'share', values: Object.fromEntries(areas.map((a) => [a.id, +r[a.id]]))}, 'cheat_done');
}
const researchBar = (d) => h('div', {class: 'pad stack', style: {gap: '10px'}}, d.built ? null : h('div', {class: 'soft hint'}, t('rs_not_built')),
  h('div', {class: 'parts'}, d.areas.map((a) => h('div', {class: 'part'}, h('span', {class: 'grow'}, t('rs_' + a.id)), h('span', {class: 'soft'}, a.now || t('rs_nothing')), h('span', {class: 'num'}, a.share + ' %')))), h('div', {class: 'row'}, button(t('rs_shares'), act(() => researchShares(d.areas)), 'small', {'data-focus': 'rsshare'})));

/* ---- many at once ---- */
/** What a change of many is about: the rows which the search has found, or the whole hospital, or everybody. */
const manyOf = (rows) => (S.worldFind.trim() ? {items: rows.map((o) => o.id)} : {hospital: S.worldOf || 0});
const manyName = (rows) => (S.worldFind.trim() ? t('many_found', num(rows.length)) : S.worldOf ? companyName(S.worldOf) : t('all_hospitals'));
async function editMany(what, rows, fields, read, title = 'many_edit') {
  const r = await ask({title: `${t(title)}: ${manyName(rows)}`, help: t('many_help'), ok: t('save'), fields});
  if (!r) return;
  const values = read(r); if (Object.keys(values).length) await manyDone(what, {...manyOf(rows), kind: r.kind, values});
}
async function manyDone(what, args) {
  const r = await edit(what, args, false);
  toast(r && r.changed !== undefined ? t(r.left ? 'many_done_left' : 'many_done', num(r.changed), num(r.left || 0)) : t('cheat_done'));
}
const maybeNumber = (name, label, min, max) => h('label', {class: 'field'}, label, h('input', {name, type: 'number', min: String(min), max: String(max), step: 'any', placeholder: t('many_keep')}));
const filled = (r, plain, percents = []) => ({...Object.fromEntries(plain.filter((k) => r[k] !== '' && r[k] !== undefined).map((k) => [k, +r[k]])), ...Object.fromEntries(percents.filter((k) => r[k] !== '').map((k) => [k, r[k] / 100]))});
const percents = (keys) => keys.map((k) => maybeNumber(k, t(k) + ' (%)', 0, 100));
const sure = (what, rows, args, label) => async () => { if (await ask({title: `${label}: ${manyName(rows)}`, help: t('many_sure'), ok: label, bad: true})) await manyDone(what, {...manyOf(rows), ...args}); };
/** The hospital of diseases and research is always one; these say in how many. */
const inHospitals = (what, fields, read, title) => async () => {
  const r = await ask({title: t(title), ok: t('save'), fields: [hospitalField(pickedHospital(), true), ...fields]}); if (!r) return;
  const args = read(r); if (args) await edit(what, {hospital: +r.hospital, ...args}, 'cheat_done');
};
const MANY = {
  staff: (rows) => [[t('staff_rest'), () => manyDone('staff', {...manyOf(rows), values: {fatigue: 0, happiness: 1}})], [t('staff_fair'), () => manyDone('staff', {...manyOf(rows), field: 'fair_wage'})],
    [t('many_edit') + '…', () => editMany('staff', rows, [S.worldFind.trim() ? null : pickField('kind', 'kind', [['', t('many_every')], ...['Doctor', 'Nurse', 'Handyman', 'Receptionist'].map((k) => [k, t(k)])]), maybeNumber('wage', t('wage'), 0, 100000), percents(['skill', 'fatigue', 'happiness'])], (r) => filled(r, ['wage'], ['skill', 'fatigue', 'happiness']))]],
  patients: (rows) => [[t('p_health'), () => manyDone('patient', {...manyOf(rows), field: 'heal'})], [t('p_diagnose'), () => manyDone('patient', {...manyOf(rows), field: 'diagnose'})], [t('p_cure'), () => manyDone('patient', {...manyOf(rows), field: 'cure'})],
    [t('many_edit') + '…', () => editMany('patient', rows, percents(['health', 'happiness', 'thirst', 'warmth']), (r) => filled(r, [], ['health', 'happiness', 'thirst', 'warmth']))],
    [t('p_transfer') + '…', () => editMany('patient', rows, hospitalField(S.companies.length > 1 && S.worldOf === S.companies[0].id ? S.companies[1].id : 0), (r) => ({hospital: +r.hospital}), 'p_transfer')], null, [t('p_home'), sure('patient', rows, {field: 'send_home'}, t('p_home')), 'bad']],
  machines: (rows) => [[t('m_repair'), () => manyDone('machine', {...manyOf(rows), field: 'repair'})], [t('m_replace'), () => manyDone('machine', {...manyOf(rows), field: 'replace'})], [t('m_strength') + '…', () => editMany('machine', rows, maybeNumber('strength', t('strength'), 1, 99), (r) => filled(r, ['strength']), 'm_strength')]],
  diseases: () => [[t('d_discover_all'), inHospitals('disease', [], () => ({field: 'discover'}), 'd_discover_all')],
    [t('many_edit') + '…', inHospitals('disease', [maybeNumber('price', t('d_price') + ' (%)', 50, 200), maybeNumber('effectiveness', t('effectiveness'), 0, 100), maybeNumber('drug_cost', t('d_drug_cost'), 0, 10000)], (r) => { const values = filled(r, ['effectiveness', 'drug_cost'], ['price']); return Object.keys(values).length ? {values} : null; }, 'many_edit')]],
  research: () => [[t('ch_all_research'), inHospitals('research', [], () => ({field: 'all'}), 'ch_all_research')]]
};

/* ---- the whole game ---- */
const gameDo = (values) => edit('world', {values}, 'cheat_done');
const GAME_SWITCHES = ['super_doctor', 'many_patients', 'earthquakes_off'];
const goalName = (g) => t('goal_' + g.name);
async function editGoal(g) {
  const r = await ask({title: goalName(g), help: t(g.kind === 'win' ? 'goal_win_help' : 'goal_lose_help'), ok: t('save'), fields: numberField('value', g.least ? 'goal_least' : 'goal_most', g.value, -1e9, 1e9, 'any')});
  if (r && +r.value !== g.value) await edit('goal', {kind: g.kind, group: g.group, name: g.name, value: +r.value}, 'cheat_done');
}
async function dropGoal(g) { if (await ask({title: t('goal_drop_ask', goalName(g)), help: t('goal_drop_help'), ok: t('remove'), bad: true})) await edit('goal', {kind: g.kind, group: g.group, name: g.name, remove: true}, 'cheat_done'); }
const cheatFor = (what, args, label, bad) => button(t(label), act(async () => { if (!bad || await ask({title: t('cheat_ask', t(label)), help: t('cheats_help'), ok: t(label), bad: true})) await edit(what, args, 'cheat_done'); }), 'small' + (bad ? ' bad' : ''), {'data-focus': 'gm' + label});
function gamePage(d) {
  const goals = (kind) => { const l = d.goals.filter((g) => g.kind === kind); return [h('div', {class: 'sub'}, t(kind === 'win' ? 'goals_win' : 'goals_lose')), l.length ? h('ul', {class: 'rows'}, l.map((g) => h('li', {}, h('div', {class: 'who'}, h('b', {}, goalName(g)), h('span', {class: 'soft'}, `${t(g.least ? 'goal_least' : 'goal_most')} ${num(g.value)}`)), button(t('edit'), act(() => editGoal(g)), 'small', {'data-focus': 'goal' + g.kind + g.group + g.name}), button(t('remove'), act(() => dropGoal(g)), 'small bad')))) : h('div', {class: 'empty'}, t('none_here'))]; };
  return h('div', {class: 'pad stack'}, h('dl', {class: 'facts'}, h('dt', {}, t('mv_date')), h('dd', {}, gameDate(d.date)), h('dt', {}, t('gm_spawn')), h('dd', {class: 'row'}, h('span', {}, num(d.spawn_rate)), button(t('change'), act(async () => { const r = await ask({title: t('gm_spawn'), help: t('gm_spawn_help'), ok: t('save'), fields: numberField('value', 'gm_spawn', d.spawn_rate, 0, 100, 'any')}); if (r) await gameDo({spawn_rate: +r.value}); }), 'small', {'data-focus': 'gmspawn'}))),
    h('div', {class: 'checks'}, GAME_SWITCHES.map((k) => h('label', {class: 'choice'}, h('input', {type: 'checkbox', checked: d[k], 'data-focus': 'gm' + k, onchange: (e) => act(() => gameDo({[k]: e.target.checked}).finally(() => loadView().catch(() => {})))()}), h('span', {}, h('b', {}, t('gm_' + k)), h('span', {class: 'soft hint block'}, t('gm_' + k + '_help')))))),
    h('div', {class: 'row'}, cheatFor('world', {values: {new_staff: true}}, 'gm_new_staff'), cheatFor('litter', {hospital: 0, all: true}, 'gm_tidy'), cheatFor('cheat', {hospital: 0, name: 'money'}, 'gm_money'), cheatFor('cheat', {hospital: 0, name: 'max_reputation'}, 'gm_reputation'), cheatFor('machine', {hospital: 0, field: 'repair'}, 'gm_repair')),
    h('div', {class: 'row'}, cheatFor('date', {value: 'month'}, 'ch_end_month', true), cheatFor('date', {value: 'year'}, 'ch_end_year', true), cheatFor('earthquake', {value: 'start'}, 'ch_earthquake', true)),
    h('div', {}, h('p', {class: 'soft hint'}, t('goals_help')), goals('win'), goals('lose')));
}
const patientState = (o) => [o.dead ? 'dead' : o.cured ? 'cured' : o.going_home ? 'home' : o.diagnosed ? 'diagnosed' : 'ill', o.infected && 'infected', o.emergency && 'emergency'].filter(Boolean).map((x) => t('ps_' + x)).join(', ');
PAGES.world = () => {
  const k = S.worldTab = WORLD_TABS.includes(S.worldTab) ? S.worldTab : 'staff', data = S.world[k], rows = k === 'game' ? null : k === 'research' ? data && data.items : data;
  const text = (key, label, get) => [key, label, 'text', get], count = (key, label, get, show) => [key, label, 'num', get, show || num], of = ['o', 'company', 'node', (o) => companyName(o.hospital), (o) => (companyById(o.hospital) ? companyTag(o.hospital) : '–')];
  const setup = {
    staff: [[text('n', 'name', (o) => o.name), of, text('t', 'kind', (o) => t(o.kind) + (abilities(o) ? ` (${abilities(o)})` : '')), count('s', 'skill', (o) => o.skill, asPercent), count('f', 'fatigue', (o) => o.fatigue, asPercent), count('w', 'wage', (o) => o.wage, money), text('r', 'where', (o) => o.room || t('corridor'))], vehicleItems],
    patients: [[text('n', 'disease', (o) => o.disease || '–'), of, text('s', 'p_state', patientState), count('h', 'health', (o) => o.health, asPercent), count('p', 'happiness', (o) => o.happiness, asPercent), text('r', 'where', (o) => o.room || t('corridor'))], patientItems],
    rooms: [[text('n', 'name', (o) => o.name), of, count('q', 'queue', (o) => o.queue, (v) => num(v)), count('qm', 'r_queue_max', (o) => o.queue_max), text('s', 'room_state', (o) => t(o.crashed ? 'rs_crashed' : 'rs_ok')), text('at', 'place', (o) => `${o.x} × ${o.y}`)], placeItems],
    machines: [[text('n', 'name', (o) => o.name), of, count('l', 'uses_left', (o) => o.left), count('s', 'strength', (o) => o.strength), text('r', 'where', (o) => o.room || t('corridor'))], machineItems],
    plots: [[count('n', 'number', (o) => o.id), ['o', 'owner', 'node', (o) => companyName(o.owner), (o) => (companyById(o.owner) ? companyTag(o.owner) : t('nobody'))], count('t', 'tiles_n', (o) => o.tiles), count('p', 'price', (o) => o.price, money)], plotItems],
    diseases: [[text('n', 'name', (o) => o.name), text('k', 'known', (o) => t(o.discovered ? 'yes' : 'no')), count('p', 'd_price', (o) => o.price, asPercent), count('e', 'effectiveness', (o) => o.effectiveness || 0, (v) => v + ' %'), count('r', 'cured', (o) => o.recoveries || 0), count('f', 'deaths', (o) => o.fatalities || 0)], diseaseItems],
    research: [[text('n', 'name', (o) => o.name), text('a', 'rs_area', (o) => t('rs_' + o.area)), text('k', 'known', (o) => t(o.discovered ? 'yes' : 'no')), count('p', 'rs_points', (o) => (o.needed ? o.points / o.needed : -1), (v) => (v < 0 ? '–' : asPercent(v))), count('s', 'rs_strength', (o) => o.strength, (v) => (v ? num(v) : '–')), count('c', 'price', (o) => o.cost, money)], researchItems],
    game: [[], null]
  }[k];
  const name = (o) => o.name || o.disease || String(o.id), q = plainText(S.worldFind.trim());
  const find = h('input', {type: 'search', id: 'world-find', placeholder: t('search_name'), 'aria-label': t('search_name'), value: S.worldFind, oninput: (e) => { S.worldFind = e.target.value; const p = e.target.selectionStart; drawView(); $('world-find').focus(); $('world-find').setSelectionRange(p, p); }});
  const whose = h('select', {'aria-label': t('company'), onchange: (e) => { S.worldOf = +e.target.value || null; S.world = {}; loadView().catch(report); }}, ONE_HOSPITAL.includes(k) ? null : h('option', {value: ''}, t('all_hospitals')), S.companies.map((c) => h('option', {value: String(c.id), selected: S.worldOf === c.id}, c.name)));
  const found = rows && (q ? rows.filter((o) => plainText(name(o)).includes(q)) : rows);
  return [header(t('world'), k === 'staff' ? button(t('staff_hire'), act(() => hire({}, S.worldOf)), '', {disabled: !S.game.script}) : k === 'patients' ? button(t('spawn'), act(() => sendPatients({id: S.worldOf || 0})), '', {disabled: !S.game.script}) : null), offlineNote(), editingNote(),
    S.game.script ? h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('div', {class: 'grow'}, segment(k, WORLD_TABS.map((x) => [x, t(x)]), (v) => { S.worldTab = v; S.worldFind = ''; drawView(); loadView().catch(report); })), k === 'plots' || k === 'game' ? null : whose, k === 'game' ? null : find,
      MANY[k] && found && found.length ? button(t('many') + ' ▾', (e) => popup(e, [ONE_HOSPITAL.includes(k) ? t('many') : manyName(found), ...MANY[k](found)]), 'small', {'data-focus': 'many'}) : null, button(t('refresh'), act(loadView), 'small', {'data-focus': 'wref'})),
    !data ? h('div', {class: 'empty'}, t('working')) : k === 'game' ? gamePage(data) : [k === 'research' ? researchBar(data) : null, dataTable(k, found, setup[0], setup[1], 'none_here')]) : null];
};
