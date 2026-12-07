import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const DEFAULT_DEMOS_DIR = fileURLToPath(new URL('../wasm/term', import.meta.url))
const DEFAULT_GFX_DEMOS_DIR = fileURLToPath(new URL('../wasm/gfx', import.meta.url))
const START_RE = /^\s*\/\/snippet:start(?:\s+(.*))?$/
const END_RE = /^\s*\/\/snippet:end(?:\s+(.*))?$/
const EXAMPLE_ATTRS = ['name', 'title', 'file', 'hint', 'min-height', 'port']

function toPath(dir) {
  if (dir instanceof URL) return fileURLToPath(dir)
  return resolve(dir)
}

function collectGoFiles(dir, out = []) {
  const entries = readdirSync(dir, { withFileTypes: true }).sort((a, b) =>
    a.name.localeCompare(b.name),
  )
  for (const entry of entries) {
    const fullPath = join(dir, entry.name)
    if (entry.isDirectory()) {
      collectGoFiles(fullPath, out)
    } else if (entry.isFile() && entry.name.endsWith('.go') && !entry.name.endsWith('_test.go')) {
      out.push(fullPath)
    }
  }
  return out
}

function dedentLines(lines) {
  let first = -1
  let last = -1
  for (let i = 0; i < lines.length; i++) {
    if (lines[i].trim().length > 0) {
      if (first === -1) first = i
      last = i
    }
  }
  if (first === -1) return ''

  const trimmed = lines.slice(first, last + 1)
  let commonPrefix = null
  for (const line of trimmed) {
    if (line.trim().length === 0) continue
    const indent = line.match(/^[ \t]*/)[0]
    if (commonPrefix === null) {
      commonPrefix = indent
    } else {
      let i = 0
      while (i < commonPrefix.length && i < indent.length && commonPrefix[i] === indent[i]) {
        i++
      }
      commonPrefix = commonPrefix.slice(0, i)
    }
  }

  const prefixLen = commonPrefix ? commonPrefix.length : 0
  return trimmed
    .map(line => (line.trim().length === 0 ? '' : line.slice(prefixLen)))
    .join('\n')
}

export function loadSnippets(demosDir = DEFAULT_DEMOS_DIR) {
  const rootDir = toPath(demosDir)
  const files = collectGoFiles(rootDir)
  const snippets = new Map()

  for (const filePath of files) {
    const content = readFileSync(filePath, 'utf8').replace(/\r\n/g, '\n')
    const lines = content.split('\n')
    const stack = []

    for (let i = 0; i < lines.length; i++) {
      const line = lines[i]
      const lineNo = i + 1

      const startMatch = line.match(START_RE)
      if (startMatch) {
        const id = (startMatch[1] ?? '').trim()
        if (!id || /\s/.test(id)) {
          throw new Error(`Invalid //snippet:start marker at ${filePath}:${lineNo}: expected a single snippet ID`)
        }
        if (snippets.has(id) || stack.some(entry => entry.id === id)) {
          throw new Error(`Duplicate snippet ID "${id}" at ${filePath}:${lineNo}`)
        }
        stack.push({ id, lines: [], startLine: lineNo })
        continue
      }

      const endMatch = line.match(END_RE)
      if (endMatch) {
        const endId = (endMatch[1] ?? '').trim()
        if (endId && /\s/.test(endId)) {
          throw new Error(`Invalid //snippet:end marker at ${filePath}:${lineNo}: unexpected whitespace in ID`)
        }
        if (stack.length === 0) {
          throw new Error(
            `Unexpected //snippet:end${endId ? ` ${endId}` : ''} at ${filePath}:${lineNo} with no open snippet:start`,
          )
        }

        let entry
        if (!endId) {
          entry = stack.pop()
        } else {
          const idx = stack.findLastIndex(item => item.id === endId)
          if (idx === -1) {
            throw new Error(
              `Mismatched //snippet:end ${endId} at ${filePath}:${lineNo}: no open snippet:start for "${endId}"`,
            )
          }
          ;[entry] = stack.splice(idx, 1)
        }

        snippets.set(entry.id, dedentLines(entry.lines))
        continue
      }

      for (const active of stack) {
        active.lines.push(line)
      }
    }

    if (stack.length > 0) {
      const unclosed = stack.map(entry => `"${entry.id}" (line ${entry.startLine})`).join(', ')
      throw new Error(`Unclosed //snippet:start in ${filePath}: ${unclosed}`)
    }
  }

  return snippets
}

export function resolveSnippet(snippets, spec) {
  if (typeof spec !== 'string' || spec.trim().length === 0) {
    throw new Error('Snippet specification must be a non-empty string')
  }

  const ids = spec.split(',').map(part => part.trim())
  if (ids.some(id => id.length === 0)) {
    throw new Error(`Invalid snippet specification "${spec}": contains an empty snippet ID`)
  }

  const missing = ids.filter(id => !snippets.has(id))
  if (missing.length > 0) {
    throw new Error(`Unknown snippet ID(s) ${missing.map(id => `"${id}"`).join(', ')} in "${spec}"`)
  }

  return ids.map(id => snippets.get(id)).join('\n\n')
}

