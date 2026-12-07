import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative, resolve, sep } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import * as manifest from '../src/lib/platforms.ts'

const SITE_ROOT = fileURLToPath(new URL('..', import.meta.url))
const REPO_ROOT = resolve(SITE_ROOT, '..')
const NON_PAGE_DIRS = new Set(['adrs', 'tapes'])
const BLOCK_OPEN = '<kite-platforms>'
const BLOCK_CLOSE = '</kite-platforms>'
const MARKER = /^<kite-platform\s+label="([^"]+)"\s*><\/kite-platform>\s*$/
const API_BLOCK_OPEN = '<kite-api-tabs>'
const API_BLOCK_CLOSE = '</kite-api-tabs>'
const API_MARKER = /^<kite-api-tab\s+label="([^"]+)"\s*><\/kite-api-tab>\s*$/
const API_STYLES = ['Reactive', 'Imperative']
const PORT_IMPORT = /"github\.com\/masterkeysrd\/kite\/(?:term|gfx)(?:\/[^"]*)?"/
const PORT_CALL = /\b(?:term|gfx)\.[A-Z]/

function walk(dir, out = []) {
  if (!existsSync(dir)) return out
  for (const entry of readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) walk(path, out)
    else if (/\.mdx?$/.test(entry.name)) out.push(path)
  }
  return out
}

function slash(path) {
  return path.split(sep).join('/')
}

function parsePage(file, root, id) {
  const text = readFileSync(file, 'utf8').replace(/\r\n/g, '\n')
  const match = text.match(/^---\n([\s\S]*?)\n---\n/)
  const frontmatter = match ? match[1] : ''
  const listed = frontmatter.match(/^platforms:\s*\[(.*)\]\s*$/m)
  return {
    id,
    file: slash(relative(root, file)),
    platforms: listed ? listed[1].split(',').map(name => name.trim()).filter(Boolean) : null,
    body: match ? text.slice(match[0].length) : text,
  }
}

function pageId(path) {
  return slash(path).replace(/\.mdx?$/, '').replace(/(?:^|\/)index$/, '')
}

function loaderDirs(siteRoot) {
  const config = join(siteRoot, 'src', 'content.config.ts')
  const text = existsSync(config) ? readFileSync(config, 'utf8') : ''
  const braces = text.match(/\$\{guides\}\{([^}]*)\}\/\*\.md/)
  return new Set(braces ? braces[1].split(',').map(name => name.trim()) : [])
}

export function loadPages({ root = REPO_ROOT, siteRoot = join(root, 'website') } = {}) {
  const pages = []
  const unpublished = []
  const published = loaderDirs(siteRoot)
  const guides = join(root, 'docs')
  for (const file of walk(guides)) {
    const rel = slash(relative(guides, file))
    const [first] = rel.split('/')
    if (NON_PAGE_DIRS.has(first)) continue
    const nested = rel.startsWith('examples/') && rel.split('/').length === 3
    if (rel === 'architecture.md' || nested || (rel.includes('/') && published.has(first) && rel.split('/').length === 2)) {
      pages.push(parsePage(file, root, pageId(rel)))
    } else if (rel.includes('/') && !published.has(first)) {
      unpublished.push(slash(relative(root, file)))
    }
  }
  const interactive = join(siteRoot, 'src', 'content', 'docs')
  for (const file of walk(interactive)) {
    if (!file.endsWith('.mdx')) continue
    pages.push(parsePage(file, root, pageId(slash(relative(interactive, file)))))
  }
  return { pages, unpublished }
}

