<script>
  import { onMount } from 'svelte'
  import { get, put, del } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'
  import { fmtTime } from '../lib/format.js'

  let net = $state(null) // editable copy of settings.network
  let savedMode = $state('')
  let ifaces = $state([])
  let values = $state([])
  let leases = $state([])
  let dnsText = $state('')
  let error = $state('')
  let errField = $state('')
  let saved = $state(false)
  let busy = $state(false)

  async function load() {
    const [s, i] = await Promise.all([get('/api/settings'), get('/api/interfaces')])
    net = s.network
    savedMode = net.mode
    dnsText = (net.full.dns || []).join(', ')
    ifaces = i
    refreshExtras()
  }

  async function refreshExtras() {
    values = await get('/api/dhcp/values').catch(() => [])
    leases = savedMode === 'full' ? await get('/api/leases').catch(() => []) : []
  }

  onMount(() => {
    load().catch((e) => (error = e.message))
  })

  async function save(e) {
    e.preventDefault()
    if (net.mode === 'full' && savedMode !== 'full' && !confirm(t('net.full.confirm'))) return
    busy = true
    error = ''
    errField = ''
    saved = false
    const body = { ...net, full: { ...net.full, dns: dnsText.split(',').map((s) => s.trim()).filter(Boolean), leaseMinutes: Number(net.full.leaseMinutes) } }
    try {
      const s = await put('/api/settings/network', body)
      net = s.network
      savedMode = net.mode
      saved = true
      setTimeout(() => (saved = false), 2500)
      refreshExtras()
    } catch (err) {
      errField = err.field || ''
      error = (labels[errField] ? t(labels[errField]) + ': ' : '') + err.message
    } finally {
      busy = false
    }
  }

  async function removeLease(mac) {
    await del('/api/leases/' + encodeURIComponent(mac))
    leases = await get('/api/leases')
  }

  const labels = {"interface": "net.iface", "serverIp": "net.serverIp", "full.rangeStart": "net.rangeStart", "full.rangeEnd": "net.rangeEnd", "full.netmask": "net.netmask", "full.gateway": "net.gateway", "full.dns": "net.dns", "full.domain": "net.domain", "full.leaseMinutes": "net.lease"}
  const modes = ['proxy', 'full', 'off']
  const inv = (f) => (errField === f ? 'invalid' : '')
</script>

