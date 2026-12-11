<script>
  import { onMount } from 'svelte'
  import { get, put, post } from '../lib/api.js'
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

  const types = ['image', 'header', 'local', 'shell', 'reboot', 'custom']

  onMount(async () => {
    try {
      const [s, im, pr] = await Promise.all([get('/api/settings'), get('/api/images'), get('/api/profiles')])
      m = s.menu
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

  function body() {
    return {
      ...m,
      timeoutSec: Number(m.timeoutSec),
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
  @media (max-width: 760px) { .entries .row { flex-wrap: wrap; } }
</style>
