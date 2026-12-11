<script>
  import { onMount } from 'svelte'
  import { get, post } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'
  import { fmtTime } from '../lib/format.js'

  let status = $state(null)
  let checking = $state(false)
  let error = $state('')

  let backup = $state(null) // parsed file
  let fileError = $state('')
  let parts = $state({ network: false, menu: true, profiles: true })
  let result = $state(null)
  let busy = $state(false)

  async function load() {
    try {
      status = await get('/api/status')
    } catch (e) {
      error = e.message
    }
  }

  async function checkNow() {
    checking = true
    try {
      status = { ...status, update: await post('/api/update/check') }
      error = ''
    } catch (e) {
      error = e.message
    } finally {
      checking = false
    }
  }

  async function pick(ev) {
    backup = null
    result = null
    fileError = ''
    const f = ev.target.files?.[0]
    if (!f) return
    try {
      const b = JSON.parse(await f.text())
      if (b.format !== 'easypxe-backup') throw new Error()
      backup = b
      parts = { network: false, menu: !!b.menu, profiles: (b.profiles || []).length > 0 }
    } catch {
      fileError = t('bak.bad')
    }
  }

  async function run(dryRun) {
    busy = true
    try {
      result = await post('/api/backup/import', { backup, ...parts, dryRun })
      fileError = ''
    } catch (e) {
      fileError = e.message
    } finally {
      busy = false
    }
  }

  onMount(load)
</script>

<div class="stack">
  <h1>{t('sys.title')}</h1>
  <p class="muted">{t('sys.intro')}</p>
  {#if error}<div class="notice err">{error}</div>{/if}

  {#if status}
    {@const u = status.update}
    <section class="panel stack">
      <div class="row"><h2>{t('upd.title')}</h2><span class="spacer"></span>
        {#if u.enabled}<button type="button" class="secondary small" onclick={checkNow} disabled={checking}>{checking ? t('upd.checking') : t('upd.check')}</button>{/if}
      </div>
      <div><span class="muted">{t('sys.version')}:</span> <strong>{status.version}</strong></div>
      {#if !u.enabled}
        <p class="muted small">{t('upd.off')}</p>
      {:else}
        {#if u.available}
          <div class="notice info">{t('upd.available', { v: u.latest })} <a href={u.url} target="_blank" rel="noopener">{t('upd.notes')}</a></div>
          <ul class="small">
            <li>{t('upd.script')}<br /><code>curl -fsSL https://github.com/eliasthecactus/easypxe/releases/latest/download/install.sh | sudo sh</code></li>
            <li>{t('upd.docker')}<br /><code>docker compose pull && docker compose up -d</code></li>
          </ul>
        {:else if u.latest}
          <div class="notice ok">{t('upd.current')}</div>
        {/if}
        {#if u.error}<div class="notice warn">{t('upd.error', { msg: u.error })}</div>{/if}
        <p class="muted small">{u.checked && !u.checked.startsWith('0001') ? t('upd.checked', { time: fmtTime(u.checked) }) : t('upd.never')} {t('upd.privacy')}</p>
      {/if}
    </section>
  {/if}

  <section class="panel stack">
    <h2>{t('bak.title')}</h2>
    <p class="small">{t('bak.intro')}</p>
    <div class="notice warn">{t('bak.secret')}</div>
    <div><a class="button" href="/api/backup" download>{t('bak.export')}</a></div>

    <h3>{t('bak.import')}</h3>
    <label class="field"><span>{t('bak.file')}</span><input type="file" accept=".json,application/json" onchange={pick} /></label>
    {#if fileError}<div class="notice err">{fileError}</div>{/if}
    {#if backup}
      <p class="muted small">{t('bak.from', { v: backup.easypxe, time: fmtTime(backup.exported) })}</p>
      <fieldset class="stack tight">
        <legend>{t('bak.parts')}</legend>
        <label class="check"><input type="checkbox" bind:checked={parts.profiles} disabled={!(backup.profiles || []).length} onchange={() => (result = null)} /> {t('bak.profiles')}</label>
        <label class="check"><input type="checkbox" bind:checked={parts.menu} disabled={!backup.menu} onchange={() => (result = null)} /> {t('bak.menu')}</label>
        <label class="check"><input type="checkbox" bind:checked={parts.network} disabled={!backup.network} onchange={() => (result = null)} /> {t('bak.network')} <span class="muted small">({t('bak.networkHint')})</span></label>
      </fieldset>
      {#if result}
        {#if result.error}
          <div class="notice err">{result.error}</div>
        {:else}
          <div class="notice {result.applied ? 'ok' : 'info'}">{result.applied ? t('bak.done') + ' ' : ''}{t('bak.summary', { p: parts.profiles ? result.profiles : 0, e: parts.menu ? result.entries : 0 })}{result.network ? ' · ' + t('bak.network') : ''}</div>
        {/if}
        {#if result.warning}<div class="notice warn">{result.warning}</div>{/if}
        {#if result.dropped?.length}
          <div class="notice warn">{t('bak.dropped')}<ul>{#each result.dropped as d}<li>{d}</li>{/each}</ul></div>
        {/if}
      {/if}
      <div class="row">
        <button type="button" onclick={() => run(true)} disabled={busy || !(parts.menu || parts.profiles || parts.network)}>{t('bak.check')}</button>
        <button type="button" class="primary" onclick={() => run(false)} disabled={busy || !result || result.error || result.applied}>{t('bak.apply')}</button>
      </div>
    {/if}
  </section>
</div>

<style>
  a.button { display: inline-block; padding: 0.45rem 0.9rem; border: 1px solid var(--line); border-radius: 8px; text-decoration: none; color: inherit; background: var(--panel); }
  h3 { font-size: 0.95rem; margin: 0.5rem 0 0; }
  fieldset { border: 1px solid var(--line); border-radius: 8px; padding: 0.6rem 0.9rem; }
  legend { font-size: 0.86rem; font-weight: 600; padding: 0 0.3rem; }
  .tight { gap: 0.35rem; }
  .check { display: flex; gap: 0.5rem; align-items: center; }
  code { word-break: break-all; }
</style>
