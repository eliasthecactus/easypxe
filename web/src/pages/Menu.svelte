<script>
  import { onMount } from 'svelte'
  import { get, put, post, del } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'

  let m = $state(null)
  let error = $state('')
  let errField = $state('')
  let saved = $state(false)
  let busy = $state(false)
  let preview = $state('')
  let addType = $state('image')
  let images = $state([])
  let profiles = $state([])
  let installed = $state([])
  let test = $state({ mac: '', ip: '', firmware: 'uefi', arch: 'x86', manufacturer: '', product: '', serial: '' })
  let testResult = $state(null)

  const types = ['image', 'header', 'local', 'shell', 'reboot', 'custom']
  const fields = ['manufacturer', 'product', 'serial', 'mac', 'ip', 'firmware', 'arch', 'uuid', 'asset']
  const actions = ['default', 'boot', 'local', 'menu']

  async function loadInstalled() {
    try {
      installed = (await get('/api/installed')).installed
    } catch (e) {
      error = e.message
    }
  }

  onMount(async () => {
    try {
      const [s, im, pr] = await Promise.all([get('/api/settings'), get('/api/images'), get('/api/profiles')])
      m = s.menu
      m.rules ??= []
      loadInstalled()
      images = im.images.filter((i) => i.status !== 'error')
      profiles = pr.profiles
      if (!images.length) addType = 'custom'
    } catch (e) {
      error = e.message
    }
  })

  const imageOf = (e) => images.find((i) => i.id === e.imageId)
  const bootOnly = (k) => k === 'iso' || k === 'live'
  const fitting = (img) => (!img || bootOnly(img.kind) ? [] : profiles.filter((p) => p.kind === (img.kind === 'windows' ? 'windows' : 'linux')))

  function slug(s) {
    return s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 24) || 'entry'
  }

  function pickImage(e, id) {
    e.imageId = id
    const img = imageOf(e)
    e.edition = img?.editions?.find((x) => /pro$/i.test(x.name))?.index ?? img?.editions?.[0]?.index ?? 0
    if (!fitting(img).some((p) => p.id === e.profileId)) e.profileId = fitting(img)[0]?.id ?? ''
  }

  function newID(type, hint) {
    let base = hint ? slug(hint) : type === 'custom' ? 'entry' : type
    let id = base
    let n = 2
    while (m.entries.some((e) => e.id === id)) id = `${base}-${n++}`
    return id
  }

  function add() {
    if (addType === 'image') {
      const img = images.find((i) => i.status === 'ready') ?? images[0]
      if (!img) return
      const e = { id: newID('image', img.name), label: img.name, type: 'image', enabled: true, imageId: '', edition: 0, profileId: '', args: '' }
      pickImage(e, img.id)
      if (e.profileId) e.label += ' ' + t('menu.autoSuffix')
      m.entries.push(e)
      return
    }
    const label = addType === 'custom' ? 'Custom' : addType === 'header' ? t('menu.headerDefault') : t('menu.type.' + addType)
    m.entries.push({ id: newID(addType), label, type: addType, enabled: addType !== 'header' || true, script: addType === 'custom' ? 'chain --autofree https://boot.netboot.xyz' : '' })
  }

  function move(i, d) {
    const j = i + d
    if (j < 0 || j >= m.entries.length) return
    const [e] = m.entries.splice(i, 1)
    m.entries.splice(j, 0, e)
  }

  function remove(i) {
    const [e] = m.entries.splice(i, 1)
    if (m.defaultId === e.id) m.defaultId = m.entries.find((x) => x.enabled)?.id ?? ''
  }

  function addRule() {
    let n = m.rules.length + 1
    while (m.rules.some((r) => r.id === `rule-${n}`)) n++
    const first = m.entries.find((e) => e.enabled && e.type !== 'header')
    m.rules.push({ id: `rule-${n}`, name: t('rules.newName', { n }), enabled: true, match: [{ field: 'product', value: '' }], action: 'default', entryId: first?.id ?? '', timeoutSec: 0 })
  }

  function moveRule(i, d) {
    const j = i + d
    if (j < 0 || j >= m.rules.length) return
    const [r] = m.rules.splice(i, 1)
    m.rules.splice(j, 0, r)
  }

  async function runTest() {
    try {
      testResult = await post('/api/rules/test', { menu: body(), client: test })
      error = ''
      errField = ''
    } catch (err) {
      error = err.message
      errField = err.field || ''
    }
  }

  async function reinstall(mac) {
    if (mac === 'all' && !confirm(t('inst.reinstallAllConfirm'))) return
    try {
      await del(`/api/installed/${encodeURIComponent(mac)}`)
      await loadInstalled()
    } catch (err) {
      error = err.message
    }
  }

  const fmtTime = (s) => new Date(s).toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' })

  function body() {
    return {
      ...m,
      timeoutSec: Number(m.timeoutSec),
      rules: m.rules.map((r) => ({ ...r, timeoutSec: Number(r.timeoutSec) || 0, entryId: r.action === 'default' || r.action === 'boot' ? r.entryId : '' })),
      entries: m.entries.map((e) => {
        const o = { id: e.id, label: e.label, type: e.type, enabled: e.enabled, script: e.type === 'custom' ? e.script : '' }
        if (e.type === 'image') Object.assign(o, { imageId: e.imageId, edition: Number(e.edition) || 0, profileId: e.profileId || '', args: e.args || '' })
        return o
      }),
    }
  }

  async function save(ev) {
    ev.preventDefault()
    busy = true
    error = ''
    errField = ''
    try {
      m = (await put('/api/settings/menu', body())).menu
      saved = true
      setTimeout(() => (saved = false), 2500)
      if (preview) showPreview()
    } catch (err) {
      error = err.message
      errField = err.field || ''
    } finally {
      busy = false
    }
  }

  async function showPreview() {
    try {
      preview = (await post('/api/menu/preview', body())).script
      error = ''
    } catch (err) {
      error = err.message
      errField = err.field || ''
    }
  }

  const inv = (f) => (errField === f ? 'invalid' : '')