function escapeHtmlAttr(value) {
  return String(value)
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

function decodeHtmlEntities(value) {
  return value.replace(/&(quot|#34|apos|#39|lt|gt|amp);/g, (_, entity) => {
    switch (entity) {
      case 'quot':
      case '#34':
        return '"'
      case 'apos':
      case '#39':
        return "'"
      case 'lt':
        return '<'
      case 'gt':
        return '>'
      case 'amp':
        return '&'
      default:
        return `&${entity};`
    }
  })
}

function parseTag(raw) {
  const text = raw.trim()
  const openMatch = text.match(/^<(kite-example|kite-snippet)(?=[\s/>])/)
  if (!openMatch) return null

  const tagName = openMatch[1]
  let pos = openMatch[0].length
  const attrs = {}

  while (pos < text.length) {
    while (pos < text.length && /\s/.test(text[pos])) pos++
    if (pos >= text.length) return null

    if (text.startsWith('/>', pos)) {
      return text.slice(pos + 2).trim() === '' ? { tagName, attrs } : null
    }
    if (text[pos] === '>') {
      const rest = text.slice(pos + 1).trim()
      return new RegExp(`^<\\/${tagName}\\s*>$`).test(rest) ? { tagName, attrs } : null
    }

    const nameMatch = text.slice(pos).match(/^[a-zA-Z_:][a-zA-Z0-9_.:-]*/)
    if (!nameMatch) return null
    const attrName = nameMatch[0]
    pos += attrName.length

    while (pos < text.length && /\s/.test(text[pos])) pos++
    if (text[pos] !== '=') {
      attrs[attrName] = ''
      continue
    }
    pos++
    while (pos < text.length && /\s/.test(text[pos])) pos++

    const quote = text[pos]
    if (quote === '"' || quote === "'") {
      pos++
      const end = text.indexOf(quote, pos)
      if (end === -1) return null
      attrs[attrName] = decodeHtmlEntities(text.slice(pos, end))
      pos = end + 1
    } else {
      const valMatch = text.slice(pos).match(/^[^\s"'=<>`]+/)
      if (!valMatch) return null
      attrs[attrName] = decodeHtmlEntities(valMatch[0])
      pos += valMatch[0].length
    }
  }

  return null
}

function extractParagraphTag(node) {
  if (node.type !== 'paragraph' || !Array.isArray(node.children)) return null
  if (node.children.length === 0) return null
  // CommonMark parses multi-line custom tags as a mix of text + html nodes inside a paragraph.
  if (!node.children.every(child => child.type === 'html' || child.type === 'text')) {
    return null
  }
  const combined = node.children.map(child => child.value).join('')
  return parseTag(combined)
}

function extractMdxAttrs(node) {
  const attrs = {}
  for (const attr of node.attributes ?? []) {
    if (attr.type === 'mdxJsxAttribute') {
      attrs[attr.name] = typeof attr.value === 'string' ? attr.value : ''
    }
  }
  return attrs
}

function buildReplacement(tagName, attrs, termSnippets, gfxSnippets, sourceFormat) {
  const snippets = attrs.port?.trim() === 'gfx' ? gfxSnippets : termSnippets
  if (tagName === 'kite-snippet') {
    const name = attrs.name?.trim()
    if (!name) {
      throw new Error('<kite-snippet> requires a non-empty "name" attribute')
    }
    const code = resolveSnippet(snippets, name)
    return [{ type: 'code', lang: attrs.lang?.trim() || 'go', value: code }]
  }

  const name = attrs.name?.trim()
  if (!name) {
    throw new Error('<kite-example> requires a non-empty "name" attribute')
  }
  const layout = attrs.layout?.trim() || 'split'
  if (layout !== 'split' && layout !== 'tabs') {
    throw new Error(`<kite-example> invalid layout "${layout}": expected "split" or "tabs"`)
  }
  const isTabs = layout === 'tabs'
  const reactiveSpec = attrs.reactive?.trim() || ''
  const imperativeSpec = attrs.imperative?.trim() || ''
  const hasReactive = reactiveSpec !== ''
  const hasImperative = imperativeSpec !== ''
  if (hasReactive !== hasImperative) {
    throw new Error('<kite-example> requires both "reactive" and "imperative" attributes when either is set')
  }
  const hasApiTabs = hasReactive && hasImperative
  if (hasApiTabs && attrs.snippet?.trim()) {
    throw new Error('<kite-example> cannot combine "snippet" with "reactive"/"imperative"')
  }

  let code = ''
  let reactiveCode = ''
  let imperativeCode = ''
  if (hasApiTabs) {
    reactiveCode = resolveSnippet(snippets, reactiveSpec)
    imperativeCode = resolveSnippet(snippets, imperativeSpec)
  } else {
    const spec = attrs.snippet?.trim() || name
    code = resolveSnippet(snippets, spec)
  }

  if (sourceFormat === 'mdx') {
    const demoAttributes = EXAMPLE_ATTRS.filter(key => attrs[key] !== undefined && attrs[key] !== '').map(
      key => ({
        type: 'mdxJsxAttribute',
        name: key,
        value: attrs[key],
      }),
    )
    const splitAttributes = [
      {
        type: 'mdxJsxAttribute',
        name: 'class',
        value: isTabs ? 'doc-split doc-split--tabs' : 'doc-split',
      },
      ...(isTabs ? [{ type: 'mdxJsxAttribute', name: 'data-layout', value: 'tabs' }] : []),
    ]
    const codeChildren = hasApiTabs
      ? [
          {
            type: 'mdxJsxFlowElement',
            name: 'kite-api-tabs',
            attributes: [],
            children: [
              {
                type: 'mdxJsxFlowElement',
                name: 'kite-api-tab',
                attributes: [{ type: 'mdxJsxAttribute', name: 'label', value: 'Reactive' }],
                children: [],
              },
              { type: 'code', lang: 'go', value: reactiveCode },
              {
                type: 'mdxJsxFlowElement',
                name: 'kite-api-tab',
                attributes: [{ type: 'mdxJsxAttribute', name: 'label', value: 'Imperative' }],
                children: [],
              },
              { type: 'code', lang: 'go', value: imperativeCode },
            ],
          },
        ]
      : [{ type: 'code', lang: 'go', value: code }]
    return [
      {
        type: 'mdxJsxFlowElement',
        name: 'div',
        attributes: splitAttributes,
        children: [
          {
            type: 'mdxJsxFlowElement',
            name: 'div',
            attributes: [{ type: 'mdxJsxAttribute', name: 'class', value: 'doc-split-code' }],
            children: codeChildren,
          },
          {
            type: 'mdxJsxFlowElement',
            name: 'div',
            attributes: [{ type: 'mdxJsxAttribute', name: 'class', value: 'doc-split-preview' }],
            children: [
              {
                type: 'mdxJsxFlowElement',
                name: 'kite-demo',
                attributes: demoAttributes,
                children: [],
              },
            ],
          },
        ],
      },
    ]
  }

  const demoAttrs = EXAMPLE_ATTRS.filter(key => attrs[key] !== undefined && attrs[key] !== '')
    .map(key => `${key}="${escapeHtmlAttr(attrs[key])}"`)
    .join(' ')

  const openTag = isTabs
    ? '<div class="doc-split doc-split--tabs" data-layout="tabs">\n<div class="doc-split-code">'
    : '<div class="doc-split">\n<div class="doc-split-code">'

  if (hasApiTabs) {
    return [
      { type: 'html', value: `${openTag}\n<kite-api-tabs>\n<kite-api-tab label="Reactive"></kite-api-tab>` },
      { type: 'code', lang: 'go', value: reactiveCode },
      { type: 'html', value: '<kite-api-tab label="Imperative"></kite-api-tab>' },
      { type: 'code', lang: 'go', value: imperativeCode },
      {
        type: 'html',
        value: `</kite-api-tabs>\n</div>\n<div class="doc-split-preview">\n<kite-demo ${demoAttrs}></kite-demo>\n</div>\n</div>`,
      },
    ]
  }

  return [
    { type: 'html', value: openTag },
    { type: 'code', lang: 'go', value: code },
    {
      type: 'html',
      value: `</div>\n<div class="doc-split-preview">\n<kite-demo ${demoAttrs}></kite-demo>\n</div>\n</div>`,
    },
  ]
}

export function kiteExamples({ demosDir = DEFAULT_DEMOS_DIR, gfxDemosDir = DEFAULT_GFX_DEMOS_DIR } = {}) {
  const resolvedDir = toPath(demosDir)
  const resolvedGfxDir = toPath(gfxDemosDir)

  return {
    name: 'kite-examples',
    before(root, ctx) {
      const termSnippets = loadSnippets(resolvedDir)
      let gfxSnippets = null
      const getGfxSnippets = () => {
        if (gfxSnippets === null) {
          gfxSnippets = existsSync(resolvedGfxDir) ? loadSnippets(resolvedGfxDir) : new Map()
        }
        return gfxSnippets
      }

      const replaceTag = (node, tagName, attrs) => {
        const gfx = attrs.port?.trim() === 'gfx' ? getGfxSnippets() : null
        ctx.replaceNode(
          node,
          buildReplacement(tagName, attrs, termSnippets, gfx, ctx.sourceFormat),
        )
      }

      function walk(node) {
        if (!node || !Array.isArray(node.children)) return
        for (const child of node.children) {
          if (child.type === 'html') {
            const parsed = parseTag(child.value)
            if (parsed) {
              replaceTag(child, parsed.tagName, parsed.attrs)
              continue
            }
          } else if (child.type === 'paragraph') {
            const parsed = extractParagraphTag(child)
            if (parsed) {
              replaceTag(child, parsed.tagName, parsed.attrs)
              continue
            }
          } else if (
            child.type === 'mdxJsxFlowElement' &&
            (child.name === 'kite-example' || child.name === 'kite-snippet')
          ) {
            replaceTag(child, child.name, extractMdxAttrs(child))
            continue
          }

          walk(child)
        }
      }

      walk(root)
    },
  }
}
