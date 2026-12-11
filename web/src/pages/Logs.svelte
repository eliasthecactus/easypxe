<script>
  import { onMount } from 'svelte'
  import { get } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'
  import { openStream } from '../lib/stream.js'
  import EventTable from '../lib/EventTable.svelte'

  const kinds = ['', 'dhcp', 'tftp', 'http', 'report', 'system']
  let kind = $state('')
  let live = $state(true)
  let events = $state([])
  let error = $state('')

  async function load() {
    try {
      events = await get('/api/events?limit=500' + (kind ? '&kind=' + kind : ''))
      error = ''
    } catch (e) {
      error = e.message
    }
  }

  onMount(() => {
    load()
    return openStream((e) => {
      if (!live || (kind && e.kind !== kind)) return
      events = [e, ...events].slice(0, 500)
    })
  })
</script>

<div class="stack">
  <h1>{t('logs.title')}</h1>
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
  {#if error}<div class="notice err">{error}</div>{/if}
  <section class="panel"><EventTable {events} empty={t('logs.empty')} /></section>
</div>

<style>
  .filters { gap: 0.3rem; }
  .filters button { padding: 0.25rem 0.7rem; font-size: 0.86rem; }
  .filters button.sel { background: var(--accent-soft); border-color: var(--accent); color: var(--accent); font-weight: 600; }
</style>