<div class="stack">
  <h1>{t('net.title')}</h1>
  {#if !net}
    <p class="muted">{error || t('common.loading')}</p>
  {:else}
    <form class="stack" onsubmit={save}>
      <section class="panel stack">
        <div class="fields">
          <label class="field">
            <span>{t('net.iface')}</span>
            <select bind:value={net.interface} class={inv('interface')}>
              <option value="">{t('common.automatic')}</option>
              {#each ifaces as i}
                <option value={i.name}>{i.name} {i.addrs.length ? '(' + i.addrs.join(', ') + ')' : ''}{i.up ? '' : ' down'}</option>
              {/each}
            </select>
            <div class="help">{t('net.ifaceHelp')}</div>
          </label>
          <label class="field">
            <span>{t('net.serverIp')}</span>
            <input type="text" bind:value={net.serverIp} placeholder={t('common.automatic')} class={inv('serverIp')} inputmode="decimal" />
            <div class="help">{t('net.serverIpHelp')}</div>
          </label>
          <label class="field">
            <span>{t('net.efiLoader')}</span>
            <select bind:value={net.efiLoader}>
              <option value="ipxe">{t('net.efiLoader.ipxe')}</option>
              <option value="snponly">{t('net.efiLoader.snponly')}</option>
            </select>
          </label>
          <label class="field check-field">
            <span><input type="checkbox" bind:checked={net.secureBoot} /> {t('net.secureBoot')}</span>
            <div class="help">{t('net.secureBootHelp')}</div>
          </label>
        </div>
      </section>

      <section class="panel">
        <h2>{t('net.mode')}</h2>
        <div class="modes" role="radiogroup" aria-label={t('net.mode')}>
          {#each modes as m}
            <label class="mode" class:sel={net.mode === m}>
              <input type="radio" name="mode" value={m} bind:group={net.mode} />
              <strong>{t(`net.${m}.title`)}</strong>
              <span class="muted small">{t(`net.${m}.desc`)}</span>
            </label>
          {/each}
        </div>

        {#if net.mode === 'full'}
          <div class="fields full">
            <label class="field"><span>{t('net.rangeStart')}</span><input type="text" bind:value={net.full.rangeStart} class={inv('full.rangeStart')} placeholder="192.168.50.100" /></label>
            <label class="field"><span>{t('net.rangeEnd')}</span><input type="text" bind:value={net.full.rangeEnd} class={inv('full.rangeEnd')} placeholder="192.168.50.200" /></label>
            <label class="field"><span>{t('net.netmask')}</span><input type="text" bind:value={net.full.netmask} class={inv('full.netmask')} /></label>
            <label class="field"><span>{t('net.gateway')}</span><input type="text" bind:value={net.full.gateway} class={inv('full.gateway')} placeholder="192.168.50.1" /></label>
            <label class="field"><span>{t('net.dns')}</span><input type="text" bind:value={dnsText} class={inv('full.dns')} placeholder="1.1.1.1, 9.9.9.9" /><div class="help">{t('net.dnsHelp')}</div></label>
            <label class="field"><span>{t('net.domain')}</span><input type="text" bind:value={net.full.domain} class={inv('full.domain')} placeholder="lan" /></label>
            <label class="field"><span>{t('net.lease')}</span><input type="number" min="5" max="10080" bind:value={net.full.leaseMinutes} class={inv('full.leaseMinutes')} /></label>
          </div>
        {/if}
      </section>

      {#if error}<div class="notice err" role="alert">{error}</div>{/if}
      <div class="row">
        <button class="primary" type="submit" disabled={busy}>{busy ? t('common.saving') : t('common.save')}</button>
        {#if saved}<span class="badge ok" role="status">{t('common.saved')}</span>{/if}
      </div>
    </form>

    {#if savedMode === 'off'}
      <section class="panel">
        <h2>{t('net.values')}</h2>
        <div class="table-wrap">
          <table>
            <thead><tr><th>{t('net.values.client')}</th><th>{t('net.values.next')}</th><th>{t('net.values.file')}</th></tr></thead>
            <tbody>
              {#each values as v}
                <tr><td>{v.client}</td><td class="mono">{v.nextServer}</td><td class="mono">{v.bootFile}</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>
    {/if}

    {#if savedMode === 'full'}
      <section class="panel">
        <h2>{t('net.leases')}</h2>
        {#if leases.length === 0}
          <p class="muted">{t('net.leases.empty')}</p>
        {:else}
          <div class="table-wrap">
            <table>
              <thead><tr><th>{t('net.leases.ip')}</th><th>{t('net.leases.mac')}</th><th>{t('net.leases.host')}</th><th>{t('net.leases.expires')}</th><th></th></tr></thead>
              <tbody>
                {#each leases as l (l.mac)}
                  <tr>
                    <td class="mono">{l.ip}</td><td class="mono">{l.mac}</td><td>{l.hostname}</td><td>{fmtTime(l.expires)}</td>
                    <td><button class="icon danger" onclick={() => removeLease(l.mac)}>{t('common.delete')}</button></td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </section>
    {/if}
  {/if}
</div>

<style>
  .modes { display: grid; gap: 0.75rem; grid-template-columns: repeat(auto-fit, minmax(230px, 1fr)); }
  .mode {
    display: flex; flex-direction: column; gap: 0.3rem; border: 1px solid var(--line); border-radius: var(--radius);
    padding: 0.85rem 1rem; cursor: pointer; position: relative;
  }
  .mode input { position: absolute; opacity: 0; }
  .mode.sel { border-color: var(--accent); background: var(--accent-soft); }
  .mode:has(input:focus-visible) { outline: 2px solid var(--accent); outline-offset: 1px; }
  .full { margin-top: 1.1rem; }
</style>
