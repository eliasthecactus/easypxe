<script>
  import { onMount } from 'svelte'
  import { get, post, del, api } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'
  import { fmtSize } from '../lib/format.js'

  let data = $state(null)
  let error = $state('')
  let tab = $state('upload')
  let name = $state('')
  let url = $state('')
  let release = $state('trixie')
  let file = $state(null)
  let up = $state(null) // { done, total, error }
  let cancelUpload = false
  let busy = $state(false)

  async function load() {
    try {
      data = await get('/api/images')
    } catch (e) {
      error = e.message
    }
  }

  onMount(() => {
    load()
    const timer = setInterval(() => {
      if (data?.images.some((i) => i.status === 'importing') || tab === 'folder') load()
    }, 2000)
    return () => clearInterval(timer)
  })

  async function start(body) {
    busy = true
    error = ''
    try {
      await post('/api/images', { ...body, name })
      name = ''
      url = ''
      await load()
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }

  const CHUNK = 16 * 1024 * 1024
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

  async function uploadFile() {
    if (!file) return
    const f = file
    const key = `easypxe.upload:${f.name}:${f.size}:${f.lastModified}`
    cancelUpload = false
    error = ''
    up = { done: 0, total: f.size, error: '' }
    try {
      let id = localStorage.getItem(key)
      let offset = 0
      if (id) {
        try {
          offset = (await get(`/api/uploads/${id}`)).size
        } catch {
          id = null
        }
      }
      if (!id) {
        id = (await post('/api/uploads', { name: f.name, size: f.size })).id
        localStorage.setItem(key, id)
      }
      let failures = 0
      while (offset < f.size) {
        if (cancelUpload) {
          await del(`/api/uploads/${id}`).catch(() => {})
          localStorage.removeItem(key)
          up = null
          return
        }
        try {
          const res = await fetch(`/api/uploads/${id}?offset=${offset}`, {
            method: 'PUT',
            headers: { 'X-Easypxe': '1', 'Content-Type': 'application/octet-stream' },
            body: f.slice(offset, offset + CHUNK),
          })
          const j = await res.json().catch(() => ({}))
          if (res.status === 409) {
            offset = j.size
            continue
          }
          if (!res.ok) throw new Error(j.error || res.statusText)
          offset = j.size
          failures = 0
          up = { ...up, done: offset, error: '' }
        } catch (e) {
          if (++failures > 8) throw e
          up = { ...up, error: t('img.retrying', { msg: e.message }) }
          await sleep(2000 * failures)
          try {
            offset = (await get(`/api/uploads/${id}`)).size
          } catch {}
        }
      }
      await post('/api/images', { source: 'upload', upload: id, name })
      localStorage.removeItem(key)
      up = null
      file = null
      name = ''
      await load()
    } catch (e) {
      up = { ...up, error: e.message, failed: true }
    }
  }

  async function rename(img) {
    const n = prompt(t('img.renamePrompt'), img.name)
    if (!n || n === img.name) return
    try {
      await api('PATCH', `/api/images/${img.id}`, { name: n })
      await load()
    } catch (e) {
      error = e.message
    }
  }

  async function remove(img) {
    if (!confirm(t(img.status === 'importing' ? 'img.cancelConfirm' : 'img.deleteConfirm', { name: img.name || img.source }))) return
    try {
      await del(`/api/images/${img.id}`)
      await load()
    } catch (e) {
      error = e.message
    }
  }

  const statusCls = { ready: 'ok', importing: 'warn', error: 'err' }
</script>

<div class="stack">
  <div>
    <h1>{t('img.title')}</h1>
    <p class="muted">{t('img.intro')}</p>
  </div>
  {#if !data}
    <p class="muted">{error || t('common.loading')}</p>
  {:else}
    {#if !data.has7z}<div class="notice err">{t('img.no7z')}</div>{/if}

    <section class="panel stack">
      <div class="row tabs" role="tablist">
        {#each ['upload', 'url', 'folder', 'debian'] as tb}
          <button type="button" role="tab" aria-selected={tab === tb} class:sel={tab === tb} onclick={() => (tab = tb)}>{t('img.tab.' + tb)}</button>
        {/each}
        <span class="spacer"></span>
        <span class="muted small">{t('img.free', { free: fmtSize(data.disk.free) })}</span>
      </div>

      {#if tab === 'upload'}
        <p class="muted small">{t('img.upload.help')}</p>
        <div class="fields">
          <label class="field"><span>{t('img.file')}</span><input type="file" accept=".iso,.img" onchange={(e) => (file = e.target.files[0] ?? null)} disabled={!!up} /></label>
          <label class="field"><span>{t('img.name')}</span><input type="text" bind:value={name} placeholder={t('img.namePlaceholder')} maxlength="80" /></label>
        </div>
        {#if up}
          <div class="progress" role="progressbar" aria-valuenow={Math.round((up.done / up.total) * 100)} aria-valuemin="0" aria-valuemax="100"><div style="width: {(up.done / up.total) * 100}%"></div></div>
          <div class="row small"><span>{fmtSize(up.done)} / {fmtSize(up.total)}</span>{#if up.error}<span class="err-text">{up.error}</span>{/if}<span class="spacer"></span>{#if up.failed}<button type="button" onclick={() => { const id = localStorage.getItem(`easypxe.upload:${file?.name}:${file?.size}:${file?.lastModified}`); if (id) del(`/api/uploads/${id}`).catch(() => {}); localStorage.removeItem(`easypxe.upload:${file?.name}:${file?.size}:${file?.lastModified}`); up = null }}>{t('common.cancel')}</button>{:else}<button type="button" onclick={() => (cancelUpload = true)}>{t('common.cancel')}</button>{/if}{#if up.failed}<button type="button" onclick={uploadFile}>{t('img.resume')}</button>{/if}</div>
        {:else}
          <div><button class="primary" type="button" onclick={uploadFile} disabled={!file}>{t('img.uploadBtn')}</button></div>
        {/if}
      {:else if tab === 'url'}
        <p class="muted small">{t('img.url.help')}</p>
        <div class="fields">
          <label class="field wide"><span>{t('img.url')}</span><input type="text" bind:value={url} placeholder="https://..." /></label>
          <label class="field"><span>{t('img.name')}</span><input type="text" bind:value={name} placeholder={t('img.namePlaceholder')} maxlength="80" /></label>
        </div>
        <div><button class="primary" type="button" disabled={busy || !url} onclick={() => start({ source: 'url', url })}>{t('img.download')}</button></div>
      {:else if tab === 'folder'}
        <p class="muted small">{t('img.folder.help')} <code>{data.importDir}</code></p>
        {#if data.folder.length === 0}
          <p class="muted">{t('img.folder.empty')}</p>
        {:else}
          <table>
            <thead><tr><th>{t('img.file')}</th><th>{t('img.size')}</th><th></th></tr></thead>
            <tbody>
              {#each data.folder as f}
                <tr><td class="mono">{f.name}</td><td>{fmtSize(f.size)}</td><td class="right"><button type="button" disabled={busy} onclick={() => start({ source: 'folder', file: f.name })}>{t('img.import')}</button></td></tr>
              {/each}
            </tbody>
          </table>
        {/if}
      {:else}
        <p class="muted small">{t('img.debian.help')}</p>
        <div class="fields">
          <label class="field"><span>{t('img.release')}</span>
            <select bind:value={release}><option value="trixie">Debian 13 (trixie)</option><option value="bookworm">Debian 12 (bookworm)</option></select>
          </label>
          <label class="field"><span>{t('img.name')}</span><input type="text" bind:value={name} placeholder={t('img.namePlaceholder')} maxlength="80" /></label>
        </div>
        <div><button class="primary" type="button" disabled={busy} onclick={() => start({ source: 'debian', release })}>{t('img.debian.add')}</button></div>
      {/if}
      {#if error}<div class="notice err" role="alert">{error}</div>{/if}
    </section>

    <section class="stack">
      {#if data.images.length === 0}
        <p class="muted">{t('img.empty')}</p>
      {/if}
      {#each [...data.images].reverse() as img (img.id)}
        <article class="panel img">
          <div class="row">
            <strong>{img.name || img.source}</strong>
            {#if img.kind}<span class="badge neutral">{t('img.kind.' + img.kind)}</span>{/if}
            {#if img.arch}<span class="badge neutral">{img.arch}</span>{/if}
            <span class="spacer"></span>
            <span class="badge {statusCls[img.status]}"><span class="dot"></span>{t('img.status.' + img.status)}</span>
          </div>
          <div class="muted small">
            {[img.source, img.version, img.size ? fmtSize(img.size) : ''].filter(Boolean).join(' · ')}
          </div>
          {#if img.status === 'importing'}
            <div class="progress"><div style="width: {img.progress || 0}%"></div></div>
            <div class="small muted">{t('img.phase.' + (img.phase || 'queued'))} {img.progress ? Math.floor(img.progress) + '%' : ''}</div>
          {/if}
          {#if img.error}<div class="notice err small">{img.error}</div>{/if}
          {#if img.note}<div class="notice info small">{img.note}</div>{/if}
          {#if data.secureBoot && img.status === 'ready' && ['ubuntu', 'rhel', 'debian', 'live'].includes(img.kind) && !img.shim}<div class="notice warn small">{t('img.noShim')}</div>{/if}
          {#if data.secureBoot && img.status === 'ready' && img.shim && img.shimGen > 0 && img.shimGen < data.minShimGen}<div class="notice warn small">{t('img.oldShim')}</div>{/if}
          {#if data.secureBoot && img.status === 'ready' && img.kind === 'iso'}<div class="notice warn small">{t('img.isoSecureBoot')}</div>{/if}
          {#if img.editions?.length}
            <details>
              <summary class="small">{t('img.editions', { n: img.editions.length })}</summary>
              <ul class="small">{#each img.editions as e}<li>{e.index}: {e.name} <span class="muted">({e.languages?.join(', ')})</span></li>{/each}</ul>
            </details>
          {/if}
          <div class="row">
            {#if img.status !== 'importing'}<button type="button" onclick={() => rename(img)}>{t('img.rename')}</button>{/if}
            <button type="button" class="danger" onclick={() => remove(img)}>{img.status === 'importing' ? t('img.cancelImport') : t('common.delete')}</button>
            {#if img.status === 'ready'}<a href="#/menu" class="small">{t('img.toMenu')} →</a>{/if}
          </div>
        </article>
      {/each}
    </section>
  {/if}
</div>

<style>
  .tabs button { border-radius: 999px; padding: 0.3rem 0.9rem; }
  .tabs button.sel { background: var(--accent-soft); border-color: var(--accent); color: var(--accent); font-weight: 600; }
  .wide { grid-column: span 2; }
  .progress { height: 8px; background: var(--code); border-radius: 999px; overflow: hidden; border: 1px solid var(--line); }
  .progress div { height: 100%; background: var(--accent); transition: width 0.4s; }
  .img { display: flex; flex-direction: column; gap: 0.5rem; }
  .err-text { color: var(--err); }
  .right { text-align: right; }
  details ul { margin: 0.4rem 0 0; padding-left: 1.2rem; }
  @media (max-width: 760px) { .wide { grid-column: auto; } }
</style>
