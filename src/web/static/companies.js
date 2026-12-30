'use strict';
/* Companies: figures, passwords, access, editing and vehicles. */

function editingNote() { return !S.game.connected || S.game.script || !S.game.room ? (S.game.connected && !S.game.room ? h('div', {class: 'note row', style: {marginBottom: '18px'}}, h('span', {class: 'grow'}, t('room_none')), button(t('room_new'), act(newRoom), 'go')) : null) : h('div', {class: 'note', style: {marginBottom: '18px'}}, t('e_th_no_referee')); }
const needEditing = () => { if (S.game.script) return true; toast(t('e_th_no_referee'), true); return false; };

async function loadCompany() {
  if (!S.pick || !S.game.connected) return;
  const id = S.pick, d = await api('company?id=' + id);
  if (S.pick === id) S.company = d;
}
async function loadVehicles() {
  if (!S.game.script || !S.pick) return;
  const id = S.pick, d = await ask1('staff', {hospital: id});
  if (S.pick === id) S.vehicles = {company: id, rows: d.map((o) => ({...o, i: o.id}))};
}
async function loadCompanies() {
  if (!S.pick || !companyById(S.pick)) { const c = [...S.companies].sort((a, b) => b.value - a.value)[0]; S.pick = c ? c.id : null; }
  await Promise.all([loadCompany(), S.companyTab === 'vehicles' ? loadVehicles() : api('history?hours=' + S.hours).then((d) => { S.history = d; })]);
}
function pickCompany(id) {
  if (S.view !== 'companies') { S.pick = id; go('companies'); return; }
  if (S.pick !== id) { S.pick = id; S.company = null; S.vehicles = null; }
  drawView(); loadView().catch(report);
}

