<script>
  import { onMount } from 'svelte'
  import { get, post, del } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'
  import { fmtUptime, fmtSize, fmtTime } from '../lib/format.js'
  import { openStream } from '../lib/stream.js'
  import EventTable from '../lib/EventTable.svelte'

  let status = $state(null)
  let error = $state('')
  let events = $state([])
  let clients = $state([])
  let installed = $state(new Set())
  let localAfterInstall = $state(false)
  let scanning = $state(false)

  async function load() {
    try {
      let inst
      ;[status, clients, inst] = await Promise.all([get('/api/status'), get('/api/clients'), get('/api/installed')])
      installed = new Set(inst.installed.map((i) => i.mac))
      localAfterInstall = inst.localAfterInstall
      error = ''
    } catch (e) {
      error = e.message
    }
  }

  async function reinstall(mac) {
    try {
      await del(`/api/installed/${encodeURIComponent(mac)}`)
      await load()
    } catch (e) {
      error = e.message
    }
  }

  // The server notes why a PC got its menu (see app/rules.go).
  function ruleText(note) {
    if (!note) return ''
    if (note.startsWith('installed')) return t('rules.result.installed')
    if (note.startsWith('install running')) return t('rules.result.pending')
    const m = /^rule "(.*)"$/.exec(note)
    return m ? t('rules.result.rule', { rule: m[1] }) : note
  }

  async function scanNow() {
    scanning = true
    try {
      const r = await post('/api/network/scan')
      status = { ...status, scan: r.scan, checks: r.checks }
    } catch (e) {
      error = e.message
    } finally {
      scanning = false
    }
  }

  const problems = $derived(status ? status.checks.filter((c) => c.level !== 'ok') : [])
  const oks = $derived(status ? status.checks.filter((c) => c.level === 'ok') : [])
  const checkText = (c) => {
    const key = 'chk.' + c.code
    const s = t(key, c.params || {})
    return s === key ? c.msg : s
  }

  onMount(() => {
    load()
    get('/api/events?limit=12').then((ev) => (events = ev)).catch(() => {})
    const timer = setInterval(load, 5000)
    const close = openStream((e) => (events = [e, ...events].slice(0, 12)))
    return () => {
      clearInterval(timer)
      close()
    }
  })

  function svcBadge(s) {
    if (!s) return { cls: 'neutral', text: '' }
    if (s.mode === 'off') return { cls: 'neutral', text: t('common.off') }
    return s.running ? { cls: 'ok', text: t('common.running') } : { cls: 'err', text: t('common.stopped') }
  }
</script>