export function sidebarIds(siteRoot) {
  const config = join(siteRoot, 'astro.config.mjs')
  const text = existsSync(config) ? readFileSync(config, 'utf8') : ''
  const ids = new Set()
  for (const [, directory, items] of text.matchAll(/section\(\s*'[^']*',\s*'([^']*)',\s*\[([\s\S]*?)\]\s*\)/g)) {
    for (const [, slug] of items.matchAll(/\[\s*'[^']*',\s*'([^']*)'\s*\]/g)) {
      ids.add([directory, slug].filter(Boolean).join('/'))
    }
  }
  for (const [, slug] of text.matchAll(/slug:\s*'([^']*)'/g)) ids.add(slug)
  return ids
}

function outsideFences(body) {
  const lines = body.split('\n')
  const kept = []
  let fence = false
  for (const line of lines) {
    if (/^\s*```/.test(line)) {
      fence = !fence
      kept.push(null)
    } else {
      kept.push(fence ? null : line)
    }
  }
  return kept
}

function checkTabBlock(page, { open, close, marker, labels, rule, labelKind }) {
  const problems = []
  const fail = message => problems.push({ rule, file: page.file, message })
  let block = null
  outsideFences(page.body).forEach((line, index) => {
    if (line === null) return
    const trimmed = line.trim()
    const where = `line ${index + 1} of the body`
    if (trimmed === open) {
      if (block) fail(`${open} opened inside another block (${where})`)
      block = { labels: [], contentBeforeMarker: false, line: index + 1 }
    } else if (trimmed === close) {
      if (!block) {
        fail(`${close} without a matching ${open} (${where})`)
      } else {
        if (block.labels.length < 2) fail(`a ${open} block needs at least two tabs (block at ${block.line})`)
        block = null
      }
    } else if (marker.test(trimmed)) {
      const label = trimmed.match(marker)[1]
      if (!block) {
        fail(`tab marker "${label}" outside a ${open} block (${where})`)
      } else {
        if (!labels.includes(label)) fail(`unknown ${labelKind} "${label}" in tab marker (${where})`)
        if (block.labels.includes(label)) fail(`duplicate tab "${label}" in one block (${where})`)
        block.labels.push(label)
      }
    } else if (block && trimmed !== '' && block.labels.length === 0 && !block.contentBeforeMarker) {
      block.contentBeforeMarker = true
      fail(`content before the first tab marker in a block (${where})`)
    }
  })
  if (block) fail(`${open} at line ${block.line} is never closed`)
  return problems
}

export function checkTabs(page, platforms) {
  return checkTabBlock(page, {
    open: BLOCK_OPEN,
    close: BLOCK_CLOSE,
    marker: MARKER,
    labels: platforms,
    rule: 'tabs',
    labelKind: 'platform',
  })
}

export function checkApiTabs(page, apiStyles = API_STYLES) {
  return checkTabBlock(page, {
    open: API_BLOCK_OPEN,
    close: API_BLOCK_CLOSE,
    marker: API_MARKER,
    labels: apiStyles,
    rule: 'api-tabs',
    labelKind: 'authoring style',
  })
}

function hasPortCode(page) {
  const kept = page.body.replace(new RegExp(`${BLOCK_OPEN}[\\s\\S]*?${BLOCK_CLOSE}`, 'g'), '')
  for (const [, code] of kept.matchAll(/```go\n([\s\S]*?)```/g)) {
    if (PORT_IMPORT.test(code) || PORT_CALL.test(code)) return true
  }
  return false
}

export function checkDocs({
  root = REPO_ROOT,
  siteRoot = join(root, 'website'),
  platforms = manifest.platforms,
  platformRoles = manifest.platformRoles,
  platformPages = manifest.platformPages,
  baseline = null,
} = {}) {
  const problems = []
  const { pages, unpublished } = loadPages({ root, siteRoot })
  const byId = new Map(pages.map(page => [page.id, page]))

  for (const file of unpublished) {
    problems.push({
      rule: 'published',
      file,
      message: 'this guide directory is not in the loader pattern in website/src/content.config.ts, so the page is not published',
    })
  }

  for (const page of pages) {
    for (const name of page.platforms ?? []) {
      if (!platforms.includes(name)) {
        problems.push({ rule: 'platforms', file: page.file, message: `unknown platform "${name}" in frontmatter` })
      }
    }
    for (const name of platforms) {
      const dirs = name === 'Terminal' ? ['term', 'terminal'] : [name.toLowerCase()]
      const matched = dirs.find(dir => page.id.startsWith(`${dir}/`))
      if (matched && !(page.platforms ?? []).includes(name)) {
        problems.push({ rule: 'platforms', file: page.file, message: `pages in the ${matched} section must declare platforms: [${name}]` })
      }
    }
    problems.push(...checkTabs(page, platforms))
    problems.push(...checkApiTabs(page))
  }

  for (const name of platforms) {
    for (const role of platformRoles) {
      const id = platformPages[name]?.[role]
      if (!id) {
        problems.push({ rule: 'manifest', file: 'website/src/lib/platforms.ts', message: `${name} has no page for "${role}"` })
        continue
      }
      const page = byId.get(id)
      if (!page) {
        problems.push({ rule: 'manifest', file: 'website/src/lib/platforms.ts', message: `${name} "${role}" page "${id}" does not exist` })
      } else if (!(page.platforms ?? []).includes(name)) {
        problems.push({ rule: 'manifest', file: page.file, message: `listed as the ${name} "${role}" page but does not declare platforms: [${name}]` })
      }
    }
  }

  const sidebar = sidebarIds(siteRoot)
  for (const page of pages) {
    if (page.id !== '' && !sidebar.has(page.id)) {
      problems.push({ rule: 'sidebar', file: page.file, message: `"${page.id}" is not in the sidebar in website/astro.config.mjs` })
    }
  }
  for (const id of sidebar) {
    if (!byId.has(id)) {
      problems.push({ rule: 'sidebar', file: 'website/astro.config.mjs', message: `sidebar entry "${id}" has no page` })
    }
  }

  const known = new Set(
    baseline ?? readBaseline(siteRoot),
  )
  for (const page of pages) {
    if (page.platforms || page.id === '') continue
    const offends = hasPortCode(page)
    if (offends && !known.has(page.file)) {
      problems.push({
        rule: 'shared-port-code',
        file: page.file,
        message: 'a page without `platforms` shows term or gfx code outside <kite-platforms> tabs; add tabs for each port or declare platforms',
      })
    }
    if (!offends && known.has(page.file)) {
      problems.push({
        rule: 'shared-port-code',
        file: page.file,
        message: 'no longer shows port-specific code; remove it from website/scripts/docs-check-baseline.json',
      })
    }
  }
  return problems
}

function readBaseline(siteRoot) {
  const file = join(siteRoot, 'scripts', 'docs-check-baseline.json')
  if (!existsSync(file)) return []
  return JSON.parse(readFileSync(file, 'utf8')).sharedPortCode ?? []
}

export function docsBase(env = process.env) {
  const value = env.DOCS_BASE !== undefined ? env.DOCS_BASE || '/' : '/kite/'
  return value.endsWith('/') ? value : `${value}/`
}

export function checkLinks({ siteRoot = SITE_ROOT, base = docsBase() } = {}) {
  const dist = join(siteRoot, 'dist')
  if (!existsSync(dist)) {
    return [{ rule: 'links', file: 'website/dist', message: 'run `npm run build` before checking links' }]
  }
  const problems = []
  const idCache = new Map()
  const ids = path => {
    if (!idCache.has(path)) {
      idCache.set(path, existsSync(path) ? new Set([...readFileSync(path, 'utf8').matchAll(/\sid="([^"]+)"/g)].map(m => m[1])) : null)
    }
    return idCache.get(path)
  }
  for (const file of walkHtml(dist)) {
    const html = readFileSync(file, 'utf8')
    const from = slash(relative(siteRoot, file))
    if (/<p>&lt;(?:kite-example|kite-snippet)\b/.test(html)) {
      problems.push({
        rule: 'links',
        file: from,
        message: 'contains an unexpanded <kite-example> or <kite-snippet> tag rendered as literal text',
      })
    }
    for (const [, path, anchor] of html.matchAll(/href="([^"#?]*)(?:\?[^"#]*)?(?:#([^"]*))?"/g)) {
      if (!path.startsWith(base) || /\.[a-z0-9]+$/i.test(path.slice(path.lastIndexOf('/') + 1))) continue
      const target = join(dist, path.slice(base.length), path.endsWith('/') ? 'index.html' : '')
      const found = ids(target)
      if (!found) problems.push({ rule: 'links', file: from, message: `broken link ${path}` })
      else if (anchor && !found.has(anchor)) problems.push({ rule: 'links', file: from, message: `broken anchor ${path}#${anchor}` })
    }
  }
  return problems
}

function walkHtml(dir, out = []) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) walkHtml(path, out)
    else if (entry.name.endsWith('.html')) out.push(path)
  }
  return out
}

function report(problems) {
  for (const { rule, file, message } of problems) console.error(`${file}: [${rule}] ${message}`)
  console.error(`${problems.length} documentation problem${problems.length === 1 ? '' : 's'} found.`)
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const links = process.argv.includes('--links')
  const problems = links ? checkLinks() : checkDocs()
  if (problems.length > 0) {
    report(problems)
    process.exit(1)
  }
  console.log(links ? 'All internal links resolve.' : 'Documentation structure is consistent.')
}
