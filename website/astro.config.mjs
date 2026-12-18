import { cpSync, existsSync, rmSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'astro/config'
import starlight from '@astrojs/starlight'
import preact from '@astrojs/preact'
import { satteri } from '@astrojs/markdown-satteri'
import { kiteExamples } from './scripts/snippets.mjs'

const site = process.env.DOCS_SITE || 'https://masterkeysrd.github.io'
const base = process.env.DOCS_BASE !== undefined ? process.env.DOCS_BASE || '/' : '/kite/'
const roots = ['../docs/', './src/content/docs/'].map(path => new URL(path, import.meta.url).href)
const docsAssetsSrc = fileURLToPath(new URL('../docs/assets', import.meta.url))
const docsAssetsDst = fileURLToPath(new URL('./public/docs-assets', import.meta.url))
const docsAssetsURL = new URL('../docs/assets/', import.meta.url).href

if (existsSync(docsAssetsSrc)) {
  rmSync(docsAssetsDst, { recursive: true, force: true })
  cpSync(docsAssetsSrc, docsAssetsDst, { recursive: true })
}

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
    image(node) {
      if (!/^(?![a-z]+:|\/)/i.test(node.url)) return
      const target = new URL(node.url, fileURL)
      if (!target.href.startsWith(docsAssetsURL)) return
      const rel = target.pathname.slice(new URL(docsAssetsURL).pathname.length)
      return { ...node, url: `${base.replace(/\/$/, '')}/docs-assets/${rel}` }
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
        section('Get Started', 'getting-started', [
          ['Terminal quickstart', 'quickstart'],
          ['GFX quickstart', 'gfx'],
          ['Thinking in Kite', 'concepts'],
          ['Writing Kite code', 'code-style'],
        ]),
        section('Core', 'core', [
          ['Layout', 'layout'],
          ['Events & Focus', 'events-and-focus'],
          ['Animation', 'animation'],
        ]),
        section('Platforms', 'platforms', [
          ['Choose a platform', ''],
          ['Clipboard', 'clipboard'],
          ['Open URLs & files', 'open'],
          ['Menus & system tray', 'tray'],
          ['WebAssembly', 'wasm'],
        ]),
        section('Terminal', 'term', [
          ['Elements', 'elements'],
          ['Styling', 'styling'],
          ['Hooks', 'hooks'],
          ['Backends & Terminal', 'backends-and-terminal'],
          ['Testing', 'testing'],
          ['Inline CLI (Trail)', 'trail'],
        ]),
        section('GFX', 'gfx', [
          ['Elements', 'elements'],
          ['Styling and units', 'styling'],
          ['Hooks', 'hooks'],
          ['Windows, fonts, and services', 'services'],
          ['Menus, tray & multi-window', 'menus-and-tray'],
          ['Testing', 'testing'],
        ]),
        section('Kitex', 'kitex', [
          ['Components', 'components'],
          ['Hooks', 'hooks'],
        ]),
        section('Ecosystem', 'ecosystem', [
          ['Overview', ''],
          ['Kites', 'kites'],
          ['Wind', 'wind'],
          ['Flight', 'flight'],
          ['Form', 'form'],
          ['Stage', 'stage'],
        ]),
        {
          label: 'Tooling',
          items: [
            { label: 'DevTools', slug: 'tooling/devtools' },
            { label: 'Kite DevTools Protocol', slug: 'tooling/kdp' },
            { label: 'End-to-end tests', slug: 'tooling/e2e' },
            { label: 'Desktop control (osdrive)', slug: 'tooling/osdrive' },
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
        section('Architecture', 'architecture', [
          ['Overview & Pipeline', ''],
          ['DOM, Style & Events', 'dom-style-events'],
          ['Layout Engine (LayoutNG)', 'layout'],
          ['Kitex Reconciler', 'kitex-reconciler'],
          ['Reactive Layer & Tooling', 'kitex-and-tooling'],
        ]),
      ],
    }),
  ],
})
