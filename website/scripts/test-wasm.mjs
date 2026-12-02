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

const defaultCols = 52
const defaultRows = 18
const padding = 14
const cellW = 8
const cellH = 19

function mountTerminal(name, expectedRows = defaultRows, expectedCols = defaultCols) {
  const listeners = new Map()
  const grid = new Map()
  const backgrounds = new Map()
  let cols = defaultCols
  let rows = defaultRows

  const context = new Proxy(
    {
      measureText: () => ({ width: cellW }),
      fillRect(x, y, w, h) {
        if (w >= cellW && h >= cellH - 1) {
          const startCol = Math.round((x - padding) / cellW)
          const row = Math.round((y - padding) / cellH)
          const span = Math.max(1, Math.round(w / cellW))
          for (let i = 0; i < span; i++) {
            const cell = `${startCol + i},${row}`
            grid.delete(cell)
            backgrounds.set(cell, this.fillStyle)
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
    width: 0,
    height: 0,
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
    addEventListener(key, fn) {
      assert(!listeners.has(key), `Duplicate ${key} listener on ${name}`)
      listeners.set(key, fn)
    },
    removeEventListener(key, fn) {
      assert.equal(listeners.get(key), fn)
      listeners.delete(key)
    },
  }

  const handle = kiteDemos.mount(name, canvas)
  assert.ok(handle, `Failed to mount demo "${name}"`)
  if (canvas.width > 0 && canvas.height > 0) {
    cols = Math.round((canvas.width - 2 * padding) / cellW)
    rows = Math.round((canvas.height - 2 * padding) / cellH)
  }
  assert.equal(cols, expectedCols, `Unexpected column width for ${name}`)
  assert.equal(rows, expectedRows, `Unexpected row height for ${name}`)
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
    background(text) {
      const current = lines()
      const y = current.findIndex(line => line.includes(text))
      assert.notEqual(y, -1, `Missing paint target ${text} in ${name}`)
      return backgrounds.get(`${current[y].indexOf(text)},${y}`)
    },
    coloredCells(color) {
      return [...backgrounds.values()].filter(value => value === color).length
    },
    async press(text, whilePressed) {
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
      whilePressed?.()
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
    async pressKey(key, mods = {}) {
      listeners.get('keydown')({
        ...baseEvent,
        ...mods,
        key,
        code: key.length === 1 ? `Key${key.toUpperCase()}` : key,
        repeat: false,
      })
      await wait(120)
    },
    async wheel(text, deltaY) {
      const current = lines()
      const y = current.findIndex(row => row.includes(text))
      assert.notEqual(y, -1, `Missing wheel target "${text}" in ${name}:\n${current.join('\n')}`)
      const x = current[y].indexOf(text) + 1
      const rect = canvas.getBoundingClientRect()
      const scale = rect.width / (2 * padding + cols * cellW)
      const clientX = rect.left + (padding + (x + 0.5) * cellW) * scale
      const clientY = rect.top + (padding + (y + 0.5) * cellH) * scale
      listeners.get('wheel')({ ...baseEvent, deltaX: 0, deltaY, clientX, clientY })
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
const form = mountTerminal('forms', 9)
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

const ui = mountTerminal('learn-ui', 11)
const interactive = mountTerminal('learn-interactive', 13)
const editor = mountTerminal('learn-form', 15)
const shared = mountTerminal('learn-state', 11)
const asyncList = mountTerminal('learn-async', 13)
const navigation = mountTerminal('learn-navigation', 13)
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
await editor.press('Urgent')
await editor.press('Add')
assert(editor.contains('Publish') && !editor.contains('Enter a task title first.'))
assert(editor.contains('New task title') && !editor.contains('[X]'), 'Saving should reset the draft controls')

assert(shared.contains('2 open · 1 done'))
await shared.press('Learn Kite')
assert(shared.contains('1 open · 2 done') && shared.contains('[x] Learn Kite'))

assert(asyncList.contains('Sync #1'))
await asyncList.press('Refresh')
assert(asyncList.contains('Syncing...'))
await wait(1200)
assert(asyncList.contains('Sync #2'))

await navigation.press('Learn Kite')
assert(navigation.contains('Detail Screen'))
await navigation.press('Toggle status')
assert(navigation.contains('Normal · Done'))
await navigation.press('← Back')
assert(navigation.contains('List · 1 open') && navigation.contains('[x] Learn Kite'))

for (const demo of [ui, interactive, editor, shared, asyncList, navigation]) demo.close()

// 11-20. Interactive doc demos
const animDemo = mountTerminal('doc-animation', 5)
const elemsDemo = mountTerminal('doc-elements', 13)
const stylingDemo = mountTerminal('doc-styling', 5)
const gridDemo = mountTerminal('doc-layout-grid', 4)
const tableDemo = mountTerminal('doc-layout-table', 10)
const scrollDemo = mountTerminal('doc-layout-scroll', 8)
const eventsDemo = mountTerminal('doc-events', 5)
const boundaryDemo = mountTerminal('doc-kitex-error-boundary', 3)
const useKeyDemo = mountTerminal('doc-kitex-usekey', 5)
const docFormDemo = mountTerminal('doc-form', 7)
await wait(400)

// 11. doc-animation
assert(animDemo.contains('Loading') && animDemo.contains('Replay'), 'doc-animation initial state mismatch')
await animDemo.press('Replay')
const startingWidth = animDemo.coloredCells('#0f766e')
await wait(300)
assert(animDemo.coloredCells('#0f766e') > startingWidth)
assert(animDemo.contains('Loading'), 'doc-animation Replay mid-tween failed')
await wait(1100)
assert.equal(animDemo.coloredCells('#0f766e'), 32)

// 12. doc-elements
assert(
  elemsDemo.contains('Email notifications') &&
    elemsDemo.contains('Daily') &&
    elemsDemo.contains('Weekly') &&
    elemsDemo.contains('Region:') &&
    elemsDemo.contains('Select...'),
  'doc-elements initial state mismatch',
)
await elemsDemo.press('Email notifications')
assert(elemsDemo.contains('[X]'), 'doc-elements label click did not check checkbox')
await elemsDemo.press('Weekly')
assert(elemsDemo.contains('(•) Weekly'), 'doc-elements radio selection failed')
await elemsDemo.press('Select...')
assert(
  elemsDemo.contains('Europe') && elemsDemo.contains('North America'),
  'doc-elements open Select dropdown clipped options',
)
await elemsDemo.press('North America')
assert(elemsDemo.contains('North America'), 'doc-elements Select option choice failed')

// 13. doc-styling
await stylingDemo.press('Save', () => assert.equal(stylingDemo.background('Save'), '#1e496e'))
assert.equal(stylingDemo.background('Save'), '#163a59')

// 14. doc-layout-grid
assert(
  gridDemo.contains('Job') &&
    gridDemo.contains('Details') &&
    gridDemo.contains('Status') &&
    gridDemo.contains('Build') &&
    gridDemo.contains('Waiting for a runner'),
  'doc-layout-grid content mismatch',
)

// 15. doc-layout-table
assert(
  tableDemo.contains('Queue') &&
    tableDemo.contains('Release') &&
    tableDemo.contains('Build') &&
    tableDemo.contains('Publish'),
  'doc-layout-table content mismatch',
)

// 16. doc-layout-scroll
assert(scrollDemo.contains('Queued') && !scrollDemo.contains('Done'), 'doc-layout-scroll initial state mismatch')
await scrollDemo.press('Next line')
assert(scrollDemo.contains('Building') && scrollDemo.contains('Testing'), 'doc-layout-scroll first Next line failed')
await scrollDemo.press('Next line')
assert(scrollDemo.contains('Done'), 'doc-layout-scroll second Next line did not reveal Done')
await scrollDemo.press('Back to top')
assert(scrollDemo.contains('Queued'), 'doc-layout-scroll Back to top did not return to Queued')

// 17. doc-events
await eventsDemo.press('Trace click')
assert(
  eventsDemo.contains('1. Capture') && !eventsDemo.contains('3. Bubble'),
  'doc-events should show 1. Capture first',
)
await wait(1100)
assert(
  eventsDemo.contains('1. Capture → 2. Target → 3. Bubble'),
  'doc-events trace mismatch',
)

// 18. doc-kitex-error-boundary
assert(boundaryDemo.contains('Crash preview'), 'doc-kitex-error-boundary initial state mismatch')
await boundaryDemo.press('Crash preview')
assert(boundaryDemo.contains('Retry preview'), 'doc-kitex-error-boundary fallback missing')
await boundaryDemo.press('Retry preview')
assert(boundaryDemo.contains('Crash preview'), 'doc-kitex-error-boundary reset failed')

// 19. doc-kitex-usekey
await useKeyDemo.press('Save')
await useKeyDemo.pressKey('Tab', { shiftKey: true })
await useKeyDemo.type('q')
assert(useKeyDemo.contains('q'), 'doc-kitex-usekey typing q in input failed')
await useKeyDemo.pressKey('s', { ctrlKey: true })
assert(useKeyDemo.contains('Saved: q'), 'doc-kitex-usekey Ctrl+S failed')
await useKeyDemo.press('Save')
await useKeyDemo.pressKey('q')
assert(useKeyDemo.contains('Quit'), 'doc-kitex-usekey q shortcut on button focus failed')

// 20. doc-form
assert(
  docFormDemo.contains('Review notes') &&
    docFormDemo.contains('Save') &&
    docFormDemo.contains('Discard edits'),
  'doc-form initial state mismatch',
)
await docFormDemo.press('Save')
assert(!docFormDemo.contains('Enter a title'), 'doc-form valid submit showed error')
await docFormDemo.press('Review notes')
await docFormDemo.pressKey('End')
for (let i = 0; i < 15; i++) {
  await docFormDemo.pressKey('Backspace')
}
await docFormDemo.press('Save')
assert(
  docFormDemo.contains('Enter a title') && docFormDemo.contains('Discard edits'),
  'doc-form validation error or Discard edits button clipped',
)
await docFormDemo.press('Discard edits')
assert(
  docFormDemo.contains('Review notes') && !docFormDemo.contains('Enter a title'),
  'doc-form reset did not restore initial draft',
)

for (const demo of [
  animDemo,
  elemsDemo,
  stylingDemo,
  gridDemo,
  tableDemo,
  scrollDemo,
  eventsDemo,
  boundaryDemo,
  useKeyDemo,
  docFormDemo,
]) {
  demo.close()
}

async function verify(name, cols, rows, exercise) {
  const demo = mountTerminal(`doc-${name}`, rows, cols)
  try {
    await wait(100)
    const expect = (...labels) => {
      for (const label of labels) assert(demo.contains(label), `${name}: missing ${label}\n${demo.lines().join('\n')}`)
    }
    await exercise(demo, expect)
  } finally {
    demo.close()
  }
}

await verify('elements-login', 28, 8, async (d, expect) => {
  await d.press('Sign in')
  expect('Password', 'Type password', 'Sign in', 'Ready')
  const visible = d.lines().map(line => line.trim()).filter(Boolean)
  assert.deepEqual(visible, ['Password', 'Type password', 'Sign in', 'Ready'])
  assert.equal(d.background('Type password'), '#1e293b')
  await d.press('Type password')
  await d.type('abc')
  assert.equal(d.background('•••'), '#25354f')
  expect('•••')
  assert(!d.contains('abc'))
  await d.press('Sign in')
  expect('Signed in')
})
await verify('elements-label', 28, 7, async (d, expect) => {
  await d.press('Send release notes')
  expect('[X]')
  await d.press('Your name')
  await d.type('Ada')
  expect('Ada')
})
await verify('elements-dialog', 28, 7, async (d, expect) => {
  await d.press('About')
  expect('Release monitor', 'Close')
  await d.press('Close')
  expect('About')
  assert(!d.contains('Release monitor'))
})
await verify('styling-when', 23, 5, async (d, expect) => {
  await d.press('Toggle failure')
  expect('Build failed')
  await d.press('Toggle failure')
  expect('Build passing')
})
await verify('styling-borders', 47, 5, (_, expect) => expect('Single', 'Rounded', 'Double', 'Empty'))
await verify('styling-scheme', 24, 5, async (d, expect) => {
  await d.press('Light')
  expect('Light panel')
  assert.equal(d.background('Light panel'), '#fafafa')
  await d.press('Dark')
  expect('Dark panel')
  assert.equal(d.background('Dark panel'), '#111a2e')
})
await verify('layout-flex', 38, 7, async (d, expect) => {
  expect('All changes saved', 'Publish')
  const col = d.column('Publish')
  await d.press('Switch axis')
  assert(d.column('Publish') < col)
  await d.press('Switch axis')
  assert.equal(d.column('Publish'), col)
  await d.press('Publish')
  expect('Published')
})
await verify('layout-list', 25, 8, async (d, expect) => {
  expect('Continuous integ…', '• Lint')
  await d.press('Next marker')
  expect('○ Lint')
  await d.press('Next marker')
  expect('1. Lint', '2. Test')
})
await verify('events-key', 28, 7, async (d, expect) => {
  await d.press('Search')
  await d.type('query')
  await d.pressKey('Enter')
  expect('query', 'Matched Enter')
  await d.pressKey('Escape')
  expect('Matched Esc')
  await d.press('Clear')
  expect('Search', 'Cleared')
})
await verify('events-focus', 26, 7, async (d, expect) => {
  await d.press('Open drawer')
  expect('Cancel', 'Confirm')
  await d.pressKey('Tab')
  await d.pressKey('Tab')
  await d.pressKey('Enter')
  expect('Confirmed')
  await d.pressKey('Tab')
  await d.pressKey('Enter')
  expect('Drawer closed')
  assert(!d.contains('Cancel'))
})
await verify('animation-color', 27, 5, async (d, expect) => {
  await d.press('Replay')
  expect('Deploying...')
  await wait(1250)
  expect('Deployment complete')
  assert.equal(d.background('Deployment complete'), '#0f766e')
})
await verify('animation-grid', 34, 5, async (d) => {
  const narrow = d.column('Content')
  await d.press('Toggle')
  await wait(1050)
  assert.equal(d.column('Content'), narrow + 11)
  await d.press('Toggle')
  await wait(1050)
  assert.equal(d.column('Content'), narrow)
})
await verify('kitex-card', 24, 11, async (d, expect) => {
  const first = d.lines().findIndex(line => line.includes('Build'))
  await d.press('Reorder')
  expect('Build', 'Test', 'Ship')
  assert(d.lines()[first].includes('Ship'))
})
await verify('kitex-ref', 28, 5, async (d, expect) => {
  await d.press('Focus input')
  await d.type('Find')
  expect('Find')
})
await verify('kitex-state', 28, 5, async (d, expect) => {
  await d.press('Increment')
  expect('Count: 1')
  await d.press('Reset')
  expect('Count: 0')
})
await verify('kitex-context', 24, 5, async (d, expect) => {
  await d.press('Change theme')
  expect('Theme: Dark')
  await d.press('Change theme')
  expect('Theme: Light')
})
await verify('trail', 30, 8, async (d, expect) => {
  for (const step of ['lint', 'build', 'test']) {
    expect(`Working on ${step}`)
    await d.press('Complete step')
    expect(`Done: ${step}`)
  }
  expect('Done: lint', 'Done: build', 'Done: test', 'All steps complete')
  await d.press('Reset')
  expect('Working on lint')
  assert(!d.contains('Done:'))
})
await verify('flight', 39, 7, async (d, expect) => {
  expect('Inbox', 'Build passed', 'Review requested')
  await d.press('Read message')
  expect('Message: Build passed')
  await d.press('← Back')
  expect('Inbox')
})
await verify('stage', 96, 40, async (d, expect) => {
  expect('Task actions', 'Save task', 'Label', 'Disabled', 'Priority')
  await d.press('Normal')
  await d.press('Save task')
  expect('Submitted: High')
  await d.press('Clear')
  await d.press('[ ]')
  await d.press('Save task')
  assert(!d.contains('Submitted:'))
})

console.log('PASS: all 39 WASM demos verified and closed without leaked canvas listeners')
process.exit(0)
