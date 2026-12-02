import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { setTimeout as wait } from 'node:timers/promises'
import { runInThisContext } from 'node:vm'

const assets = new URL('../public/', import.meta.url)
globalThis.document = { activeElement: null }
globalThis.dispatchEvent = () => true
runInThisContext(await readFile(new URL('wasm_exec.js', assets), 'utf8'))

const go = new Go()
const binary = await readFile(new URL('demos.wasm', assets))
const { instance } = await WebAssembly.instantiate(binary, go.importObject)
go.run(instance)

const cols = 52
const rows = 18
const padding = 14
const cellW = 8
const cellH = 19

function mountTerminal(name) {
  const listeners = new Map()
  const grid = new Map()

  const toCell = (x, y) => `${Math.round((x - padding) / cellW)},${Math.round((y - padding) / cellH)}`

  const context = new Proxy(
    {
      measureText: () => ({ width: cellW }),
      fillRect(x, y, w, h) {
        if (w >= cellW && h >= cellH - 1) {
          const startCol = Math.round((x - padding) / cellW)
          const row = Math.round((y - padding) / cellH)
          const span = Math.max(1, Math.round(w / cellW))
          for (let i = 0; i < span; i++) {
            grid.delete(`${startCol + i},${row}`)
          }
        }
      },
      fillText(text, x, y) {
        const startCol = Math.round((x - padding) / cellW)
        const row = Math.round((y - cellH / 2 - padding) / cellH)
        let col = startCol
        for (const ch of text) {
          grid.set(`${col},${row}`, ch)
          col++
        }
      },
    },
    { get: (target, key) => target[key] ?? (() => {}) },
  )

  const canvas = {
    getContext: () => context,
    hasAttribute: () => true,
    style: {},
    getBoundingClientRect: () => ({
      left: 100,
      top: 200,
      width: (2 * padding + cols * cellW) * 0.85,
      height: (2 * padding + rows * cellH) * 0.85,
    }),
    focus() {
      document.activeElement = canvas
      if (listeners.has('focus')) {
        listeners.get('focus')({ preventDefault() {} })
      }
    },
    addEventListener: (key, fn) => listeners.set(key, fn),
    removeEventListener: key => listeners.delete(key),
  }

  const handle = kiteDemos.mount(name, canvas)
  const lines = () =>
    Array.from({ length: rows }, (_, y) =>
      Array.from({ length: cols }, (_, x) => grid.get(`${x},${y}`) || ' ').join(''),
    )

  const baseEvent = {
    metaKey: false,
    altKey: false,
    ctrlKey: false,
    shiftKey: false,
    preventDefault() {},
  }

  return {
    lines,
    contains: text => lines().some(line => line.includes(text)),
    column: text => lines().find(line => line.includes(text))?.indexOf(text) ?? -1,
    async press(text) {
      const current = lines()
      const y = current.findIndex(row => row.includes(text))
      assert.notEqual(y, -1, `Missing control "${text}" in ${name}:\n${current.join('\n')}`)
      const x = current[y].indexOf(text) + 1
      const rect = canvas.getBoundingClientRect()
      const scale = rect.width / (2 * padding + cols * cellW)
      const clientX = rect.left + (padding + (x + 0.5) * cellW) * scale
      const clientY = rect.top + (padding + (y + 0.5) * cellH) * scale

      listeners.get('mousemove')({ ...baseEvent, button: 0, buttons: 0, clientX, clientY })
      await wait(25)
      listeners.get('mousedown')({ ...baseEvent, button: 0, buttons: 1, clientX, clientY })
      await wait(25)
      listeners.get('mouseup')({ ...baseEvent, button: 0, buttons: 0, clientX, clientY })
      await wait(120)
    },
    async type(text) {
      for (const ch of text) {
        listeners.get('keydown')({
          ...baseEvent,
          key: ch,
          code: `Key${ch.toUpperCase()}`,
          repeat: false,
        })
      }
      await wait(120)
    },
    close() {
      handle.unmount()
      assert.equal(listeners.size, 0, `Leaked listeners on ${name}`)
    },
  }
}

const card = mountTerminal('components')
const grid = mountTerminal('layout')
const form = mountTerminal('forms')
const table = mountTerminal('table')
await wait(150)

// 1. Components demo: star + install buttons
await card.press('128')
assert(card.contains('129'), 'Star button did not increment to 129')
await card.press('Install')
assert(card.contains('Installed'), 'Install button did not toggle to Installed')

// 2. Forms demo: native submit button click (empty validation + valid submit)
await form.press('Join')
assert(form.contains('Please enter your name first.'), 'Empty form submit did not show validation error')
await form.press('Your name')
await form.type('Ada')
await form.press('Send release notes')
assert(form.contains('[X]'), 'Clicking the release notes label did not check the box')
await form.press('Join')
assert(form.contains('Welcome, Ada! Notes enabled.'), 'Valid form submit did not show welcome message')

// 3. Table demo: Healthy, Degraded, All filters (with THead)
assert(table.contains('SERVICE'), 'Table header missing')
await table.press('Healthy')
assert(table.contains('Gateway') && table.contains('Cache') && !table.contains('Worker'), 'Healthy filter failed')
await table.press('Degraded')
assert(!table.contains('Gateway') && table.contains('Worker') && !table.contains('Cache'), 'Degraded filter failed')
await table.press('All')
assert(table.contains('Gateway') && table.contains('Worker') && table.contains('Cache'), 'All filter failed')

// 4. Layout demo: animated CSS Grid track interpolation
const splitCol = grid.column('MEMORY')
await grid.press('Wide')
await wait(520)
assert(grid.column('MEMORY') > splitCol, 'Wide preset did not expand left grid track')

for (const demo of [card, grid, form, table]) {
  demo.close()
}

const ui = mountTerminal('learn-ui')
const interactive = mountTerminal('learn-interactive')
const editor = mountTerminal('learn-form')
const shared = mountTerminal('learn-state')
const asyncList = mountTerminal('learn-async')
const navigation = mountTerminal('learn-navigation')
await wait(500)

assert(ui.contains('TASK MANAGER') && ui.contains('Review notes'))
await interactive.press('Learn Kite')
assert(interactive.contains('[x] Learn Kite'))
await interactive.press('Done')
assert(interactive.contains('Review notes') && !interactive.contains('Ship the guide'))
await interactive.press('Open')
assert(interactive.contains('Ship the guide') && !interactive.contains('Review notes'))

await editor.press('Add')
assert(editor.contains('Enter a task title first.'))
await editor.press('New task title')
await editor.type('Publish')
await editor.press('[ ]')
await editor.press('Add')
assert(editor.contains('Publish') && !editor.contains('Enter a task title first.'))
assert(editor.contains('New task title') && !editor.contains('[X]'), 'Saving should reset the draft controls')

assert(shared.contains('2 open · 1 done'))
await shared.press('Learn Kite')
assert(shared.contains('1 open · 2 done') && shared.contains('[x] Learn Kite'))

assert(asyncList.contains('Sync #1'))
await asyncList.press('Refresh')
await wait(450)
assert(asyncList.contains('Sync #2'))

await navigation.press('Learn Kite')
assert(navigation.contains('Detail Screen'))
await navigation.press('Toggle status')
assert(navigation.contains('Normal · Done'))
await navigation.press('← Back')
assert(navigation.contains('List · 1 open') && navigation.contains('[x] Learn Kite'))

for (const demo of [ui, interactive, editor, shared, asyncList, navigation]) demo.close()
console.log('PASS: all 10 WASM demos verified with scaled clientX/clientY coordinates')
process.exit(0)
