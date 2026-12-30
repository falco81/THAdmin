'use strict';
/* ---- updates of THAdmin and new releases of OpenTH ---- */
const UPDATE_STEPS = {
  app: [['start', 'upd_start'], ['download', 'upd_download'], ['verify', 'upd_verify'], ['install', 'upd_install_step'], ['restart', 'upd_restart']]
};
const PRODUCT = {app: 'THAdmin', game: 'gup_server'};
const productOf = (kind) => (kind === 'game' ? S.update.game : S.update);
const updateRunning = (kind) => !!(kind === 'app' && S.update && S.update.job && UPDATE_STEPS.app.some(([s]) => s === S.update.job.state));
const foundIn = (p) => (p.found && (p.found.releases || p.found.games)) || [];
const updatesFound = () => (S.update ? foundIn(S.update).length + foundIn(S.update.game).length : 0);
let updateTimer = null;
async function loadUpdate() {
  S.update = await api('update');
  if (S.drafts.updateUrl === undefined) S.drafts.updateUrl = S.update.url;
  refreshTop(); watchUpdate();
}
/** Follows a running update. The web service restarts during its own one, so missing answers are expected. */
function watchUpdate() {
  clearTimeout(updateTimer);
  if (!updateRunning('app')) return;
  updateTimer = setTimeout(async () => {
    const state = () => ['app', 'game'].map((k) => (productOf(k).job || {}).state).join(), before = state();
    try { S.update = await api('update'); } catch (e) { if (S.update.job && S.update.job.state === 'install') S.update.job.state = 'restart'; }
    if (!S.me) return;
    if (S.update.version !== S.me.version) { location.reload(); return; }
    if (state() !== before) {
      refreshTop(); if (S.view === 'updates') drawView();
    }
    watchUpdate();
  }, 1500);
}
async function saveUpdateUrl(url) {
  await api('update', {action: 'url', url});
  delete S.drafts.updateUrl;
  toast(t('upd_url_saved')); await loadView();
}
async function installUpdate(kind, version) {
  if (!await ask({title: t('upd_ask', version), help: t('upd_ask_help'), ok: t('upd_install', version)})) return;
  await api('update', {action: 'install', kind, version});
  await loadView();
}
/** The stages of a running update: finished ones are ticked, the current one turns. */
function updateSteps(kind, j) {
  const steps = UPDATE_STEPS[kind], at = steps.findIndex(([s]) => s === j.state);
  return h('div', {class: 'pad progress'},
    h('div', {class: 'row', role: 'status'}, h('b', {class: 'grow'}, t('upd_running', j.version)), h('span', {class: 'soft'}, t('upd_step', at + 1, steps.length, t(steps[at][1])))),
    h('ol', {class: 'steps'}, steps.map(([, label], i) => h('li', {class: i < at ? 'done' : i === at ? 'now' : null, 'aria-current': i === at ? 'step' : null}, h('span', {class: 'dot', 'aria-hidden': 'true'}, i < at ? icon('check') : String(i + 1)), h('span', {}, t(label))))),
    h('div', {class: 'soft hint'}, t('upd_wait')));
}
function updateJob(kind, j) {
  if (!j) return null;
  if (updateRunning(kind)) return updateSteps(kind, j);
  if (j.state === 'done') return h('div', {class: 'pad soft'}, `${t('upd_done', j.version)} · ${when(j.time)}`);
  const log = j.error === 'update_install', tail = h('pre', {class: 'log-tail', tabindex: '0'}, j.detail);
  setTimeout(() => { tail.scrollTop = tail.scrollHeight; });
  return h('div', {class: 'pad'}, h('div', {class: 'note bad'}, h('b', {}, `${t('upd_failed', j.version)} · ${when(j.time)}`), h('div', {}, errorText({error: j.error, detail: log ? '' : j.detail})), log && j.detail ? tail : null));
}
/** One product: its installed version, the last check, a running update and the versions on offer. */
function product(kind) {
  const p = productOf(kind), busy = updateRunning('app'), f = p.found, list = foundIn(p);
  const check = act(async () => { try { await api('update', {action: 'check', kind}); } finally { await loadUpdate(); drawView(); } });
  const state = f && f.error ? h('div', {class: 'note bad'}, errorText(f)) : list.length ? null : h('div', {}, t(f ? 'upd_none' : 'upd_unknown'));
  return h('section', {class: 'sheet'},
    h('div', {class: 'title'}, h('h2', {class: 'grow'}, PRODUCT.app), h('span', {class: 'soft'}, t('upd_installed')), h('b', {}, p.version || '–'), button(t('upd_check'), check, list.length ? '' : 'go', {disabled: busy, 'data-focus': 'check-' + kind})),
    updateJob(kind, p.job),
    updateRunning(kind) ? null : h('div', {class: 'pad stack', style: {gap: '6px'}}, state, f ? h('div', {class: 'soft hint'}, t(f.auto ? 'upd_checked_auto' : 'upd_checked', when(f.time))) : null),
    updateRunning(kind) ? null : list.map((r, i) => h('div', {class: 'pad stack', style: {gap: '10px', borderTop: '1px solid var(--line)'}},
      h('div', {class: 'row'}, h('b', {}, r.version), h('span', {class: 'soft grow'}, `${new Date(r.date).toLocaleDateString(locale(), {dateStyle: 'medium'})} · ${bytes(r.size)}`), button(t('upd_install', r.version), act(() => installUpdate(kind, r.version)), i ? '' : 'go', {disabled: busy, 'data-focus': `install-${kind}-${i}`})),
      r.notes ? h('div', {class: 'notes', lang: 'en', tabindex: '0'}, r.notes) : null)));
}
/** When to look for new versions. Every change is saved at once. */
function planRow(kind) {
  const plan = {...productOf(kind).plan}, label = kind === 'game' ? t(PRODUCT.game) : kind === 'mods' ? t('mods') : kind === 'pictures' ? t('pic_plan') : PRODUCT.app;
  const save = (change) => act(async () => { Object.assign(plan, change); await api('update', {action: 'plan', kind, plan: {every: plan.every, day: plan.day, time: plan.time}}); await loadUpdate(); drawView(); }, 'saved')();
  const pick = (name, value, options, set) => h('select', {'aria-label': `${label}: ${name}`, 'data-focus': `plan-${kind}-${name}`, onchange: (e) => save(set(e.target.value))}, options.map(([v, text]) => h('option', {value: v, selected: String(v) === String(value)}, text)));
  const weekday = (d) => new Date(Date.UTC(2023, 0, 1 + d)).toLocaleDateString(locale(), {weekday: 'long', timeZone: 'UTC'});
  return h('div', {class: 'row plan'}, h('b', {}, label),
    pick(t('plan_every'), plan.every, [['off', t('plan_off')], ['day', t('plan_day')], ['week', t('plan_week')]], (v) => ({every: v})),
    plan.every === 'week' ? pick(t('plan_weekday'), plan.day, [1, 2, 3, 4, 5, 6, 0].map((d) => [d, weekday(d)]), (v) => ({day: +v})) : null,
    plan.every === 'off' ? null : h('input', {type: 'time', required: true, value: plan.time, 'aria-label': `${label}: ${t('time')}`, 'data-focus': `plan-${kind}-time`, onchange: (e) => { if (e.target.value) save({time: e.target.value.slice(0, 5)}); }}));
}
/** The game server is upgraded by its own installer, because that needs the rights of root. */
function gamePanel() {
  const g = S.update.game, next = foundIn(g)[0];
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('openth')), button(t('upd_check'), act(async () => { try { await api('update', {action: 'check', kind: 'game'}); } finally { await loadUpdate(); drawView(); } }), 'small', {'data-focus': 'chk-game'})), h('div', {class: 'pad stack'},
    h('dl', {class: 'facts'}, [['gup_now', g.version || '–'], ['gup_client', g.client || '–']].map(([k, v]) => [h('dt', {}, t(k)), h('dd', {}, v)])), liveOdd() ? h('div', {class: 'note'}, t('gup_client_odd')) : null,
    g.found && g.found.error ? h('div', {class: 'note bad'}, t('e_' + g.found.error)) : next ? [h('div', {class: 'note'}, h('b', {}, t('gup_new')), ': ', h('a', {href: next.url, target: '_blank', rel: 'noopener'}, next.name || next.version)), h('div', {class: 'soft'}, t('gup_command')), h('div', {class: 'row nowrap'}, h('code', {class: 'grow hidden-value'}, `bash /opt/THAdmin/openth/install.sh --release ${next.version}`), copyButton(() => `bash /opt/THAdmin/openth/install.sh --release ${next.version}`, 'gupcopy'))] : g.found ? h('div', {class: 'soft'}, t('gup_newest')) : null));
}
PAGES.updates = () => {
  const u = S.update;
  if (!u) return [header(t('updates')), h('div', {class: 'empty'}, t('working'))];
  const busy = updateRunning('app');
  const form = h('form', {class: 'pad stack', style: {gap: '12px'}, onsubmit: act(() => saveUpdateUrl(S.drafts.updateUrl))},
    h('label', {class: 'field'}, t('upd_url'), draft('updateUrl', {type: 'url', required: true, pattern: 'https://.+', maxlength: '500', spellcheck: 'false', autocomplete: 'off', 'data-focus': 'updateUrl'})),
    h('div', {class: 'soft'}, t('upd_url_help')),
    h('div', {class: 'row'}, h('button', {class: 'btn go', disabled: busy}, t('save')), u.url === u.default ? null : button(t('upd_default'), act(() => saveUpdateUrl(u.default)), '', {disabled: busy})));
  return [header(t('updates')),
    h('div', {class: 'stack'}, product('app'), gamePanel(),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('plan_title'))), h('div', {class: 'pad stack', style: {gap: '12px'}}, h('div', {class: 'soft'}, t('plan_help')), planRow('app'), planRow('game'), h('div', {class: 'soft hint'}, t('plan_zone', u.now, u.zone)))),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('upd_source'))), form))];
};
