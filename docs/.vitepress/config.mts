import { defineConfig } from 'vitepress'

const repo = 'https://github.com/eliasthecactus/easypxe'

export default defineConfig({
  title: 'easypxe',
  description: 'A PXE boot server you set up in five minutes and run from a web page.',
  base: '/easypxe/',
  lang: 'en',
  cleanUrls: true,
  lastUpdated: true,
  srcExclude: ['README.md'],
  head: [['link', { rel: 'icon', type: 'image/svg+xml', href: '/easypxe/logo.svg' }]],
  themeConfig: {
    logo: '/logo.svg',
    nav: [
      { text: 'Guide', link: '/guide/introduction', activeMatch: '/guide/' },
      { text: 'How it works', link: '/how-it-works/overview', activeMatch: '/how-it-works/' },
      { text: 'Reference', link: '/reference/windows-profile', activeMatch: '/reference/' },
      { text: 'Releases', link: `${repo}/releases` },
    ],
    sidebar: [
      {
        text: 'Guide',
        items: [
          { text: 'Introduction', link: '/guide/introduction' },
          { text: 'Install', link: '/guide/install' },
          { text: 'First steps', link: '/guide/first-steps' },
          { text: 'Images', link: '/guide/images' },
          { text: 'Profiles', link: '/guide/profiles' },
          { text: 'Boot menu', link: '/guide/boot-menu' },
          { text: 'Boot rules', link: '/guide/boot-rules' },
          { text: 'Dashboard and logs', link: '/guide/dashboard' },
          { text: 'Backup and updates', link: '/guide/backup-updates' },
          { text: 'Troubleshooting', link: '/guide/troubleshooting' },
        ],
      },
      {
        text: 'How it works',
        items: [
          { text: 'Overview', link: '/how-it-works/overview' },
          { text: 'Network boot, step by step', link: '/how-it-works/boot-flow' },
          { text: 'DHCP modes', link: '/how-it-works/network-modes' },
          { text: 'Who gets which boot', link: '/how-it-works/decisions' },
          { text: 'Windows installs', link: '/how-it-works/windows' },
          { text: 'Linux installs', link: '/how-it-works/linux' },
          { text: 'Secure Boot', link: '/how-it-works/secure-boot' },
        ],
      },
      {
        text: 'Reference',
        items: [
          { text: 'Windows profile', link: '/reference/windows-profile' },
          { text: 'Linux profile', link: '/reference/linux-profile' },
          { text: 'Configuration', link: '/reference/configuration' },
          { text: 'Ports and firewall', link: '/reference/ports' },
          { text: 'Boot server URLs', link: '/reference/boot-urls' },
          { text: 'Admin API', link: '/reference/api' },
          { text: 'Data directory', link: '/reference/data-directory' },
          { text: 'Security', link: '/reference/security' },
          { text: 'Limits', link: '/reference/limits' },
        ],
      },
    ],
    socialLinks: [{ icon: 'github', link: repo }],
    editLink: { pattern: `${repo}/edit/main/docs/:path`, text: 'Edit this page on GitHub' },
    search: { provider: 'local' },
    outline: { level: [2, 3] },
    footer: {
      message: 'MIT licence. Bundled iPXE and wimboot are GPL.',
      copyright: 'easypxe',
    },
  },
  markdown: {
    languageAlias: { ipxe: 'sh' },
    config(md) {
      // ```mermaid blocks become a client-side diagram
      const fence = md.renderer.rules.fence!
      md.renderer.rules.fence = (tokens, idx, options, env, self) => {
        const t = tokens[idx]
        if (t.info.trim() === 'mermaid') return `<Mermaid code="${encodeURIComponent(t.content)}" />`
        return fence(tokens, idx, options, env, self)
      }
    },
  },
})