/* ---- operations ---- */
const HOSPITAL_NUMBERS = {balance: ['money', -1e9, 1e9], loan: ['loan', 0, 1e8], value: ['value', 0, 1e9], reputation: ['reputation', 0, 1000], cured: ['cured', 0, 1e6], not_cured: ['not_cured', 0, 1e6], deaths: ['deaths', 0, 1e6], visitors: ['visitors', 0, 1e7], explosions: ['explosions', 0, 1e6]};
const HOSPITAL_SWITCHES = ['opened', 'boiler', 'epidemics_disabled', 'invulnerable_machines', 'no_rest', 'queuejump'];
const POLICY_NUMBERS = {send_home: [0, 100], guess_cure: [0, 100], stop_procedure: [100, 200], goto_staffroom: [0, 100]};
/** Everything about a hospital in one form. Only what was changed is sent, in one stop of the game. */
async function editCompany(c) {
  if (!needEditing()) return;
  const d = (await ask1('summary')).hospitals.find((x) => x.id === c.id);
  if (!d) throw new ApiError(t('e_th_no_answer'));
  const p = d.policies, box = (title, ...kids) => h('div', {}, h('h3', {}, t(title)), ...kids);
  const r = await ask({title: t('edit_company', c.name), ok: t('save'), wide: true, check: (x) => (+x.send_home > +x.guess_cure ? t('policy_order') : ''), fields: h('div', {class: 'stack'},
    box('ed_figures', h('div', {class: 'form2'}, h('label', {class: 'field'}, t('hospital_name'), h('input', {name: 'name', value: d.name, maxlength: '60', required: true})), Object.entries(HOSPITAL_NUMBERS).map(([k, [l, a, b]]) => numberField(k, l, d[k], a, b)),
      percentField('heating', 'heating', d.heating), percentField('interest', 'interest', d.interest, 0, 100, 0.01))),
    box('ed_switches', h('div', {class: 'checks'}, HOSPITAL_SWITCHES.map((k) => checkField(k, 'hs_' + k, d[k])))),
    box('ed_policies', h('div', {class: 'form2'}, Object.entries(POLICY_NUMBERS).map(([k, [a, b]]) => percentField(k, 'pol_' + k, p[k], a, b))), h('div', {class: 'checks'}, checkField('staff_allowed_to_move', 'pol_staff_allowed_to_move', p.staff_allowed_to_move))))});
  if (!r) return;
  const values = changed(r, {...d, ...p}, {text: ['name'], number: Object.keys(HOSPITAL_NUMBERS), percent: ['heating', 'interest', ...Object.keys(POLICY_NUMBERS)], check: [...HOSPITAL_SWITCHES, 'staff_allowed_to_move']});
  if (Object.keys(values).length) await edit('hospital', {hospital: c.id, values});
}
async function changeMoney(c) {
  if (!needEditing()) return;
  const r = await ask({title: t('money_title', c.name), help: t('money_help', money(c.money)), ok: t('save'), fields: [
    h('label', {class: 'field'}, t('what_to_do'), h('select', {name: 'how'}, ['add', 'take', 'set'].map((k) => h('option', {value: k}, t('money_' + k))))),
    h('label', {class: 'field'}, t('amount'), h('input', {name: 'amount', type: 'number', min: '0', max: '1000000000000000', step: '1', required: true}), h('span', {class: 'soft hint'}, t('pounds_hint')))]});
  if (!r) return;
  const d = (await ask1('summary')).hospitals.find((x) => x.id === c.id), n = +r.amount;
  await api('edit', {what: 'hospital', args: {hospital: c.id, field: 'balance', value: r.how === 'set' ? n : d.balance + (r.how === 'add' ? n : -n)}});
  toast(t('money_changed')); await loadView();
}
async function companyPassword(c) {
  const r = await ask({title: t('password_title', c.name), help: t('password_help', c.id), ok: t('save'), check: samePasswords, fields: [
    passwordField('password', 'new_password', {maxlength: '32', pattern: '\\S{4,32}', required: true, placeholder: t('company_password_rule')}), passwordField('repeat', 'repeat_password', {maxlength: '32', required: true}),
    h('label', {class: 'row'}, h('input', {type: 'checkbox', name: 'lock'}), t('password_lock'))]});
  if (!r) return;
  await api('company/password', {company: c.id, password: r.password, repeat: r.repeat, lock: !!r.lock});
  toast(t('company_password_saved')); await loadView();
}
async function removeCompanyPassword(c) {
  if (!await ask({title: t('password_remove_ask', c.name), help: t('password_remove_help'), ok: t('remove'), bad: true})) return;
  await api('company/password', {company: c.id, password: '', repeat: ''}); toast(t('password_removed')); await loadView();
}
async function openCompany(c, open) {
  try {
    if (!await ask({title: t(open ? 'open_ask' : 'lock_ask', c.name), help: t(open ? 'open_help' : 'lock_help'), ok: t(open ? 'open_do' : 'lock_do')})) return;
    await api('company/open', {company: c.id, open}); toast(t(open ? 'open_done' : 'lock_done'));
  } finally { await loadView().catch(() => {}); drawView(); }
}
async function removeAccess(c) {
  if (!await ask({title: t('remove_access_ask', c.name), help: t('remove_access_help'), ok: t('remove_access'), bad: true})) return;
  const r = await api('action', {action: 'disallow_all', company: c.id}); toast(t('access_removed', r.removed)); await loadView();
}
async function writeToCompany(c) { S.chatTo = 'company:' + c.id; go('chat'); }
const companyItems = (c) => [c.name,
  [t('open'), () => pickCompany(c.id)], c.state === 'on' ? false : [t('play_as'), () => playAs(c.id)], [t('live_show'), () => watchHospital(c.id)], null,
  [t('edit'), () => editCompany(c)], [t('change_money'), () => changeMoney(c)], [t('set_password'), () => companyPassword(c)], [t('remove_access'), () => removeAccess(c)],
  S.clients.some((x) => x.company === c.id) ? [t('write'), () => writeToCompany(c)] : false, [t('fax'), () => sendFax(c.id)], null,
  [t('cheats') + '…', (ev) => popup(ev, [c.name, ...CHEATS.flatMap((g) => [...g.map((n) => [t('ch_' + n), () => cheat(c, n), HARD_CHEATS.includes(n) ? 'bad' : '']), null]).slice(0, -1)])]];

