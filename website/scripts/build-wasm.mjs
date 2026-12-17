import { execFileSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const root = fileURLToPath(new URL('../', import.meta.url))
const output = join(root, 'public')
const goroot = execFileSync('go', ['env', 'GOROOT'], { cwd: root, encoding: 'utf8' }).trim()
const runtime = ['lib', 'misc'].map(dir => join(goroot, dir, 'wasm', 'wasm_exec.js')).find(existsSync)
if (!runtime) throw new Error(`No wasm_exec.js under ${goroot}`)

mkdirSync(output, { recursive: true })
execFileSync('go', ['run', './wasm/cmd/genexamples'], {
  cwd: root,
  stdio: 'inherit',
})

const wasmEnv = { ...process.env, GOOS: 'js', GOARCH: 'wasm' }
const build = (target, out) => execFileSync('go', [
  'build', '-trimpath', '-ldflags=-s -w', '-o', out, target,
], { cwd: root, stdio: 'inherit', env: wasmEnv })

const ports = [
  { port: 'term', dir: './wasm/term', binary: 'term.wasm' },
  { port: 'gfx', dir: './wasm/gfx', binary: 'gfx.wasm' },
]
for (const { dir, binary } of ports) build(dir, join(output, binary))

const gfx = ports.find(({ port }) => port === 'gfx')
const registered = new Map(
  JSON.parse(execFileSync('go', ['run', gfx.dir, '-list'], { cwd: root, encoding: 'utf8' }))
    .map(entry => [entry.name, entry]),
)
const editorial = file => JSON.parse(readFileSync(join(root, 'src/lib', file), 'utf8'))
const demos = [
  ...editorial('gfx-lessons.json').map(entry => ({ ...entry, name: entry.id })),
  ...editorial('gfx-examples.json').map(entry => ({ ...entry, name: `example-${entry.id}` })),
]

for (const { id, name } of demos) {
  if (!registered.has(name)) {
    throw new Error(`The GFX copy for "${id}" has no registered demo named "${name}".`)
  }
}
const described = new Set(demos.map(({ name }) => name))
for (const name of registered.keys()) {
  if (described.has(name)) continue
  if (name.startsWith('doc-') || name.startsWith('learn-')) {
    demos.push({ id: name, name, title: name, intro: name })
    described.add(name)
    continue
  }
  throw new Error(`GFX demo "${name}" is registered but has no entry in gfx-lessons.json or gfx-examples.json.`)
}

const template = readFileSync(join(root, 'scripts/gfx-demo.html'), 'utf8')
const sizes = {}
for (const demo of demos) {
  const { width, height, second } = registered.get(demo.name)
  sizes[demo.id] = { width: second ? 2 * width : width, height }
  execFileSync('go', ['run', gfx.dir, '-demo', demo.name, '-out', join(output, `${demo.id}-preview.svg`)], {
    cwd: root,
    stdio: 'inherit',
  })
  const values = { ...demo, width, height, binary: gfx.binary, demo: demo.name }
  const page = template.replace(/{{#second}}([\s\S]*?){{\/second}}/, second ? '$1' : '')
  const html = page.replace(/{{(id|title|intro|width|height|binary|demo)}}/g, (_, key) => {
    if (values[key] === undefined) throw new Error(`gfx-demo.html placeholder "${key}" has no value for "${demo.id}".`)
    return String(values[key])
      .replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;')
  })
  writeFileSync(join(output, `gfx-${demo.id}.html`), html)
}
writeFileSync(join(root, 'src/lib/gfx-sizes.generated.json'), `${JSON.stringify(sizes, null, 2)}\n`)
copyFileSync(runtime, join(output, 'wasm_exec.js'))

const formatMB = bytes => `${(bytes / (1024 * 1024)).toFixed(2)} MB`
for (const { binary } of ports) {
  const raw = readFileSync(join(output, binary))
  const gzipped = gzipSync(raw, { level: 9 })
  console.log(
    `${binary}: raw ${formatMB(raw.length)} (${raw.length} B), gzip ${formatMB(gzipped.length)} (${gzipped.length} B)`,
  )
}
