import { execFileSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const output = join(root, 'public')
const goroot = execFileSync('go', ['env', 'GOROOT'], { cwd: root, encoding: 'utf8' }).trim()
const runtime = ['lib', 'misc'].map(dir => join(goroot, dir, 'wasm', 'wasm_exec.js')).find(existsSync)
if (!runtime) throw new Error(`No wasm_exec.js under ${goroot}`)
mkdirSync(output, { recursive: true })
execFileSync('go', ['build', '-o', join(output, 'demos.wasm'), './wasm'], {
  cwd: root, stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' },
})
copyFileSync(runtime, join(output, 'wasm_exec.js'))