/* ---- staff ---- */
const ABILITIES = ['surgeon', 'psychiatrist', 'researcher'];
async function editStaff(o) {
  const r = await ask({title: o.name, ok: t('save'), wide: true, fields: h('div', {class: 'stack'}, h('div', {class: 'form2'}, h('label', {class: 'field'}, t('name'), h('input', {name: 'name', value: o.name, maxlength: '40', required: true})), numberField('wage', 'wage', o.wage, 0, 100000),
    percentField('skill', 'skill', o.skill), percentField('fatigue', 'fatigue', o.fatigue), percentField('happiness', 'happiness', o.happiness), hospitalField(o.hospital)),
    o.kind === 'Doctor' ? h('div', {class: 'checks'}, ABILITIES.map((k) => checkField(k, k, o[k] > 0))) : null)});
  if (!r) return;
  const values = changed(r, o, {text: ['name'], number: ['wage', 'hospital'], percent: ['skill', 'fatigue', 'happiness'], check: o.kind === 'Doctor' ? ABILITIES : []});
  if (Object.keys(values).length) await edit('staff', {item: o.id, values});
}
async function hire(place, id) {
  const r = await ask({title: t('staff_hire'), ok: t('staff_hire'), fields: [id ? null : pickField('hospital', 'company', S.companies.map((c) => [c.id, c.name])), pickField('kind', 'kind', ['Doctor', 'Nurse', 'Handyman', 'Receptionist'].map((k) => [k, t(k)])), numberField('skill', 'skill', 60, 0, 100), h('label', {class: 'field'}, t('wage'), h('input', {name: 'wage', type: 'number', min: '0', max: '100000', placeholder: t('wage_usual')})),
    h('div', {class: 'row'}, ['surgeon', 'psychiatrist', 'researcher'].map((k) => h('label', {class: 'row'}, h('input', {type: 'checkbox', name: k}), t(k))))]});
  if (r) await edit('hire', {hospital: id || +r.hospital, wage: r.wage === '' ? undefined : +r.wage, kind: r.kind, skill: r.skill / 100, surgeon: !!r.surgeon, psychiatrist: !!r.psychiatrist, researcher: !!r.researcher, ...place});
}
const vehicleItems = (o) => [o.name, [t('show_on_map'), () => showOnMap(o.x, o.y)], [t('live_show'), () => liveShow(o.x, o.y)], null, [t('staff_edit'), () => editStaff(o)],
  [t('staff_rest'), () => edit('staff', {item: o.id, values: {fatigue: 0, happiness: 1}})], [t('staff_fair'), () => edit('staff', {item: o.id, field: 'fair_wage'})], [t('staff_carry'), () => { M.carry = {what: 'staff', id: o.id, name: o.name}; showOnMap(o.x, o.y); toast(t('carry_help', o.name)); }], null,
  [t('staff_fire'), async () => { if (await ask({title: t('staff_fire_ask', o.name), ok: t('staff_fire'), bad: true})) await edit('staff', {item: o.id, field: 'fire'}); }, 'bad']];
const abilities = (o) => ['surgeon', 'psychiatrist', 'researcher'].filter((k) => o[k] > 0).map((k) => t(k)).join(', ');
const staffTable = (rows) => dataTable('staff', rows, [['n', 'name', 'text', (o) => o.name], ['t', 'kind', 'text', (o) => t(o.kind) + (abilities(o) ? ` (${abilities(o)})` : '')], ['s', 'skill', 'num', (o) => o.skill, asPercent], ['f', 'fatigue', 'num', (o) => o.fatigue, asPercent], ['h', 'happiness', 'num', (o) => o.happiness, asPercent], ['w', 'wage', 'num', (o) => o.wage, money], ['r', 'where', 'text', (o) => o.room || t('corridor')]], vehicleItems, 'none_here');
function vehicleTable() {
  if (!S.game.script) return h('div', {class: 'empty'}, t('e_th_no_referee'));
  if (!S.vehicles || S.vehicles.company !== S.pick) return h('div', {class: 'empty'}, t('working'));
  return staffTable(S.vehicles.rows);
}

