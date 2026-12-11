<script>
  import { onMount } from 'svelte'
  import { get } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'
  import { fmtTime } from '../lib/format.js'
  import { openStream } from '../lib/stream.js'
  import EventTable from '../lib/EventTable.svelte'

  const kinds = ['', 'dhcp', 'tftp', 'http', 'report', 'system']
  let tab = $state('events')
  let kind = $state('')
  let live = $state(true)
  let events = $state([])
  let installs = $state(null)
  let error = $state('')

  async function load() {
    try {
      events = await get('/api/events?limit=500' + (kind ? '&kind=' + kind : ''))
      error = ''
    } catch (e) {
      error = e.message
    }
  }

  async function loadInstalls() {
    try {
      installs = await get('/api/installs?limit=1000')
      error = ''
    } catch (e) {
      error = e.message
    }
  }

  onMount(() => {
    load()
    return openStream((e) => {
      if (e.kind === 'report' && installs) setTimeout(loadInstalls, 500)
      if (!live || (kind && e.kind !== kind)) return
      events = [e, ...events].slice(0, 500)
    })
  })
</script>

<div class="stack">
  <h1>{t('logs.title')}</h1>
  <div class="row tabs" role="tablist">
    <button role="tab" aria-selected={tab === 'events'} class:sel={tab === 'events'} onclick={() => (tab = 'events')}>{t('logs.tabEvents')}</button>
    <button role="tab" aria-selected={tab === 'installs'} class:sel={tab === 'installs'} onclick={() => { tab = 'installs'; loadInstalls() }}>{t('logs.tabInstalls')}</button>
  </div>
  {#if error}<div class="notice err">{error}</div>{/if}

  {#if tab === 'events'}
    <div class="row">
      <div class="row filters" role="group" aria-label={t('logs.kind')}>
        {#each kinds as k}
          <button class:sel={kind === k} onclick={() => { kind = k; load() }}>{k || t('logs.all')}</button>
        {/each}
      </div>
      <span class="spacer"></span>
      <button onclick={() => { live = !live; if (live) load() }} aria-pressed={live}>
        <span class="badge {live ? 'ok' : 'neutral'}"><span class="dot"></span>{live ? t('logs.live') : t('logs.paused')}</span>
      </button>
    </div>
    <section class="panel"><EventTable {events} empty={t('logs.empty')} /></section>
  {:else if installs}
    <div class="row">
      <span class="muted">{installs.length === 1 ? t('inst.countOne') : t('inst.count', { n: installs.length.toLocaleString('de-CH') })}</span>
      <span class="spacer"></span>
      {#if installs.length}<a class="button" href="/api/installs?format=csv&limit=10000" download>{t('inst.csv')}</a>{/if}
    </div>
    <section class="panel">
      {#if installs.length === 0}
        <p class="muted">{t('inst.empty')}</p>
      {:else}
        <div class="table-wrap">
          <table>
            <thead><tr><th>{t('logs.time')}</th><th>{t('inst.host')}</th><th>{t('logs.client')}</th><th>{t('inst.entry')}</th><th>{t('dash.firmware')}</th></tr></thead>
            <tbody>
              {#each installs as i (i.id)}
                <tr>
                  <td class="nowrap">{fmtTime(i.time)}</td>
                  <td><strong>{i.host || '-'}</strong></td>
                  <td class="mono small">{i.mac || '-'}<br /><span class="muted">{i.ip}</span></td>
                  <td>{i.entry || '-'}</td>
                  <td>{i.firmware || '-'}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </section>
  {/if}
</div>

<style>
  .filters, .tabs { gap: 0.3rem; }
  .filters button { padding: 0.25rem 0.7rem; font-size: 0.86rem; }
  .filters button.sel, .tabs button.sel { background: var(--accent-soft); border-color: var(--accent); color: var(--accent); font-weight: 600; }
  .nowrap { white-space: nowrap; }
  a.button { display: inline-block; padding: 0.4rem 0.9rem; border: 1px solid var(--line); border-radius: 8px; text-decoration: none; color: inherit; background: var(--panel); }
</style>
