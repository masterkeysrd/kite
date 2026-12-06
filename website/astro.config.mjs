import { defineConfig } from 'astro/config'
import starlight from '@astrojs/starlight'
import preact from '@astrojs/preact'
import { satteri } from '@astrojs/markdown-satteri'
import { kiteExamples } from './scripts/snippets.mjs'

const site = process.env.DOCS_SITE || 'https://masterkeysrd.github.io'
const base = process.env.DOCS_BASE !== undefined ? process.env.DOCS_BASE || '/' : '/kite/'
const roots = ['../docs/', './src/content/docs/'].map(path => new URL(path, import.meta.url).href)

function guideLinks({ fileURL }) {
  if (!fileURL?.href.startsWith(roots[0])) return
  return {
    name: 'guide-links',
    link(node) {
      if (!/^(?![a-z]+:|\/)[^?#]+\.mdx?(?:[?#]|$)/i.test(node.url)) return
      const target = new URL(node.url, fileURL)
      const root = roots.find(prefix => target.href.startsWith(prefix))
      if (!root) return
      const slug = target.pathname.slice(new URL(root).pathname.length).replace(/\.mdx?$/, '').replace(/(?:^|\/)index$/, '')
      return { ...node, url: `${base.replace(/\/$/, '')}/${slug}${slug ? '/' : ''}${target.search}${target.hash}` }
    },
  }
}

const repo = 'https://github.com/masterkeysrd/kite'

const section = (label, directory, pages) => ({
  label,
  items: pages.map(([itemLabel, slug]) => ({
    label: itemLabel,
    slug: [directory, slug].filter(Boolean).join('/'),
  })),
})

export default defineConfig({
  site,
  base,
  markdown: { processor: satteri({ mdastPlugins: [guideLinks, kiteExamples()] }) },
  integrations: [
    preact(),
    starlight({
      title: 'Kite',
      description: 'Build interfaces in Go with reactive components, flexible layouts, and events.',
      social: [{ icon: 'github', label: 'GitHub', href: repo }],
      editLink: { baseUrl: `${repo}/edit/main/website/` },
      markdown: { processedDirs: ['../docs/'] },
      customCss: ['./src/styles/custom.css'],
      expressiveCode: {
        themes: ['github-dark-default', 'github-light'],
        styleOverrides: {
          borderRadius: '12px',
          borderColor: '#253146',
          codeBackground: '#0b101b',
          codePaddingBlock: '1rem',
          codePaddingInline: '1.25rem',
          frames: {
            editorBackground: '#0b101b',
            editorTabBarBackground: '#101726',
            editorTabBarBorderBottomColor: '#1f2a3f',
            editorActiveTabBackground: '#0b101b',
            editorActiveTabBorderColor: '#1f2a3f',
            editorActiveTabIndicatorTopColor: '#38bdf8',
            terminalBackground: '#0b101b',
            terminalTitlebarBackground: '#101726',
            terminalTitlebarBorderBottomColor: '#1f2a3f',
            frameBoxShadowCssValue: 'none',
          },
        },
      },
      components: {
        Header: './src/components/Header.astro',
        PageTitle: './src/components/PageTitle.astro',
        Sidebar: './src/components/Sidebar.astro',
      },
      routeMiddleware: './src/routeMiddleware.ts',
      sidebar: [
        section('Learn Kite', 'learn', [
          ['Quick Start', ''],
          ['Tutorial: Task Manager', 'tutorial-task-manager'],
        ]),
        section('Platforms', 'platforms', [['Choose a platform', '']]),
        section('Get Started', 'getting-started', [
          ['Terminal quickstart', 'quickstart'],
          ['GFX quickstart', 'gfx'],
          ['Thinking in Kite', 'concepts'],
        ]),
        section('Core', 'core', [
          ['Elements', 'elements'],
          ['Styling', 'styling'],
          ['Layout', 'layout'],
          ['Events and focus', 'events-and-focus'],
          ['Animation', 'animation'],
          ['Backends and terminal', 'backends-and-terminal'],
        ]),
        section('GFX', 'gfx', [
          ['Widgets', 'widgets'],
          ['Styling and units', 'styling'],
          ['Windows, fonts, and services', 'services'],
          ['Testing', 'testing'],
        ]),
        section('Kitex', 'kitex', [
          ['Components', 'components'],
          ['Hooks', 'hooks'],
          ['Ecosystem overview', 'ecosystem'],
        ]),
        section('Ecosystem', 'ecosystem', [
          ['Kites', 'kites'],
          ['Wind', 'wind'],
          ['Flight', 'flight'],
          ['Form', 'form'],
          ['Stage', 'stage'],
          ['Clipboard', 'clipboard'],
          ['WebAssembly', 'wasm'],
        ]),
        section('Inline CLI', 'inline-cli', [['Trail', 'trail']]),
        {
          label: 'Tooling',
          items: [
            { label: 'Testing', slug: 'tooling/testing' },
            { label: 'DevTools', slug: 'tooling/devtools' },
            { label: 'Performance', slug: 'tooling/performance' },
          ],
        },
        {
          label: 'Examples',
          items: [
            { label: 'Overview', slug: 'examples' },
            {
              label: 'Terminal',
              items: [
                { label: 'Controls & Overlays', slug: 'examples/term/controls' },
                { label: 'Layout, Focus & Animation', slug: 'examples/term/layout' },
                { label: 'Kitex', slug: 'examples/term/kitex' },
                { label: 'Ecosystem & Apps', slug: 'examples/term/ecosystem' },
              ],
            },
            {
              label: 'GFX',
              items: [{ label: 'Apps', slug: 'examples/gfx' }],
            },
          ],
        },
        { label: 'Architecture', items: [{ label: 'Pipeline overview', slug: 'architecture' }] },
      ],
    }),
  ],
})
