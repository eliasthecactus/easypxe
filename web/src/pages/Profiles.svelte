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

  const winTZ = ['W. Europe Standard Time', 'Romance Standard Time', 'Central Europe Standard Time', 'GMT Standard Time', 'UTC', 'Eastern Standard Time', 'Central Standard Time', 'Pacific Standard Time']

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
      lines = { sshKeys: p.linux.sshKeys.join('\n'), packages: p.linux.packages.join('\n'), post: p.linux.post.join('\n') }
      format = 'autoinstall'
    } else {
      lines = { firstLogon: p.windows.firstLogon.join('\n') }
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
          <section class="panel stack">
            <h2>{t('prof.regional')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.uiLanguage')}</span><input type="text" bind:value={p.windows.uiLanguage} placeholder={t('prof.uiLanguageAuto')} class={inv('windows.uiLanguage')} /></label>
              <label class="field"><span>{t('prof.locale')}</span><input type="text" bind:value={p.windows.locale} placeholder="de-CH" class={inv('windows.locale')} /></label>
              <label class="field"><span>{t('prof.keyboard')}</span><select bind:value={p.windows.keyboard}>{#each data.keyboards as k}<option value={k.id}>{k.label}</option>{/each}</select></label>
              <label class="field"><span>{t('prof.timeZone')}</span><input type="text" list="win-tz" bind:value={p.windows.timeZone} class={inv('windows.timeZone')} /></label>
            </div>
            <datalist id="win-tz">{#each winTZ as z}<option value={z}></option>{/each}</datalist>
          </section>
          <section class="panel stack">
            <h2>{t('prof.setup')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.keyMode')}</span>
                <select bind:value={p.windows.keyMode}><option value="kms">{t('prof.key.kms')}</option><option value="none">{t('prof.key.none')}</option><option value="custom">{t('prof.key.custom')}</option></select>
              </label>
              {#if p.windows.keyMode === 'custom'}<label class="field"><span>{t('prof.productKey')}</span><input type="text" class="mono {inv('windows.productKey')}" bind:value={p.windows.productKey} placeholder="XXXXX-XXXXX-XXXXX-XXXXX-XXXXX" /></label>{/if}
              <label class="field"><span>{t('prof.computerPrefix')}</span><input type="text" bind:value={p.windows.computerPrefix} maxlength="9" placeholder={t('prof.computerRandom')} class={inv('windows.computerPrefix')} /><div class="help">{t('prof.computerHelp')}</div></label>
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
            <label class="check"><input type="checkbox" bind:checked={p.windows.autoLogon} /> {t('prof.autoLogon')}</label>
            <label class="check"><input type="checkbox" bind:checked={p.windows.report} /> {t('prof.report')}</label>
            <label class="field"><span>{t('prof.firstLogon')}</span><textarea bind:value={lines.firstLogon} spellcheck="false" class={inv('windows.firstLogon')}></textarea><div class="help">{t('prof.firstLogonHelp')}</div></label>
          </section>
          <details class="panel">
            <summary>{t('prof.expert')}</summary>
            <label class="field raw"><span>{t('prof.rawXml')}</span><textarea bind:value={p.windows.rawXml} spellcheck="false" class={inv('windows.rawXml')}></textarea><div class="help">{t('prof.rawHelpWin')}</div></label>
          </details>
        {:else}
          <section class="panel stack">
            <h2>{t('prof.regional')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.locale')}</span><input type="text" bind:value={p.linux.locale} placeholder="en_US.UTF-8" class={inv('linux.locale')} /></label>
              <label class="field"><span>{t('prof.keyboard')}</span><select bind:value={p.linux.keyboard}>{#each data.keyboards as k}<option value={k.id}>{k.label}</option>{/each}</select></label>
              <label class="field"><span>{t('prof.timeZone')}</span><input type="text" bind:value={p.linux.timeZone} placeholder="Europe/Zurich" class={inv('linux.timeZone')} /></label>
              <label class="field"><span>{t('prof.hostPrefix')}</span><input type="text" bind:value={p.linux.hostPrefix} placeholder={t('prof.hostAuto')} class={inv('linux.hostPrefix')} /><div class="help">{t('prof.hostHelp')}</div></label>
            </div>
            <p class="notice info small">{t('prof.linuxDisk')}</p>
          </section>
          <section class="panel stack">
            <h2>{t('prof.account')}</h2>
            <div class="fields">
              <label class="field"><span>{t('prof.user')}</span><input type="text" bind:value={p.linux.user} class={inv('linux.user')} /></label>
              <label class="field"><span>{t('prof.password')}</span><input type="password" bind:value={p.linux.password} autocomplete="new-password" placeholder={p.linux.passwordHash ? t('prof.passwordKeep') : ''} class={inv('linux.password')} /></label>
            </div>
            <label class="field"><span>{t('prof.sshKeys')}</span><textarea bind:value={lines.sshKeys} spellcheck="false" placeholder="ssh-ed25519 AAAA... user@host" class={inv('linux.sshKeys')}></textarea></label>
          </section>
          <section class="panel stack">
            <h2>{t('prof.software')}</h2>
            <label class="field"><span>{t('prof.packages')}</span><textarea bind:value={lines.packages} spellcheck="false" placeholder="htop curl" class={inv('linux.packages')}></textarea></label>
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
  select.auto { width: auto; }
</style>