<div class="stack">
  <h1>{t('dash.title')}</h1>
  {#if error}<div class="notice err">{t('err.generic', { msg: error })}</div>{/if}
  {#if !status}
    <p class="muted">{t('common.loading')}</p>
  {:else}
    {#if status.network.error}<div class="notice err">{status.network.error}</div>{/if}
    {#if status.update?.available}
      <div class="notice info">{t('upd.available', { v: status.update.latest })} <a href={status.update.url} target="_blank" rel="noopener">{t('upd.notes')}</a> · <a href="#/system">{t('upd.how')}</a></div>
    {/if}
    {#if status.assets.missing.length}<div class="notice err">{t('dash.missing', { files: status.assets.missing.join(', ') })}</div>{/if}

    <section class="panel checks">
      <div class="row"><h2>{t('dash.checks')}</h2><span class="spacer"></span>
        <button type="button" class="secondary small" onclick={scanNow} disabled={scanning}>{scanning ? t('dash.scanning') : t('dash.scanNow')}</button>
      </div>
      {#each problems as c}
        <div class="notice {c.level === 'err' ? 'err' : 'warn'}">{checkText(c)}</div>
      {/each}
      {#if problems.length === 0}<div class="notice ok">{t('dash.checksOk')}</div>{/if}
      {#each oks as c}<div class="muted small">✓ {checkText(c)}</div>{/each}
      {#if status.scan && !status.scan.error}
        <div class="small scan">
          <span class="muted">{t('dash.scanAt', { time: fmtTime(status.scan.time), iface: status.scan.iface })}</span>
          {#if status.scan.servers.length === 0}<span class="muted">{t('dash.scanNone')}</span>{/if}
          {#each status.scan.servers as s}
            <span class="srv"><span class="mono">{s.id}</span>
              {#if s.address}<span class="badge neutral">{t('dash.srvAddr')}</span>{/if}
              {#if s.boot}<span class="badge warn">{t('dash.srvBoot')}{s.bootFile ? ': ' + s.bootFile : ''}</span>{/if}
            </span>
          {/each}
        </div>
      {:else if !status.scan}
        <div class="muted small">{t('dash.scanNever')}</div>
      {/if}
    </section>

    <section class="grid" aria-label={t('dash.services')}>
      {#each [['dash.dhcp', { ...status.services.dhcp }, status.services.dhcp.mode !== 'off' ? t('mode.' + status.services.dhcp.mode) + (status.services.dhcp.ports?.length ? ' · UDP ' + status.services.dhcp.ports.join(', ') : '') : t('dash.dhcpOff')], ['dash.tftp', status.services.tftp, 'UDP ' + status.services.tftp.port], ['dash.http', status.services.http, 'TCP ' + status.services.http.port]] as [key, svc, detail]}
        {@const b = svcBadge(svc)}
        <div class="panel svc">
          <div class="row"><strong>{t(key)}</strong><span class="spacer"></span><span class="badge {b.cls}"><span class="dot"></span>{b.text}</span></div>
          <div class="muted small">{detail}</div>
          {#if svc.error}<div class="notice err small">{svc.error}</div>{/if}
        </div>
      {/each}
      <div class="panel svc">
        <div class="row"><strong>{t('dash.smb')}</strong><span class="spacer"></span>
          {#if !status.services.smb.available}<span class="badge warn"><span class="dot"></span>{t('dash.smbMissing')}</span>{:else}<span class="badge {svcBadge(status.services.smb).cls}"><span class="dot"></span>{svcBadge(status.services.smb).text}</span>{/if}
        </div>
        <div class="muted small">TCP 445 · {t('dash.smbFor')}</div>
        {#if status.services.smb.error && status.services.smb.available}<div class="notice err small">{status.services.smb.error}</div>{/if}
      </div>
      <div class="panel svc">
        <div class="row"><strong>{t('dash.ui')}</strong><span class="spacer"></span><span class="badge ok"><span class="dot"></span>{t('common.running')}</span></div>
        <div class="muted small">{status.services.ui.tls ? 'HTTPS' : 'HTTP'} · TCP {status.services.ui.port}</div>
      </div>
    </section>

    <section class="panel">
      <h2>{t('dash.network')}</h2>
      <dl class="kv">
        <dt>{t('dash.iface')}</dt><dd class="mono">{status.network.iface || '-'}</dd>
        <dt>{t('dash.serverIp')}</dt><dd class="mono">{status.network.serverIp || '-'}</dd>
        <dt>{t('dash.subnet')}</dt><dd class="mono">{status.network.subnet || '-'}</dd>
        <dt>{t('dash.mode')}</dt><dd>{t('mode.' + status.network.mode)}</dd>
        <dt>{t('dash.bootUrl')}</dt><dd class="mono">{status.network.bootUrl}/boot.ipxe</dd>
        {#if status.network.mode === 'full'}<dt>{t('dash.leases')}</dt><dd>{status.activeLeases}</dd>{/if}
        <dt>{t('dash.images')}</dt><dd>{status.images} · {fmtSize(status.disk.images)} · {t('dash.free', { free: fmtSize(status.disk.free) })}</dd>
        <dt>{t('dash.bootfiles')}</dt><dd>{status.assets.versions || '-'}</dd>
        <dt>{t('dash.version')}</dt><dd>{status.version} · {status.hostname}</dd>
        <dt>{t('dash.uptime')}</dt><dd>{fmtUptime(status.uptimeSec)}</dd>
      </dl>
      <p class="muted small note">{status.network.secureBoot ? t('dash.secureBootOn') : t('dash.secureBoot')}</p>
    </section>

    <section class="panel">
      <h2>{t('dash.clients')}</h2>
      {#if clients.length === 0}
        <p class="muted">{t('dash.noClients')}</p>
      {:else}
        <div class="table-wrap">
          <table>
            <thead><tr><th>{t('dash.client')}</th><th>{t('dash.firmware')}</th><th>{t('dash.stage')}</th><th>{t('dash.installed')}</th><th>{t('dash.lastSeen')}</th></tr></thead>
            <tbody>
              {#each clients.slice(0, 15) as c (c.mac || c.ip)}
                <tr>
                  <td class="nowrap"><span class="mono">{c.mac || '-'}</span><br /><span class="muted mono">{c.ip || ''}</span>
                    {#if c.model || c.serial}<br /><span class="muted small">{[c.model, c.serial].filter(Boolean).join(', ')}</span>{/if}</td>
                  <td class="nowrap">{c.firmware || '-'}</td>
                  <td>
                    <span class="badge {c.stage === 'finished' ? 'ok' : 'neutral'}">{t('stage.' + c.stage)}</span>
                    {#if c.entryLabel || c.entry}<span>{c.entryLabel || c.entry}</span>{/if}
                    {#if c.detail}<span class="muted small mono">{c.detail}</span>{/if}
                    {#if c.rule}<br /><span class="muted small">{ruleText(c.rule)}</span>{/if}
                  </td>
                  <td>{#if c.installed}{c.host || ''}<br /><span class="muted small">{fmtTime(c.installed)}</span>{:else}-{/if}
                    {#if localAfterInstall && installed.has(c.mac)}<br /><button type="button" class="small" title={t('inst.installedIntro')} onclick={() => reinstall(c.mac)}>{t('inst.reinstall')}</button>{/if}</td>
                  <td class="nowrap small">{fmtTime(c.last)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </section>

    <section class="panel">
      <div class="row"><h2>{t('dash.recent')}</h2><span class="spacer"></span><a href="#/logs" class="small">{t('nav.logs')} →</a></div>
      <EventTable {events} empty={t('dash.noEvents')} />
    </section>
  {/if}
</div>

<style>
  section.grid { grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); }
  .svc { display: flex; flex-direction: column; gap: 0.35rem; }
  .note { margin: 0.9rem 0 0; }
  h2 { margin: 0; }
  section.panel h2 + dl { margin-top: 0.75rem; }
  section.panel > h2 + p, section.panel > h2 + .table-wrap { margin-top: 0.75rem; }
  .checks { display: flex; flex-direction: column; gap: 0.5rem; }
  .scan { display: flex; flex-wrap: wrap; gap: 0.4rem 0.8rem; align-items: center; }
  .srv { display: inline-flex; gap: 0.35rem; align-items: center; }
  .nowrap { white-space: nowrap; }
</style>
