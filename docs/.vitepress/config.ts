import { defineConfig } from 'vitepress'

const repo = 'https://github.com/masterkeysrd/kite'

function section(text: string, directory: string, pages: [string, string][]) {
  return { text, items: pages.map(([text, slug]) => ({ text, link: `/${directory}/${slug}` })) }
}

export default defineConfig({
  title: 'Kite',
  description: 'Build terminal interfaces in Go with elements, reactive components, and inline output.',
  base: process.env.VITEPRESS_BASE || '/kite/',
  cleanUrls: true,
  ignoreDeadLinks: false,
  srcExclude: ['adrs/**', 'decisions.md', 'roadmap.md', 'tapes/**'],
  themeConfig: {
    search: { provider: 'local' },
    nav: [
      { text: 'Guide', link: '/getting-started/quickstart' },
      { text: 'Examples', link: '/tooling/examples' },
      { text: 'Go API', link: 'https://pkg.go.dev/github.com/masterkeysrd/kite' },
    ],
    sidebar: [
      section('Getting Started', 'getting-started', [['Quickstart', 'quickstart'], ['Concepts', 'concepts']]),
      section('Core', 'core', [
        ['Elements', 'elements'], ['Styling', 'styling'], ['Layout', 'layout'],
        ['Events and focus', 'events-and-focus'], ['Animation', 'animation'],
        ['Backends and terminal', 'backends-and-terminal'],
      ]),
      section('Kitex', 'kitex', [['Components', 'components'], ['Hooks', 'hooks'], ['Ecosystem', 'ecosystem']]),
      section('Inline CLI', 'inline-cli', [['Trail', 'trail']]),
      section('Tooling', 'tooling', [['Testing', 'testing'], ['DevTools', 'devtools'], ['Examples', 'examples']]),
      { text: 'Architecture', link: '/architecture' },
    ],
    socialLinks: [{ icon: 'github', link: repo }],
    editLink: { pattern: `${repo}/edit/main/docs/:path` },
  },
})
