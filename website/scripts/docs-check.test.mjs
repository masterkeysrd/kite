import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { checkApiTabs, checkDocs, checkLinks, checkTabs, docsBase } from './docs-check.mjs'

const platforms = ['Terminal', 'GFX']
const platformRoles = ['quickstart']
const platformPages = {
  Terminal: { quickstart: 'getting-started/quickstart' },
  GFX: { quickstart: 'getting-started/gfx' },
}

const config = `section('Get Started', 'getting-started', [['Terminal', 'quickstart'], ['GFX', 'gfx']]),
section('GFX', 'gfx', [['Elements', 'elements']]),
{ label: 'DevTools', slug: 'tooling/devtools' },`

function fixture(files, run) {
  const root = mkdtempSync(join(tmpdir(), 'kite-docs-check-'))
  const all = {
    'website/src/content.config.ts': "const g = `${guides}{getting-started,gfx,tooling}/*.md`",
    'website/astro.config.mjs': config,
    'docs/getting-started/quickstart.md': '---\ntitle: Terminal\nplatforms: [Terminal]\n---\n\nHello.\n',
    'docs/getting-started/gfx.md': '---\ntitle: GFX\nplatforms: [GFX]\n---\n\nHello.\n',
    'docs/gfx/elements.md': '---\ntitle: Elements\nplatforms: [GFX]\n---\n\nHello.\n',
    'docs/tooling/devtools.md': '---\ntitle: DevTools\n---\n\nHello.\n',
    ...files,
  }
  try {
    for (const [path, content] of Object.entries(all)) {
      if (content === null) continue
      const full = join(root, path)
      mkdirSync(dirname(full), { recursive: true })
      writeFileSync(full, content)
    }
    return run(root)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

const check = (root, extra = {}) =>
  checkDocs({ root, platforms, platformRoles, platformPages, baseline: [], ...extra })

const rules = problems => problems.map(p => p.rule)

test('a consistent tree has no problems', () => {
  fixture({}, root => assert.deepEqual(check(root), []))
})

test('tabs: accepts a well-formed block and ignores markup inside code fences', () => {
  const body = [
    '```md',
    '<kite-platforms>',
    '```',
    '',
    '<kite-platforms>',
    '',
    '<kite-platform label="Terminal"></kite-platform>',
    '',
    'one',
    '',
    '<kite-platform label="GFX"></kite-platform>',
    '',
    'two',
    '',
    '</kite-platforms>',
  ].join('\n')
  assert.deepEqual(checkTabs({ file: 'x.md', body }, platforms), [])
})

test('tabs: reports malformed blocks', () => {
  const marker = label => `<kite-platform label="${label}"></kite-platform>`
  const cases = [
    ['unclosed', `<kite-platforms>\n\n${marker('Terminal')}\n\n${marker('GFX')}\n`, /never closed/],
    ['single tab', `<kite-platforms>\n\n${marker('Terminal')}\n\n</kite-platforms>`, /at least two tabs/],
    ['unknown label', `<kite-platforms>\n\n${marker('Terminal')}\n\n${marker('Web')}\n\n</kite-platforms>`, /unknown platform "Web"/],
    ['duplicate label', `<kite-platforms>\n\n${marker('Terminal')}\n\n${marker('Terminal')}\n\n</kite-platforms>`, /duplicate tab "Terminal"/],
    ['marker outside', `${marker('Terminal')}\n`, /outside a <kite-platforms> block/],
    ['stray close', '</kite-platforms>\n', /without a matching/],
    ['content first', `<kite-platforms>\n\nintro\n\n${marker('Terminal')}\n\n${marker('GFX')}\n\n</kite-platforms>`, /content before the first tab marker/],
  ]
  for (const [name, body, pattern] of cases) {
    const problems = checkTabs({ file: 'x.md', body }, platforms)
    assert.ok(problems.some(p => pattern.test(p.message)), `${name}: ${JSON.stringify(problems)}`)
  }
})

test('frontmatter: flags unknown platforms and a missing section badge', () => {
  fixture(
    {
      'website/src/content.config.ts': "const g = `${guides}{getting-started,term,gfx,tooling}/*.md`",
      'website/astro.config.mjs': `${config}\nsection('Terminal', 'term', [['Elements', 'elements']]),`,
      'docs/term/elements.md': '---\ntitle: Elements\n---\n\nHello.\n',
      'docs/gfx/elements.md': '---\ntitle: Elements\n---\n\nHello.\n',
      'docs/tooling/devtools.md': '---\ntitle: DevTools\nplatforms: [Web]\n---\n\nHello.\n',
    },
    root => {
      const messages = check(root).map(p => p.message)
      assert.ok(messages.some(m => /must declare platforms: \[Terminal\]/.test(m)))
      assert.ok(messages.some(m => /must declare platforms: \[GFX\]/.test(m)))
      assert.ok(messages.some(m => /unknown platform "Web"/.test(m)))
    },
  )
})

test('manifest: flags a missing page and a page without the platform badge', () => {
  fixture({}, root => {
    const problems = check(root, {
      platformPages: {
        Terminal: { quickstart: 'getting-started/missing' },
        GFX: { quickstart: 'tooling/devtools' },
      },
    })
    const messages = problems.map(p => p.message)
    assert.ok(messages.some(m => /does not exist/.test(m)))
    assert.ok(messages.some(m => /does not declare platforms: \[GFX\]/.test(m)))
  })
  fixture({}, root => {
    const problems = check(root, { platformRoles: ['quickstart', 'testing'] })
    assert.ok(problems.some(p => /has no page for "testing"/.test(p.message)))
  })
})

test('sidebar: flags orphan pages and entries without pages', () => {
  fixture(
    {
      'docs/tooling/extra.md': '---\ntitle: Extra\n---\n\nHello.\n',
      'website/astro.config.mjs': `${config}\n{ label: 'Gone', slug: 'tooling/gone' },`,
    },
    root => {
      const messages = check(root).map(p => p.message)
      assert.ok(messages.some(m => /"tooling\/extra" is not in the sidebar/.test(m)))
      assert.ok(messages.some(m => /sidebar entry "tooling\/gone" has no page/.test(m)))
    },
  )
})

test('published: flags a guide directory missing from the loader pattern', () => {
  fixture({ 'docs/webview/intro.md': '---\ntitle: Intro\n---\n\nHello.\n' }, root => {
    assert.deepEqual(rules(check(root)), ['published'])
  })
})

test('shared pages: port code needs tabs, a badge, or a baseline entry', () => {
  const code = '```go\nterm.Button(term.ButtonProps{})\n```\n'
  const files = { 'docs/tooling/devtools.md': `---\ntitle: DevTools\n---\n\n${code}` }
  fixture(files, root => assert.deepEqual(rules(check(root)), ['shared-port-code']))
  fixture(files, root => assert.deepEqual(check(root, { baseline: ['docs/tooling/devtools.md'] }), []))
  fixture(
    { 'docs/tooling/devtools.md': `---\ntitle: DevTools\nplatforms: [Terminal]\n---\n\n${code}` },
    root => assert.deepEqual(check(root), []),
  )
  const tabbed = [
    '<kite-platforms>',
    '',
    '<kite-platform label="Terminal"></kite-platform>',
    '',
    code,
    '<kite-platform label="GFX"></kite-platform>',
    '',
    code.replace('term.', 'gfx.'),
    '',
    '</kite-platforms>',
  ].join('\n')
  fixture({ 'docs/tooling/devtools.md': `---\ntitle: DevTools\n---\n\n${tabbed}\n` }, root =>
    assert.deepEqual(check(root), []),
  )
})

test('shared pages: a stale baseline entry is reported', () => {
  fixture({}, root => {
    const problems = check(root, { baseline: ['docs/tooling/devtools.md'] })
    assert.deepEqual(rules(problems), ['shared-port-code'])
    assert.match(problems[0].message, /remove it from/)
  })
})

test('links: finds broken pages and anchors in a built site', () => {
  const site = mkdtempSync(join(tmpdir(), 'kite-docs-links-'))
  try {
    const page = (path, html) => {
      mkdirSync(join(site, 'dist', path), { recursive: true })
      writeFileSync(join(site, 'dist', path, 'index.html'), html)
    }
    page('', '<a href="/kite/a/#top">a</a><a href="/kite/missing/">m</a><a href="/kite/a/#nope">n</a><a href="/kite/favicon.svg">f</a><a href="https://example.com/">e</a>')
    page('a', '<h1 id="top">A</h1>')
    const problems = checkLinks({ siteRoot: site, base: '/kite/' })
    assert.deepEqual(
      problems.map(p => p.message).sort(),
      ['broken anchor /kite/a/#nope', 'broken link /kite/missing/'],
    )
  } finally {
    rmSync(site, { recursive: true, force: true })
  }
})

test('links: requires a built site', () => {
  const site = mkdtempSync(join(tmpdir(), 'kite-docs-links-'))
  try {
    assert.match(checkLinks({ siteRoot: site, base: '/kite/' })[0].message, /npm run build/)
  } finally {
    rmSync(site, { recursive: true, force: true })
  }
})

test('api-tabs: validates <kite-api-tabs> blocks', () => {
  const ok = [
    '<kite-api-tabs>',
    '',
    '<kite-api-tab label="Reactive"></kite-api-tab>',
    '',
    'one',
    '',
    '<kite-api-tab label="Imperative"></kite-api-tab>',
    '',
    'two',
    '',
    '</kite-api-tabs>',
  ].join('\n')
  assert.deepEqual(checkApiTabs({ file: 'x.md', body: ok }), [])

  const bad = '<kite-api-tabs>\n\n<kite-api-tab label="Reactive"></kite-api-tab>\n\n<kite-api-tab label="Other"></kite-api-tab>\n\n</kite-api-tabs>'
  const problems = checkApiTabs({ file: 'x.md', body: bad })
  assert.ok(problems.some(p => /unknown authoring style "Other"/.test(p.message)))
})

test('docsBase mirrors the Astro base setting', () => {
  assert.equal(docsBase({}), '/kite/')
  assert.equal(docsBase({ DOCS_BASE: '' }), '/')
  assert.equal(docsBase({ DOCS_BASE: '/docs' }), '/docs/')
})
