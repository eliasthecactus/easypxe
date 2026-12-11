<script>
  import { post } from '../lib/api.js'
  import { t, i18n, setLang } from '../lib/i18n.svelte.js'

  let { onlogin } = $props()
  let username = $state('admin')
  let password = $state('')
  let error = $state('')
  let busy = $state(false)

  async function submit(e) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      await post('/api/login', { username, password })
      password = ''
      onlogin()
    } catch (err) {
      error = err.status === 401 ? t('login.wrong') : err.status === 429 ? t('login.limited') : err.message
    } finally {
      busy = false
    }
  }
</script>

<div class="wrap">
  <form class="panel" onsubmit={submit}>
    <div class="head">
      <img src="/favicon.svg" alt="" width="40" height="40" />
      <div>
        <h1>easypxe</h1>
        <div class="muted small">{t('app.tagline')}</div>
      </div>
    </div>
    <h2>{t('login.title')}</h2>
    {#if error}<div class="notice err" role="alert">{error}</div>{/if}
    <label class="field">
      <span>{t('login.user')}</span>
      <input type="text" bind:value={username} autocomplete="username" required />
    </label>
    <label class="field">
      <span>{t('login.password')}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input type="password" bind:value={password} autocomplete="current-password" required autofocus />
    </label>
    <button class="primary" type="submit" disabled={busy}>{t('login.submit')}</button>
    <p class="muted small">{t('login.hint')}</p>
    <div class="lang">
      <button type="button" class:sel={i18n.lang === 'en'} onclick={() => setLang('en')}>EN</button>
      <button type="button" class:sel={i18n.lang === 'de'} onclick={() => setLang('de')}>DE</button>
    </div>
  </form>
</div>

<style>
  .wrap { min-height: 100vh; display: grid; place-items: center; padding: 1rem; }
  form { width: min(380px, 100%); display: flex; flex-direction: column; gap: 0.9rem; padding: 1.6rem; }
  .head { display: flex; gap: 0.75rem; align-items: center; margin-bottom: 0.4rem; }
  h1 { margin: 0; }
  h2 { margin: 0; }
  p { margin: 0; }
  .lang { display: flex; gap: 0.3rem; justify-content: flex-end; }
  .lang button { padding: 0.15rem 0.55rem; font-size: 0.8rem; }
  .lang button.sel { border-color: var(--accent); color: var(--accent); font-weight: 600; }
</style>
