import { execFileSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const root = fileURLToPath(new URL('../', import.meta.url))
const output = join(root, 'public')
const binaryPath = join(output, 'demos.wasm')
const goroot = execFileSync('go', ['env', 'GOROOT'], { cwd: root, encoding: 'utf8' }).trim()
const runtime = ['lib', 'misc'].map(dir => join(goroot, dir, 'wasm', 'wasm_exec.js')).find(existsSync)
if (!runtime) throw new Error(`No wasm_exec.js under ${goroot}`)

mkdirSync(output, { recursive: true })
execFileSync('go', ['run', './wasm/cmd/genexamples'], {
  cwd: root,
  stdio: 'inherit',
})
execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', binaryPath, './wasm'], {
  cwd: root,
  stdio: 'inherit',
  env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' },
})
copyFileSync(runtime, join(output, 'wasm_exec.js'))

const raw = readFileSync(binaryPath)
const gzipped = gzipSync(raw, { level: 9 })
const formatMB = bytes => `${(bytes / (1024 * 1024)).toFixed(2)} MB`
console.log(
  `demos.wasm: raw ${formatMB(raw.length)} (${raw.length} B), gzip ${formatMB(gzipped.length)} (${gzipped.length} B)`,
)
