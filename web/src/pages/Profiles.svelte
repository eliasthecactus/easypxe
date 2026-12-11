<script>
  import { onMount } from 'svelte'
  import { get, post, put, del } from '../lib/api.js'
  import { t } from '../lib/i18n.svelte.js'

  let data = $state(null)
  let images = $state([])
  let p = $state(null) // profile being edited
  let lines = $state({}) // textarea values for list fields
  let error = $state('')
  let errField = $state('')
  let saved = $state(false)
  let busy = $state(false)
  let preview = $state('')
  let format = $state('uefi')
  let previewImage = $state('')

  let appFilter = $state('')

  const recoverySizes = (cur) => [...new Set([0, 500, 750, 1000, 2000, cur || 0])].sort((a, b) => a - b)

  // A new locale brings its usual keyboard along.
  function pickLocale(id) {
    p.windows.locale = id
    const kb = data.windowsLists.locales.find((l) => l.id === id)?.kb
    if (kb && data.windowsLists.keyboards.some((k) => k.id === kb)) p.windows.keyboard = kb
  }

  async function load() {
    try {
      data = await get('/api/profiles')
      images = (await get('/api/images')).images.filter((i) => i.status === 'ready' && i.kind === 'windows')
    } catch (e) {
      error = e.message
    }
  }
  onMount(load)

  function edit(profile) {
    p = structuredClone($state.snapshot(profile))
    if (p.linux) {
      p.linux.password = ''
      lines = { sshKeys: p.linux.sshKeys.join('\n'), packages: p.linux.packages.join('\n'), post: p.linux.post.join('\n'), ntp: (p.linux.ntp ?? []).join(', ') }
      format = 'autoinstall'
    } else {
      lines = { firstLogon: p.windows.firstLogon.join('\n') }
      p.windows.removeApps ??= []
      format = 'uefi'
    }
    error = ''
    errField = ''
    preview = ''
  }

  function create(kind) {
    const d = structuredClone($state.snapshot(data.defaults[kind]))
    edit({ id: '', name: kind === 'windows' ? 'Windows' : 'Linux', kind, [kind]: d })
  }

  const split = (s) => s.split('\n').map((x) => x.trim()).filter(Boolean)

  function body() {
    const b = $state.snapshot(p)
    if (b.linux) {
      b.linux.sshKeys = split(lines.sshKeys)
      b.linux.packages = split(lines.packages.replaceAll(/[ ,]+/g, '\n'))
      b.linux.post = split(lines.post)
      b.linux.ntp = split(lines.ntp.replaceAll(/[ ,]+/g, '\n'))
    } else {
      b.windows.firstLogon = split(lines.firstLogon)
    }
    return b
  }

  async function save(ev) {
    ev.preventDefault()
    busy = true
    error = ''
    errField = ''
    try {
      const res = p.id ? await put(`/api/profiles/${p.id}`, body()) : await post('/api/profiles', body())
      await load()
      edit(res)
      saved = true
      setTimeout(() => (saved = false), 2500)
    } catch (e) {
      error = e.message
      errField = e.field || ''
    } finally {
      busy = false
    }
  }

  async function remove(profile) {
    if (!confirm(t('prof.deleteConfirm', { name: profile.name }))) return
    try {
      await del(`/api/profiles/${profile.id}`)
      if (p?.id === profile.id) p = null
      await load()
    } catch (e) {
      error = e.message
    }
  }

  async function showPreview() {
    try {
      const img = images.find((i) => i.id === previewImage)
      preview = (await post('/api/profiles/preview', { profile: body(), format, imageId: previewImage, edition: img?.editions?.[0]?.index ?? 1 })).text
      error = ''
      errField = ''
    } catch (e) {
      error = e.message
      errField = e.field || ''
    }
  }

  const inv = (f) => (errField === f ? 'invalid' : '')
</script>

