<script>
  import { t } from './i18n.svelte.js'
  import { fmtTime } from './format.js'
  let { events, empty } = $props()
</script>

{#if events.length === 0}
  <p class="muted">{empty}</p>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr><th>{t('logs.time')}</th><th>{t('logs.kind')}</th><th>{t('logs.client')}</th><th>{t('logs.message')}</th></tr>
      </thead>
      <tbody>
        {#each events as e (e.id)}
          <tr class={e.level}>
            <td class="nowrap mono">{fmtTime(e.time)}</td>
            <td><span class="badge {e.level === 'error' ? 'err' : e.level === 'warn' ? 'warn' : 'neutral'}">{e.kind}</span></td>
            <td class="mono nowrap">{e.mac || ''}{e.mac && e.ip ? ' ' : ''}{e.ip || ''}</td>
            <td>{e.message}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .nowrap { white-space: nowrap; }
  tr.error td:last-child { color: var(--err); }
  tr.warn td:last-child { color: var(--warn); }
</style>