/* ---- page ---- */
const COLS = [['name', 'company', (c) => c.name], ['money', 'money', (c) => c.money], ['value', 'value', (c) => c.value], ['rating', 'reputation', (c) => c.rating], ['vehicles', 'vehicles', (c) => total(c.vehicles)]];
/** Marks a company that is open to everyone and the players who are in it now. */
function companyTags(c) {
  const inside = S.clients.filter((x) => x.company === c.id).map((x) => x.name);
  if (!c.open && !inside.length && !c.powers.length) return null;
  return h('span', {class: 'name-tags'}, c.powers.length && S.game.powers ? h('span', {class: 'tag power', title: t('pow_name') + ': ' + c.powers.map((k) => t('pow_' + k)).join(', ')}, t('pow_tag')) : null, c.open ? h('span', {class: 'tag temporary', title: t('open_on')}, t('tag_open')) : null,
    inside.length ? h('span', {class: 'tag members', title: t('players_online') + ': ' + inside.join(', ')}, inside.length === 1 ? inside[0] : t('tag_members', inside.length)) : null);
}
function companyTable() {
  if (!S.companies.length) return h('div', {class: 'empty'}, t('no_companies'));
  const [key, dir] = S.sort, get = COLS.find((c) => c[0] === key)[2], here = S.view === 'companies';
  const list = [...S.companies].sort((a, b) => { const x = get(a), y = get(b); return (typeof x === 'string' ? x.localeCompare(y, locale()) : x - y) * dir; });
  return h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, COLS.map(([k, label]) => h('th', {class: k === 'name' ? null : 'num', 'aria-sort': k === key ? (dir > 0 ? 'ascending' : 'descending') : null}, h('button', {type: 'button', 'data-on': k === key ? '1' : null, 'data-focus': 'sort-' + k, onclick: () => { S.sort = [k, k === key ? -dir : k === 'name' ? 1 : -1]; drawView(); }}, t(label)))), h('th', {}, h('span', {class: 'sr'}, t('action'))))),
    h('tbody', {}, list.map((c) => h('tr', {'data-pick': '1', class: here && S.pick === c.id ? 'on' : null, onclick: () => pickCompany(c.id), oncontextmenu: contextMenu(() => companyItems(c))},
      h('td', {}, h('div', {class: 'co'}, livery(c), h('button', {type: 'button', class: 'plain', 'data-focus': 'co-' + c.id, 'aria-pressed': String(here && S.pick === c.id)}, c.name), companyTags(c))),
      h('td', {class: 'num'}, money(c.money)), h('td', {class: 'num'}, money(c.value)), h('td', {class: 'num'}, num(c.rating)), h('td', {class: 'num'}, num(total(c.vehicles))), h('td', {class: 'num'}, more(() => companyItems(c), 'cm-' + c.id)))))));
}
PAGES.companies = () => {
  const c = companyById(S.pick), d = S.company && S.company.id === S.pick ? S.company : null;
  const members = c ? S.clients.filter((x) => x.company === c.id) : [];
  const kinds = ['doctors', 'nurses', 'handymen', 'receptionists'];
  const facts = !c ? [] : [['company_number', c.id], ['played_by', `${c.manager} (${t('seat_' + (c.state || 'left'))})`], ['money', money(c.money)], ['loan', money(c.loan)], ['value', money(c.value)], ['reputation', num(c.rating)], ['cured', num(c.delivered)], ['deaths', num(c.deaths)], ['patients', num(c.stations[1])], ['rooms', num(c.stations[0])], ['plots', num(c.stations[2])], ...kinds.map((k, i) => [k, num(c.vehicles[i])]), ['wages', money(c.wages)]];
  return [header(t('companies')), offlineNote(), editingNote(), h('div', {class: 'split'},
    h('div', {class: 'stack'}, h('section', {class: 'sheet'}, companyTable()), c ? companyDetails(c) : null),
    c ? h('div', {class: 'stack'},
      h('section', {class: 'sheet'}, h('div', {class: 'title', oncontextmenu: contextMenu(() => companyItems(c))}, livery(c), h('h2', {class: 'grow'}, c.name), more(() => companyItems(c), 'cmore')), h('div', {class: 'pad stack'},
        h('dl', {class: 'facts'}, facts.map(([k, v]) => [h('dt', {}, t(k)), h('dd', {}, String(v))])),
        h('div', {class: 'row'}, button(t('edit'), act(() => editCompany(c)), 'go', {'data-focus': 'cedit'}), button(t('change_money'), act(() => changeMoney(c)), '', {'data-focus': 'cmoney'}), button(t('play_as'), act(() => playAs(c.id)), '', {'data-focus': 'cplay', disabled: c.state === 'on'})))),
      cheatBox(c),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('company_access'))), !d ? h('div', {class: 'empty'}, t('working')) : [
        h('div', {class: 'pad stack', style: {gap: '10px'}},
          h('label', {class: 'row', style: {flexWrap: 'nowrap'}}, h('span', {class: 'grow'}, h('b', {}, t('open_label')), h('div', {class: 'soft hint'}, t(d.open ? 'open_on' : 'open_off'))), h('span', {class: 'switch', style: {flex: 'none'}}, h('input', {type: 'checkbox', checked: d.open, 'data-focus': 'copen', onchange: (e) => act(() => openCompany(c, e.target.checked))()}), h('span')))),
        h('div', {class: 'pad stack', style: {gap: '10px', borderTop: '1px solid var(--line)'}},
          h('div', {class: 'row'}, h('span', {class: 'soft'}, t('password')), d.password ? secretText('company-' + c.id, () => d.password.password) : h('span', {class: 'grow'}, t('password_none')), button(t(d.password ? 'change' : 'set'), act(() => companyPassword(c)), 'small', {'data-focus': 'cpw'}), d.password ? button(t('remove'), act(() => removeCompanyPassword(c)), 'small bad', {'data-focus': 'cpwd'}) : null),
          h('p', {class: 'soft hint'}, d.password ? t('password_how', c.id) : t('password_why'))),
        h('div', {class: 'sub'}, t('allowed_players')),
        d.keys.length ? h('div', {class: 'keys'}, d.keys.map((k) => accessRow(c, d, k))) : h('div', {class: 'empty'}, t('nobody_allowed')),
        h('div', {class: 'pad row'}, button(t('add_key'), act(async () => { const r = await ask({title: t('add_key_title', c.name), help: t('add_key_help'), ok: t('allow'), fields: h('label', {class: 'field'}, t('player_key'), h('input', {name: 'key', pattern: '[0-9A-Fa-f]{64}', required: true, autocomplete: 'off', spellcheck: 'false'}))}); if (r) { await api('access', {key: r.key, add: [c.id]}); toast(t('allowed')); await loadView(); } }), 'small', {'data-focus': 'addkey'}), d.keys.length ? button(t('remove_access'), act(() => removeAccess(c)), 'small bad', {'data-focus': 'noaccess'}) : null)])) : null)];
};
/** One player with access. Permanent access stays, temporary access ends when the company is locked. */
function accessRow(c, d, k) {
  const name = k.name || t('unknown_player'), id = 'c' + k.key.slice(0, 12), kind = k.temporary ? 'key_temporary' : 'key_permanent';
  const stuck = k.temporary && d.open && k.online;
  const drop = async () => {
    if (!await ask({title: t('drop_key_ask', name, c.name), help: t(d.open && k.online ? 'drop_key_open' : d.open ? 'drop_key_later' : 'drop_key_help'), ok: t('remove'), bad: true})) return;
    const r = await api('access', {key: k.key, remove: [c.id]});
    toast(t(r.temporary.length ? 'access_now_temporary' : 'access_one_removed')); await loadView();
  };
  const keep = async () => { await api('access', {key: k.key, add: [c.id]}); toast(t('access_kept')); await loadView(); };
  return h('div', {class: 'key-row' + (k.temporary ? ' temporary' : ''), oncontextmenu: contextMenu(() => [name, [t('copy_key'), () => copyText(k.key)], k.temporary ? [t('keep_access'), keep] : false, [t('remove_one_access'), drop, 'bad', stuck]])},
    h('div', {class: 'grow'}, h('div', {class: 'row'}, h('b', {}, name), h('span', {class: 'tag ' + (k.temporary ? 'temporary' : 'permanent'), title: t(kind + '_help')}, t(kind)), k.online ? h('span', {class: 'tag'}, t('online')) : null),
      keyText(k.key, id), k.seen ? h('div', {class: 'soft hint'}, t('last_seen', when(k.seen))) : null),
    h('div', {class: 'row'}, k.temporary ? button(t('keep_access'), act(keep), 'small', {'data-focus': 'keep' + id}) : null, button(t('remove'), act(drop), 'small bad', {'data-focus': 'k' + id, disabled: stuck, title: stuck ? t('drop_key_stuck') : null})));
}
function companyDetails(c) {
  const tab = segment(S.companyTab, [['development', t('development')], ['vehicles', t('vehicles')]], (v) => { S.companyTab = v; drawView(); loadView().catch(report); });
  if (S.companyTab === 'vehicles') return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('div', {class: 'grow'}, tab), S.game.script ? button(t('refresh'), act(loadView), 'small', {'data-focus': 'sref'}) : null), vehicleTable());
  const pts = S.history.filter((p) => p.c === c.id).map((p) => [p.t * 1000, p[S.metric]]);
  const setHours = (v) => { S.hours = v; loadView().catch(report); };
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('div', {class: 'grow'}, tab),
    segment(S.metric, [['value', t('value')], ['money', t('money')], ['vehicles', t('vehicles')]], (v) => { S.metric = v; drawView(); }),
    segment(S.hours, [[24, t('hours_24')], [168, t('days_7')], [2160, t('days_90')]], setHours)),
  pts.length > 1 ? lineChart(pts, S.metric === 'vehicles' ? num : money) : h('div', {class: 'empty'}, t('no_history')));
}