<div class="stack">
  <div>
    <h1>{t('prof.title')}</h1>
    <p class="muted">{t('prof.intro')}</p>
  </div>
  {#if !data}
    <p class="muted">{error || t('common.loading')}</p>
  {:else}
    <section class="panel stack">
      {#if data.profiles.length === 0}<p class="muted">{t('prof.empty')}</p>{:else}
        <table>
          <thead><tr><th>{t('prof.name')}</th><th>{t('prof.kind')}</th><th></th></tr></thead>
          <tbody>
            {#each data.profiles as pr (pr.id)}
              <tr class:sel={p?.id === pr.id}>
                <td>{pr.name}</td>
                <td>{t('prof.kind.' + pr.kind)}</td>
                <td class="right"><button type="button" onclick={() => edit(pr)}>{t('prof.edit')}</button> <button type="button" class="danger" onclick={() => remove(pr)}>{t('common.delete')}</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
      <div class="row">
        <button type="button" onclick={() => create('windows')}>{t('prof.newWindows')}</button>
        <button type="button" onclick={() => create('linux')}>{t('prof.newLinux')}</button>
      </div>
    </section>

    {#if p}
      <form class="stack" onsubmit={save}>
        <section class="panel stack">
          <h2>{p.id ? t('prof.editing', { name: p.name }) : t('prof.new.' + p.kind)}</h2>
          <div class="fields">
            <label class="field"><span>{t('prof.name')}</span><input type="text" bind:value={p.name} maxlength="60" class={inv('name')} /></label>
          </div>
          <p class="notice warn small">{t('prof.secretsWarn')}</p>
        </section>

        {#if p.windows}
          {@const wl = data.windowsLists}
          <section class="panel stack">
            <h2>{t('prof.regional')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.uiLanguage')}</span>
                <select bind:value={p.windows.uiLanguage} class={inv('windows.uiLanguage')}>
                  <option value="">{t('prof.uiLanguageAuto')}</option>
                  {#each wl.languages as l}<option value={l.id}>{l.name}</option>{/each}
                </select>
              </label>
              <label class="field"><span>{t('prof.locale')}</span>
                <select value={p.windows.locale} onchange={(ev) => pickLocale(ev.target.value)} class={inv('windows.locale')}>
                  {#each wl.locales as l}<option value={l.id}>{l.name} ({l.id})</option>{/each}
                </select>
                <div class="help">{t('prof.localeHelp')}</div>
              </label>
              <label class="field"><span>{t('prof.keyboard')}</span>
                <select bind:value={p.windows.keyboard} class={inv('windows.keyboard')}>{#each wl.keyboards as k}<option value={k.id}>{k.name}</option>{/each}</select>
              </label>
              <label class="field"><span>{t('prof.timeZone')}</span>
                <select bind:value={p.windows.timeZone} class={inv('windows.timeZone')}>{#each wl.timeZones as z}<option value={z.id}>{z.name}</option>{/each}</select>
              </label>
            </div>
          </section>
          <section class="panel stack">
            <h2>{t('prof.setup')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.keyMode')}</span>
                <select bind:value={p.windows.keyMode}><option value="kms">{t('prof.key.kms')}</option><option value="none">{t('prof.key.none')}</option><option value="custom">{t('prof.key.custom')}</option></select>
              </label>
              {#if p.windows.keyMode === 'custom'}<label class="field"><span>{t('prof.productKey')}</span><input type="text" class="mono {inv('windows.productKey')}" bind:value={p.windows.productKey} placeholder="XXXXX-XXXXX-XXXXX-XXXXX-XXXXX" /></label>{/if}
              <label class="field"><span>{t('prof.nameMode')}</span>
                <select bind:value={p.windows.nameMode} class={inv('windows.nameMode')}><option value="random">{t('prof.name.random')}</option><option value="serial">{t('prof.name.serial')}</option></select>
              </label>
              <label class="field"><span>{t('prof.computerPrefix')}</span><input type="text" bind:value={p.windows.computerPrefix} maxlength="9" placeholder={p.windows.nameMode === 'serial' ? t('prof.computerNone') : t('prof.computerRandom')} class={inv('windows.computerPrefix')} /><div class="help">{p.windows.nameMode === 'serial' ? t('prof.computerHelpSerial') : t('prof.computerHelp')}</div></label>
              <label class="field"><span>{t('prof.recovery')}</span>
                <select value={String(p.windows.recoveryMb ?? 0)} onchange={(ev) => (p.windows.recoveryMb = Number(ev.target.value))} class={inv('windows.recoveryMb')}>
                  {#each recoverySizes(p.windows.recoveryMb) as n}<option value={String(n)}>{n ? `${n} MB` : t('prof.recoveryNone')}</option>{/each}
                </select>
                <div class="help">{t('prof.recoveryHelp')}</div>
              </label>
            </div>
            <label class="check"><input type="checkbox" bind:checked={p.windows.wipeDisk} /> {t('prof.wipeDisk')}</label>
            <label class="check"><input type="checkbox" bind:checked={p.windows.win11Bypass} /> {t('prof.bypass')}</label>
            <label class="check"><input type="checkbox" bind:checked={p.windows.skipOobe} /> {t('prof.skipOobe')}</label>
          </section>
          <section class="panel stack">
            <h2>{t('prof.account')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.user')}</span><input type="text" bind:value={p.windows.adminUser} maxlength="20" class={inv('windows.adminUser')} /></label>
              <label class="field"><span>{t('prof.password')}</span><input type="text" bind:value={p.windows.adminPassword} autocomplete="off" class={inv('windows.adminPassword')} /></label>
            </div>
            <label class="check"><input type="checkbox" bind:checked={p.windows.passwordNeverExpires} /> {t('prof.pwNeverExpires')}</label>
            <label class="check"><input type="checkbox" bind:checked={p.windows.autoLogon} /> {t('prof.autoLogon')}</label>
            <label class="check"><input type="checkbox" bind:checked={p.windows.report} /> {t('prof.report')}</label>
            <label class="field"><span>{t('prof.firstLogon')}</span><textarea bind:value={lines.firstLogon} spellcheck="false" class={inv('windows.firstLogon')}></textarea><div class="help">{t('prof.firstLogonHelp')}</div></label>
          </section>
          <section class="panel stack">
            <h2>{t('prof.system')}</h2>
            <div class="checks">
              {#each ['noAutoBitLocker', 'remoteDesktop', 'allowPsScripts', 'longPaths', 'noEdgeFirstRun', 'noWidgets', 'noSuggestions', 'noBingSearch'] as k}
                <label class="check"><input type="checkbox" bind:checked={p.windows[k]} /> {t('prof.win.' + k)}</label>
              {/each}
            </div>
          </section>
          <section class="panel stack">
            <h2>{t('prof.desktop')}</h2>
            <div class="checks">
              {#each ['showFileExt', 'launchToThisPc', 'taskbarLeft', 'hideTaskView', 'classicMenu'] as k}
                <label class="check"><input type="checkbox" bind:checked={p.windows[k]} /> {t('prof.win.' + k)}</label>
              {/each}
            </div>
            <div class="fields">
              <label class="field"><span>{t('prof.taskbarSearch')}</span>
                <select bind:value={p.windows.taskbarSearch} class={inv('windows.taskbarSearch')}>
                  {#each ['', 'hide', 'icon', 'box'] as v}<option value={v}>{t('prof.search.' + (v || 'default'))}</option>{/each}
                </select>
              </label>
            </div>
          </section>
          <section class="panel stack">
            <h2>{t('prof.apps')} {#if p.windows.removeApps.length}<span class="badge neutral">{p.windows.removeApps.length}</span>{/if}</h2>
            <p class="help">{t('prof.appsHelp')}</p>
            <div class="row">
              <input type="search" bind:value={appFilter} placeholder={t('prof.appsFilter')} class="auto" />
              <button type="button" class="link" onclick={() => (p.windows.removeApps = [])}>{t('prof.appsNone')}</button>
            </div>
            <div class="checks apps {inv('windows.removeApps')}">
              {#each wl.apps.filter((x) => !appFilter || x.name.toLowerCase().includes(appFilter.toLowerCase())) as app (app.id)}
                <label class="check"><input type="checkbox" value={app.id} bind:group={p.windows.removeApps} /> {app.name}</label>
              {/each}
            </div>
          </section>
          <section class="panel stack">
            <h2>{t('prof.wifi')}</h2>
            <label class="check"><input type="checkbox" checked={!!p.windows.wifi} onchange={(ev) => (p.windows.wifi = ev.target.checked ? { ssid: '', password: '', auth: 'wpa2', hidden: false } : null)} /> {t('prof.wifiOn')}</label>
            {#if p.windows.wifi}
              <div class="fields">
                <label class="field"><span>{t('prof.wifiSsid')}</span><input type="text" bind:value={p.windows.wifi.ssid} maxlength="32" class={inv('windows.wifi.ssid')} /></label>
                <label class="field"><span>{t('prof.wifiAuth')}</span>
                  <select bind:value={p.windows.wifi.auth}><option value="wpa2">WPA2-Personal</option><option value="wpa3">WPA3-Personal</option><option value="open">{t('prof.wifiOpen')}</option></select>
                </label>
                {#if p.windows.wifi.auth !== 'open'}<label class="field"><span>{t('prof.wifiPassword')}</span><input type="text" bind:value={p.windows.wifi.password} maxlength="63" autocomplete="off" class={inv('windows.wifi.password')} /></label>{/if}
              </div>
              <label class="check"><input type="checkbox" bind:checked={p.windows.wifi.hidden} /> {t('prof.wifiHidden')}</label>
              <p class="help">{t('prof.wifiHelp')}</p>
            {/if}
          </section>
          <section class="panel stack">
            <h2>{t('prof.scripts')}</h2>
            <p class="help">{t('prof.scriptsHelp')}</p>
            <label class="field"><span>{t('prof.scriptSystem')}</span><textarea bind:value={p.windows.scriptSystem} spellcheck="false" class="mono {inv('windows.scriptSystem')}"></textarea><div class="help">{t('prof.scriptSystemHelp')}</div></label>
            <label class="field"><span>{t('prof.scriptFirstLogon')}</span><textarea bind:value={p.windows.scriptFirstLogon} spellcheck="false" class="mono {inv('windows.scriptFirstLogon')}"></textarea><div class="help">{t('prof.scriptFirstLogonHelp')}</div></label>
            <label class="field"><span>{t('prof.scriptUser')}</span><textarea bind:value={p.windows.scriptUser} spellcheck="false" class="mono {inv('windows.scriptUser')}"></textarea><div class="help">{t('prof.scriptUserHelp')}</div></label>
          </section>
          <details class="panel">
            <summary>{t('prof.expert')}</summary>
            <label class="field raw"><span>{t('prof.rawXml')}</span><textarea bind:value={p.windows.rawXml} spellcheck="false" class={inv('windows.rawXml')}></textarea><div class="help">{t('prof.rawHelpWin')}</div></label>
          </details>
        {:else}
          <section class="panel stack">
            <h2>{t('prof.regional')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.locale')}</span>
                <select bind:value={p.linux.locale} class={inv('linux.locale')}>
                  {#if !data.linuxLocales.includes(p.linux.locale)}<option value={p.linux.locale}>{p.linux.locale}</option>{/if}
                  {#each data.linuxLocales as l}<option value={l}>{l}</option>{/each}
                </select>
              </label>
              <label class="field"><span>{t('prof.keyboard')}</span><select bind:value={p.linux.keyboard}>{#each data.keyboards as k}<option value={k.id}>{k.label}</option>{/each}</select></label>
              <label class="field"><span>{t('prof.timeZone')}</span>
                <select bind:value={p.linux.timeZone} class={inv('linux.timeZone')}>
                  {#if !data.linuxTimeZones.includes(p.linux.timeZone)}<option value={p.linux.timeZone}>{p.linux.timeZone}</option>{/if}
                  {#each data.linuxTimeZones as z}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}
                </select>
              </label>
              <label class="field"><span>{t('prof.nameMode')}</span>
                <select bind:value={p.linux.hostMode} class={inv('linux.hostMode')}><option value="random">{t('prof.name.random')}</option><option value="serial">{t('prof.name.serial')}</option></select>
              </label>
              <label class="field"><span>{t('prof.hostPrefix')}</span><input type="text" bind:value={p.linux.hostPrefix} placeholder={p.linux.hostMode === 'serial' ? t('prof.computerNone') : t('prof.hostAuto')} class={inv('linux.hostPrefix')} /><div class="help">{p.linux.hostMode === 'serial' ? t('prof.hostHelpSerial') : t('prof.hostHelp')}</div></label>
            </div>
          </section>
          <section class="panel stack">
            <h2>{t('prof.disk')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.diskTarget')}</span>
                <select bind:value={p.linux.disk} class={inv('linux.disk')}><option value="first">{t('prof.disk.first')}</option><option value="largest">{t('prof.disk.largest')}</option></select>
              </label>
              <label class="field"><span>{t('prof.layout')}</span>
                <select bind:value={p.linux.layout} class={inv('linux.layout')}><option value="lvm">{t('prof.layout.lvm')}</option><option value="plain">{t('prof.layout.plain')}</option></select>
              </label>
            </div>
            <label class="check"><input type="checkbox" bind:checked={p.linux.encrypt} /> {t('prof.encrypt')}</label>
            {#if p.linux.encrypt}
              <div class="fields">
                <label class="field"><span>{t('prof.passphrase')}</span><input type="text" bind:value={p.linux.passphrase} autocomplete="off" maxlength="127" class={inv('linux.passphrase')} /><div class="help">{t('prof.passphraseHelp')}</div></label>
              </div>
            {/if}
            <p class="notice warn small">{t('prof.linuxDiskWipe')}</p>
          </section>
          <section class="panel stack">
            <h2>{t('prof.account')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.user')}</span><input type="text" bind:value={p.linux.user} class={inv('linux.user')} /></label>
              <label class="field"><span>{t('prof.password')}</span><input type="password" bind:value={p.linux.password} autocomplete="new-password" placeholder={p.linux.passwordHash ? t('prof.passwordKeep') : ''} class={inv('linux.password')} /></label>
            </div>
            <label class="field"><span>{t('prof.sshKeys')}</span><textarea bind:value={lines.sshKeys} spellcheck="false" placeholder="ssh-ed25519 AAAA... user@host" class={inv('linux.sshKeys')}></textarea><div class="help">{t('prof.sshKeysHelp')}</div></label>
          </section>
          <section class="panel stack">
            <h2>{t('prof.software')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.installType')}</span>
                <select bind:value={p.linux.installType} class={inv('linux.installType')}>
                  {#each ['minimal', 'server', 'desktop'] as v}<option value={v}>{t('prof.install.' + v)}</option>{/each}
                </select>
              </label>
              <label class="field"><span>{t('prof.mirror')}</span><input type="url" bind:value={p.linux.mirror} placeholder={t('prof.mirrorDefault')} class={inv('linux.mirror')} /><div class="help">{t('prof.mirrorHelp')}</div></label>
              <label class="field"><span>{t('prof.proxy')}</span><input type="url" bind:value={p.linux.proxy} placeholder="http://proxy.example.com:3128" class={inv('linux.proxy')} /></label>
            </div>
            <label class="check"><input type="checkbox" bind:checked={p.linux.autoUpdates} /> {t('prof.autoUpdates')}</label>
            <label class="field"><span>{t('prof.packages')}</span><textarea bind:value={lines.packages} spellcheck="false" placeholder="htop curl" class={inv('linux.packages')}></textarea></label>
          </section>
          <section class="panel stack">
            <h2>{t('prof.system')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.ntp')}</span><input type="text" bind:value={lines.ntp} placeholder={t('prof.ntpDefault')} class={inv('linux.ntp')} /><div class="help">{t('prof.ntpHelp')}</div></label>
              <label class="field"><span>{t('prof.selinux')}</span>
                <select bind:value={p.linux.selinux} class={inv('linux.selinux')}><option value="">{t('prof.selinux.default')}</option><option value="enforcing">Enforcing</option><option value="permissive">Permissive</option></select>
                <div class="help">{t('prof.selinuxHelp')}</div>
              </label>
            </div>
            <label class="check"><input type="checkbox" bind:checked={p.linux.firewall} /> {t('prof.firewall')}</label>
            <label class="field"><span>{t('prof.post')}</span><textarea bind:value={lines.post} spellcheck="false" class={inv('linux.post')}></textarea><div class="help">{t('prof.postHelp')}</div></label>
            <label class="check"><input type="checkbox" bind:checked={p.linux.report} /> {t('prof.report')}</label>
          </section>
          <details class="panel">
            <summary>{t('prof.expert')}</summary>
            <p class="help">{t('prof.rawHelpLinux')}</p>
            <label class="field raw"><span>Ubuntu autoinstall (user-data)</span><textarea bind:value={p.linux.rawAutoinstall} spellcheck="false"></textarea></label>
            <label class="field raw"><span>Debian preseed</span><textarea bind:value={p.linux.rawPreseed} spellcheck="false"></textarea></label>
            <label class="field raw"><span>Kickstart</span><textarea bind:value={p.linux.rawKickstart} spellcheck="false"></textarea></label>
          </details>
        {/if}

        {#if error}<div class="notice err" role="alert">{error}</div>{/if}
        <div class="row">
          <button class="primary" type="submit" disabled={busy}>{busy ? t('common.saving') : t('common.save')}</button>
          <button type="button" onclick={() => (p = null)}>{t('common.close')}</button>
          <span class="spacer"></span>
          <select bind:value={format} aria-label={t('prof.format')} class="auto">
            {#if p.windows}
              <option value="uefi">autounattend.xml (UEFI)</option><option value="bios">autounattend.xml (BIOS)</option>
            {:else}
              <option value="autoinstall">Ubuntu autoinstall</option><option value="preseed">Debian preseed</option><option value="kickstart">Kickstart</option>
            {/if}
          </select>
          {#if p.windows && images.length}
            <select bind:value={previewImage} aria-label={t('prof.previewImage')} class="auto">
              <option value="">{t('prof.noImage')}</option>
              {#each images as i}<option value={i.id}>{i.name}</option>{/each}
            </select>
          {/if}
          <button type="button" onclick={showPreview}>{t('prof.preview')}</button>
          {#if saved}<span class="badge ok" role="status">{t('common.saved')}</span>{/if}
        </div>
      </form>
      {#if preview}<pre>{preview}</pre>{/if}
    {/if}
  {/if}
</div>

<style>
  .check { display: flex; gap: 0.5rem; align-items: center; }
  .right { text-align: right; white-space: nowrap; }
  tr.sel td { background: var(--accent-soft); }
  .raw { margin-top: 0.8rem; }
  .raw textarea { min-height: 10rem; }
  details summary { cursor: pointer; font-weight: 600; }
  select.auto, input.auto { width: auto; }
  .checks { display: grid; gap: 0.45rem 1.2rem; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); }
  .checks.apps { max-height: 22rem; overflow: auto; padding: 0.2rem; }
  .checks.invalid { outline: 2px solid var(--err); border-radius: 6px; }
  button.link { background: none; border: none; color: var(--accent); padding: 0; cursor: pointer; }
  textarea.mono { font-family: var(--mono, ui-monospace, monospace); }
</style>