</script>

<div class="stack">
  <div>
    <h1>{t('menu.title')}</h1>
    <p class="muted">{t('menu.intro')}</p>
  </div>
  {#if !m}
    <p class="muted">{error || t('common.loading')}</p>
  {:else}
    <form class="stack" onsubmit={save}>
      <section class="panel fields">
        <label class="field"><span>{t('menu.menuTitle')}</span><input type="text" bind:value={m.title} maxlength="60" class={inv('title')} /></label>
        <label class="field"><span>{t('menu.timeout')}</span><input type="number" min="0" max="3600" bind:value={m.timeoutSec} class={inv('timeoutSec')} /></label>
        <label class="field">
          <span>{t('menu.default')}</span>
          <select bind:value={m.defaultId} class={inv('defaultId')}>
            <option value="">{t('common.none')}</option>
            {#each m.entries.filter((e) => e.enabled && e.type !== 'header') as e}<option value={e.id}>{e.label}</option>{/each}
          </select>
        </label>
        <label class="field wide check-field">
          <span><input type="checkbox" bind:checked={m.localAfterInstall} /> {t('rules.localAfterInstall')}</span>
          <div class="help">{t('rules.localAfterInstallHelp')}</div>
        </label>
      </section>

      <section class="panel stack">
        <h2>{t('menu.entries')}</h2>
        {#if !images.length}<p class="notice info small">{t('menu.noImages')} <a href="#/images">{t('nav.images')} →</a></p>{/if}
        <ol class="entries">
          {#each m.entries as e, i (e)}
            <li class:off={!e.enabled}>
              <div class="row">
                <label class="row check"><input type="checkbox" bind:checked={e.enabled} /> <span class="sr-only">{t('menu.enabled')}</span></label>
                <input type="text" bind:value={e.label} aria-label={t('menu.label')} class="label {inv(`entries.${i}.label`)}" maxlength="80" />
                <span class="badge neutral">{t('menu.type.' + e.type)}</span>
                <input type="text" bind:value={e.id} aria-label={t('menu.id')} class="id mono {inv(`entries.${i}.id`)}" maxlength="32" />
                <button type="button" class="icon" title={t('menu.up')} aria-label={t('menu.up')} onclick={() => move(i, -1)} disabled={i === 0}>↑</button>
                <button type="button" class="icon" title={t('menu.down')} aria-label={t('menu.down')} onclick={() => move(i, 1)} disabled={i === m.entries.length - 1}>↓</button>
                <button type="button" class="icon danger" onclick={() => remove(i)} disabled={m.entries.length === 1}>{t('common.delete')}</button>
              </div>
              {#if e.type === 'image'}
                {@const img = imageOf(e)}
                <div class="fields sub">
                  <label class="field"><span>{t('menu.image')}</span>
                    <select value={e.imageId} onchange={(ev) => pickImage(e, ev.target.value)} class={inv(`entries.${i}.imageId`)}>
                      {#if !img}<option value={e.imageId}>{t('menu.imageMissing')}</option>{/if}
                      {#each images as im}<option value={im.id}>{im.name || im.source}{im.status !== 'ready' ? ' (' + t('img.status.' + im.status) + ')' : ''}</option>{/each}
                    </select>
                  </label>
                  {#if img?.kind === 'windows'}
                    <label class="field"><span>{t('menu.edition')}</span>
                      <select bind:value={e.edition} class={inv(`entries.${i}.edition`)}>{#each img.editions ?? [] as ed}<option value={ed.index}>{ed.name}</option>{/each}</select>
                    </label>
                  {/if}
                  {#if img && !bootOnly(img.kind)}
                    <label class="field"><span>{t('menu.profile')}</span>
                      <select bind:value={e.profileId} class={inv(`entries.${i}.profileId`)}>
                        <option value="">{t('menu.manual')}</option>
                        {#each fitting(img) as pr}<option value={pr.id}>{pr.name}</option>{/each}
                      </select>
                    </label>
                  {/if}
                  {#if img && img.kind !== 'windows' && img.kind !== 'iso'}
                    <label class="field"><span>{t('menu.args')}</span><input type="text" class="mono {inv(`entries.${i}.args`)}" bind:value={e.args} maxlength="512" /></label>
                  {/if}
                </div>
                {#if e.profileId}<p class="small warn-text">{t('menu.wipeWarn')}</p>{/if}
                {#if img?.kind === 'ubuntu'}<p class="small muted">{t('menu.ubuntuRam')}</p>{/if}
                {#if img?.kind === 'windows' && !e.profileId}<p class="small muted">{t('menu.manualHelp')}</p>{/if}
              {/if}
              {#if e.type === 'custom'}
                <label class="field script">
                  <span class="small">{t('menu.script')}</span>
                  <textarea bind:value={e.script} class={inv(`entries.${i}.script`)} spellcheck="false"></textarea>
                </label>
              {/if}
            </li>
          {/each}
        </ol>
        <div class="row">
          <select bind:value={addType} aria-label={t('menu.type')} class="addtype">
            {#each types as ty}<option value={ty}>{t('menu.type.' + ty)}</option>{/each}
          </select>
          <button type="button" onclick={add}>{t('menu.add')}</button>
        </div>
      </section>

      <section class="panel stack">
        <h2>{t('rules.title')}</h2>
        <p class="muted small">{t('rules.intro')}</p>
        {#if m.rules.length === 0}<p class="muted">{t('rules.empty')}</p>{/if}
        <ol class="entries">
          {#each m.rules as r, i (r)}
            <li class:off={!r.enabled}>
              <div class="row">
                <label class="row check"><input type="checkbox" bind:checked={r.enabled} /> <span class="sr-only">{t('menu.enabled')}</span></label>
                <input type="text" bind:value={r.name} aria-label={t('rules.name')} class="label {inv(`rules.${i}.name`)}" maxlength="60" />
                <button type="button" class="icon" title={t('menu.up')} aria-label={t('menu.up')} onclick={() => moveRule(i, -1)} disabled={i === 0}>↑</button>
                <button type="button" class="icon" title={t('menu.down')} aria-label={t('menu.down')} onclick={() => moveRule(i, 1)} disabled={i === m.rules.length - 1}>↓</button>
                <button type="button" class="icon danger" onclick={() => m.rules.splice(i, 1)}>{t('common.delete')}</button>
              </div>
              <div class="conds">
                <span class="small muted">{r.match.length ? t('rules.when') : t('rules.always')}</span>
                {#each r.match as c, j (c)}
                  <div class="row cond">
                    <select bind:value={c.field} aria-label={t('rules.field')} class="addtype {inv(`rules.${i}.match.${j}.field`)}" onchange={() => { if (c.field === 'firmware') c.value = 'uefi'; else if (c.field === 'arch') c.value = 'x86' }}>
                      {#each fields as f}<option value={f}>{t('rules.field.' + f)}</option>{/each}
                    </select>
                    {#if c.field === 'firmware'}
                      <select bind:value={c.value} class="addtype"><option value="uefi">UEFI</option><option value="bios">BIOS</option></select>
                    {:else if c.field === 'arch'}
                      <select bind:value={c.value} class="addtype"><option value="x86">x86 (Intel/AMD)</option><option value="arm64">ARM64</option></select>
                    {:else}
                      <input type="text" bind:value={c.value} class="grow {c.field === 'mac' || c.field === 'ip' || c.field === 'uuid' ? 'mono' : ''} {inv(`rules.${i}.match.${j}.value`)}" placeholder={t('rules.ph.' + c.field)} maxlength="500" />
                    {/if}
                    <button type="button" class="icon" aria-label={t('common.delete')} title={t('common.delete')} onclick={() => r.match.splice(j, 1)}>✕</button>
                  </div>
                {/each}
                <div><button type="button" class="link" onclick={() => r.match.push({ field: 'product', value: '' })}>+ {t('rules.addCond')}</button></div>
              </div>
              <div class="row cond">
                <span class="small muted">{t('rules.then')}</span>
                <select bind:value={r.action} class="addtype {inv(`rules.${i}.action`)}">
                  {#each actions as a}<option value={a}>{t('rules.action.' + a)}</option>{/each}
                </select>
                {#if r.action === 'default' || r.action === 'boot'}
                  <select bind:value={r.entryId} class="addtype {inv(`rules.${i}.entryId`)}" aria-label={t('rules.entry')}>
                    {#each m.entries.filter((e) => e.enabled && e.type !== 'header') as e}<option value={e.id}>{e.label}</option>{/each}
                  </select>
                {/if}
                {#if r.action === 'default'}
                  <label class="row small nowrap" title={t('rules.timeoutHelp')}>{t('rules.timeout')} <input type="number" min="0" max="3600" bind:value={r.timeoutSec} aria-label={t('rules.timeoutHelp')} class="num {inv(`rules.${i}.timeoutSec`)}" /> s</label>
                {/if}
              </div>
              {#if r.action === 'boot'}{@const ent = m.entries.find((e) => e.id === r.entryId)}{#if ent?.profileId}<p class="small warn-text">{m.localAfterInstall ? t('rules.bootInstallOk') : t('rules.bootInstallLoop')}</p>{/if}{/if}
            </li>
          {/each}
        </ol>
        <div class="row"><button type="button" onclick={addRule}>{t('rules.add')}</button></div>
        <details>
          <summary>{t('rules.test')}</summary>
          <p class="help">{t('rules.testHelp')}</p>
          <div class="fields">
            <label class="field"><span>{t('rules.field.manufacturer')}</span><input type="text" bind:value={test.manufacturer} placeholder="HP" /></label>
            <label class="field"><span>{t('rules.field.product')}</span><input type="text" bind:value={test.product} placeholder="HP EliteBook 840 G9" /></label>
            <label class="field"><span>{t('rules.field.serial')}</span><input type="text" bind:value={test.serial} /></label>
            <label class="field"><span>{t('rules.field.mac')}</span><input type="text" class="mono" bind:value={test.mac} placeholder="52:54:00:12:34:56" /></label>
            <label class="field"><span>{t('rules.field.ip')}</span><input type="text" class="mono" bind:value={test.ip} placeholder="10.0.0.50" /></label>
            <label class="field"><span>{t('rules.field.firmware')}</span><select bind:value={test.firmware}><option value="uefi">UEFI</option><option value="bios">BIOS</option></select></label>
          </div>
          <div class="row">
            <button type="button" onclick={runTest}>{t('rules.runTest')}</button>
            {#if testResult}
              <span class="small" role="status">
                {#if !testResult.reason}{t('rules.result.none')}{:else}{t('rules.result.' + testResult.reason, { rule: testResult.rule })}: {t('rules.action.' + testResult.action)}{testResult.entryLabel ? ', ' + testResult.entryLabel : ''}{/if}
              </span>
            {/if}
          </div>
        </details>
      </section>

      <section class="panel stack">
        <h2>{t('inst.installedTitle')}</h2>
        <p class="muted small">{m.localAfterInstall ? t('inst.installedIntro') : t('inst.installedOff')}</p>
        {#if installed.length === 0}<p class="muted">{t('inst.installedEmpty')}</p>{:else}
          <div class="tablewrap">
            <table>
              <thead><tr><th>{t('inst.host')}</th><th>{t('inst.mac')}</th><th>{t('inst.entry')}</th><th>{t('inst.time')}</th><th></th></tr></thead>
              <tbody>
                {#each installed as pc (pc.mac)}
                  <tr><td>{pc.host || '-'}</td><td class="mono">{pc.mac}</td><td>{pc.entry || '-'}</td><td>{fmtTime(pc.time)}</td>
                    <td class="right"><button type="button" onclick={() => reinstall(pc.mac)}>{t('inst.reinstall')}</button></td></tr>
                {/each}
              </tbody>
            </table>
          </div>
          <div class="row"><button type="button" class="danger" onclick={() => reinstall('all')}>{t('inst.reinstallAll')}</button></div>
        {/if}
      </section>

      {#if error}<div class="notice err" role="alert">{error}</div>{/if}
      <div class="row">
        <button class="primary" type="submit" disabled={busy}>{busy ? t('common.saving') : t('common.save')}</button>
        <button type="button" onclick={() => (preview ? (preview = '') : showPreview())}>{preview ? t('menu.hidePreview') : t('menu.preview')}</button>
        {#if saved}<span class="badge ok" role="status">{t('common.saved')}</span>{/if}
      </div>
    </form>
    {#if preview}<pre>{preview}</pre>{/if}
  {/if}
</div>

<style>
  .entries { list-style: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 0.6rem; }
  .entries li { border: 1px solid var(--line); border-radius: 8px; padding: 0.6rem 0.7rem; }
  .entries li.off { opacity: 0.6; }
  .entries .row { flex-wrap: nowrap; }
  .label { flex: 1; min-width: 8rem; }
  .id { width: 9rem !important; flex: none; }
  .check { gap: 0; }
  .script { margin-top: 0.6rem; }
  .addtype { width: auto; }
  .sub { margin-top: 0.6rem; }
  .warn-text { color: var(--warn); margin: 0.4rem 0 0; }
  .entries p.small { margin: 0.4rem 0 0; }
  .conds { display: flex; flex-direction: column; gap: 0.35rem; margin: 0.5rem 0 0.4rem; }
  .cond { gap: 0.5rem; align-items: center; }
  .grow { flex: 1; min-width: 10rem; }
  .num { width: 5rem !important; }
  .nowrap { white-space: nowrap; flex-wrap: nowrap; gap: 0.35rem; }
  .wide { grid-column: 1 / -1; }
  .right { text-align: right; }
  button.link { background: none; border: none; color: var(--accent); padding: 0; cursor: pointer; }
  details summary { cursor: pointer; font-weight: 600; }
  @media (max-width: 760px) { .entries .row { flex-wrap: wrap; } }
</style>
