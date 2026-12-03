import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { markdownToHtml, mdxToJs } from 'satteri'
import { kiteExamples, loadSnippets, resolveSnippet } from './snippets.mjs'

function withTempDir(fn) {
  const dir = mkdtempSync(join(tmpdir(), 'kite-snippets-'))
  try {
    return fn(dir)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

test('loadSnippets extracts and dedents single snippet and ignores _test.go files', () => {
  withTempDir(dir => {
    mkdirSync(join(dir, 'core'), { recursive: true })
    writeFileSync(
      join(dir, 'core', 'demo.go'),
      `package core

func outer() {
\t//snippet:start hello

\tif true {
\t\tprintln("hi")
\t}

\tprintln("bye")
\t//snippet:end
}
`,
    )
    writeFileSync(
      join(dir, 'core', 'demo_test.go'),
      `package core
//snippet:start should-be-ignored
func TestIgnored() {}
//snippet:end
`,
    )

    const snippets = loadSnippets(dir)
    assert.equal(snippets.size, 1)
    assert.equal(
      snippets.get('hello'),
      ['if true {', '\tprintln("hi")', '}', '', 'println("bye")'].join('\n'),
    )
    assert.equal(snippets.has('should-be-ignored'), false)
  })
})

test('loadSnippets handles nested and overlapping regions and strips marker lines', () => {
  withTempDir(dir => {
    writeFileSync(
      join(dir, 'nested.go'),
      `package main

//snippet:start outer
func demo() {
\t//snippet:start inner
\tx := 1
\t//snippet:start overlap
\ty := 2
\t//snippet:end inner
\tz := 3
\t//snippet:end overlap
}
//snippet:end outer
`,
    )

    const snippets = loadSnippets(dir)
    assert.equal(
      snippets.get('outer'),
      ['func demo() {', '\tx := 1', '\ty := 2', '\tz := 3', '}'].join('\n'),
    )
    assert.equal(snippets.get('inner'), ['x := 1', 'y := 2'].join('\n'))
    assert.equal(snippets.get('overlap'), ['y := 2', 'z := 3'].join('\n'))
    for (const body of snippets.values()) {
      assert.equal(body.includes('snippet:start'), false)
      assert.equal(body.includes('snippet:end'), false)
    }
  })
})

test('resolveSnippet joins comma-separated IDs and throws on unknown IDs', () => {
  const snippets = new Map([
    ['first', 'a := 1'],
    ['second', 'b := 2'],
  ])
  assert.equal(resolveSnippet(snippets, 'first, second'), 'a := 1\n\nb := 2')
  assert.throws(() => resolveSnippet(snippets, 'first, missing-id'), /missing-id/)
  assert.throws(() => resolveSnippet(snippets, ''), /non-empty/)
})

test('loadSnippets throws clear errors for duplicate, unclosed, and mismatched markers', () => {
  withTempDir(dir => {
    writeFileSync(
      join(dir, 'a.go'),
      `package main
//snippet:start dup
func a() {}
//snippet:end
`,
    )
    writeFileSync(
      join(dir, 'b.go'),
      `package main
//snippet:start dup
func b() {}
//snippet:end
`,
    )
    assert.throws(() => loadSnippets(dir), /Duplicate snippet ID "dup"/)
  })

  withTempDir(dir => {
    writeFileSync(
      join(dir, 'unclosed.go'),
      `package main
//snippet:start open
func a() {}
`,
    )
    assert.throws(() => loadSnippets(dir), /Unclosed \/\/snippet:start.*"open"/)
  })

  withTempDir(dir => {
    writeFileSync(
      join(dir, 'mismatch.go'),
      `package main
//snippet:start one
func a() {}
//snippet:end two
`,
    )
    assert.throws(() => loadSnippets(dir), /Mismatched \/\/snippet:end two/)
  })

  withTempDir(dir => {
    writeFileSync(
      join(dir, 'stray.go'),
      `package main
//snippet:end
`,
    )
    assert.throws(() => loadSnippets(dir), /Unexpected \/\/snippet:end/)
  })
})

test('kiteExamples transforms <kite-example> and <kite-snippet> in Markdown and MDX with attribute escaping', () => {
  withTempDir(dir => {
    writeFileSync(
      join(dir, 'sample.go'),
      `package main

//snippet:start part-a
func partA() { println("a") }
//snippet:end

//snippet:start part-b
func partB() { println("b") }
//snippet:end
`,
    )

    const plugin = kiteExamples({ demosDir: dir })
    assert.equal(plugin.name, 'kite-examples')

    const md = [
      '# Demo',
      '',
      '<kite-example name="demo-a" snippet="part-a, part-b" title="Title &amp; &quot;Quotes&quot;" file="main.go" hint="Press &lt;Tab&gt;" min-height="120"></kite-example>',
      '',
      '<kite-example name="part-a" />',
      '',
      '<kite-snippet name="part-b"></kite-snippet>',
      '',
      '<kite-snippet name="part-a" lang="txt" />',
    ].join('\n')

    const { html } = markdownToHtml(md, { mdastPlugins: [plugin] })
    assert.match(html, /<div class="doc-split">\n<div class="doc-split-code">/)
    assert.match(html, /<pre><code class="language-go">func partA\(\) \{ println\("a"\) \}\n\nfunc partB\(\) \{ println\("b"\) \}/)
    assert.match(
      html,
      /<kite-demo name="demo-a" title="Title &amp; &quot;Quotes&quot;" file="main\.go" hint="Press &lt;Tab&gt;" min-height="120"><\/kite-demo>/,
    )
    assert.match(html, /<kite-demo name="part-a"><\/kite-demo>/)
    assert.match(html, /<pre><code class="language-txt">func partA\(\) \{ println\("a"\) \}/)
    assert.equal(html.includes('<kite-example'), false)
    assert.equal(html.includes('<kite-snippet'), false)

    // MDX support for website/src/content/docs/
    const mdx = '<kite-example name="part-a" title="MDX & Demo" />\n\n<kite-snippet name="part-b" />\n'
    const { code } = mdxToJs(mdx, { mdastPlugins: [plugin] })
    assert.match(code, /"doc-split"/)
    assert.match(code, /"kite-demo"/)
    assert.match(code, /func partA/)
    assert.match(code, /func partB/)

    // Fresh reload when Go file changes
    writeFileSync(
      join(dir, 'sample.go'),
      `package main

//snippet:start part-a
func partA() { println("updated") }
//snippet:end

//snippet:start part-b
func partB() { println("b") }
//snippet:end
`,
    )
    const { html: refreshed } = markdownToHtml('<kite-snippet name="part-a" />', {
      mdastPlugins: [plugin],
    })
    assert.match(refreshed, /println\(&quot;updated&quot;\)|println\("updated"\)/)
  })
})

test('kiteExamples supports layout="tabs" while omitting tabs classes/attrs by default', () => {
  withTempDir(dir => {
    writeFileSync(
      join(dir, 'tabs.go'),
      `package main

//snippet:start wide-app
func wideApp() { println("wide") }
//snippet:end
`,
    )

    const plugin = kiteExamples({ demosDir: dir })

    const { html: defaultHtml } = markdownToHtml(
      '<kite-example name="wide-app" title="Wide App" />',
      { mdastPlugins: [plugin] },
    )
    assert.match(defaultHtml, /<div class="doc-split">\n<div class="doc-split-code">/)
    assert.equal(defaultHtml.includes('doc-split--tabs'), false)
    assert.equal(defaultHtml.includes('data-layout'), false)

    const { html: tabsHtml } = markdownToHtml(
      '<kite-example name="wide-app" title="Wide App" layout="tabs" />',
      { mdastPlugins: [plugin] },
    )
    assert.match(
      tabsHtml,
      /<div class="doc-split doc-split--tabs" data-layout="tabs">\n<div class="doc-split-code">/,
    )
    assert.match(tabsHtml, /<kite-demo name="wide-app" title="Wide App"><\/kite-demo>/)
    assert.equal(tabsHtml.includes(' layout="tabs"'), false)

    const { code: tabsMdx } = mdxToJs(
      '<kite-example name="wide-app" title="Wide App" layout="tabs" />\n',
      { mdastPlugins: [plugin] },
    )
    assert.match(tabsMdx, /"doc-split doc-split--tabs"/)
    assert.match(tabsMdx, /"data-layout":\s*"tabs"/)
  })
})

test('loadSnippets ignores normal comments with a space after //', () => {
  withTempDir(dir => {
    writeFileSync(
      join(dir, 'comments.go'),
      `package main

// snippet:start foo
//snippet:start real
// snippet:start inner
x := 1
// snippet:end
//snippet:end real
`,
    )

    const snippets = loadSnippets(dir)
    assert.equal(snippets.size, 1)
    assert.equal(snippets.has('foo'), false)
    assert.equal(snippets.has('inner'), false)
    assert.equal(
      snippets.get('real'),
      ['// snippet:start inner', 'x := 1', '// snippet:end'].join('\n'),
    )
  })
})
