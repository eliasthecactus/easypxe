<script>
  import { onMount } from 'svelte'
  import { get, post, setUnauthorizedHandler } from './lib/api.js'
  import { t, i18n, setLang } from './lib/i18n.svelte.js'
  import Login from './pages/Login.svelte'
  import Dashboard from './pages/Dashboard.svelte'
  import Network from './pages/Network.svelte'
  import Menu from './pages/Menu.svelte'
  import Images from './pages/Images.svelte'
  import Profiles from './pages/Profiles.svelte'
  import Logs from './pages/Logs.svelte'
  import System from './pages/System.svelte'

  const pages = [
    { id: 'dashboard', key: 'nav.dashboard', comp: Dashboard },
    { id: 'network', key: 'nav.network', comp: Network },
    { id: 'images', key: 'nav.images', comp: Images },
    { id: 'profiles', key: 'nav.profiles', comp: Profiles },
    { id: 'menu', key: 'nav.menu', comp: Menu },
    { id: 'logs', key: 'nav.logs', comp: Logs },
    { id: 'system', key: 'nav.system', comp: System },
  ]

  let session = $state(null) // null = unknown, {authenticated, user, version}
  let route = $state(currentRoute())

  function currentRoute() {
    const r = location.hash.replace(/^#\/?/, '')
    return pages.some((p) => p.id === r) ? r : 'dashboard'
  }

  const Page = $derived(pages.find((p) => p.id === route)?.comp ?? Dashboard)

  async function loadSession() {
    try {
      session = await get('/api/session')
    } catch {
      session = { authenticated: false }
    }
  }

  async function logout() {
    try {
      await post('/api/logout')
    } finally {
      session = { ...session, authenticated: false }
    }
  }

  onMount(() => {
    document.documentElement.lang = i18n.lang
    setUnauthorizedHandler(() => (session = { ...session, authenticated: false }))
    const onHash = () => (route = currentRoute())
    window.addEventListener('hashchange', onHash)
    loadSession()
    return () => window.removeEventListener('hashchange', onHash)
  })
</script>

{#if session === null}
  <div class="center muted">{t('common.loading')}</div>
{:else if !session.authenticated}
  <Login onlogin={loadSession} />
{:else}
  <div class="shell">
    <aside>
      <div class="brand">
        <img src="/favicon.svg" alt="" width="28" height="28" />
        <div>
          <strong>easypxe</strong>
          <div class="muted small">{session.version}</div>
        </div>
      </div>
      <nav aria-label="Main">
        {#each pages as p}
          <a href={'#/' + p.id} class:active={route === p.id} aria-current={route === p.id ? 'page' : undefined}>{t(p.key)}</a>
        {/each}
      </nav>
      <div class="bottom">
        <div class="lang" role="group" aria-label="Language">
          <button class:sel={i18n.lang === 'en'} onclick={() => setLang('en')}>EN</button>
          <button class:sel={i18n.lang === 'de'} onclick={() => setLang('de')}>DE</button>
        </div>
        <div class="muted small user">{session.user}</div>
        <button onclick={logout}>{t('nav.logout')}</button>
      </div>
    </aside>
    <main>
      {#key route}
        <Page />
      {/key}
    </main>
  </div>
{/if}

<style>
  .center { display: grid; place-items: center; min-height: 100vh; }
  .shell { display: grid; grid-template-columns: 220px minmax(0, 1fr); min-height: 100vh; }
  aside {
    background: var(--panel); border-right: 1px solid var(--line); padding: 1.1rem 0.9rem;
    display: flex; flex-direction: column; gap: 1.2rem; position: sticky; top: 0; height: 100vh;
  }
  .brand { display: flex; gap: 0.6rem; align-items: center; padding: 0 0.4rem; }
  nav { display: flex; flex-direction: column; gap: 0.15rem; }
  nav a { text-decoration: none; color: var(--text); padding: 0.5rem 0.7rem; border-radius: 8px; }
  nav a:hover { background: var(--code); }
  nav a.active { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
  .bottom { margin-top: auto; display: flex; flex-direction: column; gap: 0.6rem; padding: 0 0.4rem; }
  .lang { display: flex; gap: 0.3rem; }
  .lang button { padding: 0.2rem 0.6rem; font-size: 0.8rem; }
  .lang button.sel { background: var(--accent-soft); border-color: var(--accent); color: var(--accent); font-weight: 600; }
  .user { overflow-wrap: anywhere; }
  main { padding: 1.75rem 2rem; max-width: 1100px; width: 100%; }
  @media (max-width: 760px) {
    .shell { grid-template-columns: 1fr; }
    aside { position: static; height: auto; flex-direction: row; flex-wrap: wrap; align-items: center; }
    nav { flex-direction: row; flex-wrap: wrap; }
    .bottom { margin-top: 0; flex-direction: row; align-items: center; margin-left: auto; }
    main { padding: 1.2rem; }
  }
</style>
