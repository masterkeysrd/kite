import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { setTimeout as wait } from 'node:timers/promises'
import { runInThisContext } from 'node:vm'

const assets = new URL('../public/', import.meta.url)
globalThis.document = { activeElement: null, title: '' }
globalThis.dispatchEvent = () => true
runInThisContext(await readFile(new URL('wasm_exec.js', assets), 'utf8'))

const go = new Go()
const binary = await readFile(new URL('term.wasm', assets))
const { instance } = await WebAssembly.instantiate(binary, go.importObject)
go.run(instance)

const padding = 14
const cellW = 8
const cellH = 19
const testedDemos = new Set()

function mountTerminal(name) {
  const meta = kiteDemos.meta(name)
  assert.ok(meta, `Missing metadata for demo "${name}"`)
  assert(meta.cols > 0 && meta.rows > 0, `Invalid metadata size for "${name}"`)
  testedDemos.add(name)

  const expectedCols = meta.cols
  const expectedRows = meta.rows
  const listeners = new Map()
  const grid = new Map()
  const backgrounds = new Map()
  let cols = expectedCols
  let rows = expectedRows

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
    ownerDocument: globalThis.document,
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
const animDemo = mountTerminal('doc-animation')
const elemsDemo = mountTerminal('doc-elements')
const stylingDemo = mountTerminal('doc-styling')
const gridDemo = mountTerminal('doc-layout-grid')
const tableDemo = mountTerminal('doc-layout-table')
const scrollDemo = mountTerminal('doc-layout-scroll')
const eventsDemo = mountTerminal('doc-events')
const boundaryDemo = mountTerminal('doc-kitex-error-boundary')
const useKeyDemo = mountTerminal('doc-kitex-usekey')
const docFormDemo = mountTerminal('doc-form')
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
    elemsDemo.contains('Select...') &&
    elemsDemo.contains('Email: off · daily · eu'),
  'doc-elements initial state mismatch',
)
await elemsDemo.press('Email notifications')
assert(elemsDemo.contains('[X]'), 'doc-elements label click did not check checkbox')
assert(
  elemsDemo.contains('Email: on · daily · eu'),
  'doc-elements checkbox did not update summary',
)
await elemsDemo.press('Weekly')
assert(elemsDemo.contains('(•) Weekly'), 'doc-elements radio selection failed')
assert(
  elemsDemo.contains('Email: on · weekly · eu'),
  'doc-elements radio did not update summary',
)
await elemsDemo.press('Select...')
assert(
  elemsDemo.contains('Europe') && elemsDemo.contains('North America'),
  'doc-elements open Select dropdown clipped options',
)
await elemsDemo.press('North America')
assert(elemsDemo.contains('North America'), 'doc-elements Select option choice failed')
assert(
  elemsDemo.contains('Email: on · weekly · na'),
  'doc-elements Select did not update summary',
)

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
assert(
  boundaryDemo.contains('Preview: Doc A') &&
    boundaryDemo.contains('Crash preview') &&
    boundaryDemo.contains('Errors caught: 0'),
  'doc-kitex-error-boundary initial state mismatch',
)
await boundaryDemo.press('Crash preview')
assert(
  boundaryDemo.contains('Crashed: cannot render Doc A') &&
    boundaryDemo.contains('Retry preview') &&
    boundaryDemo.contains('Errors caught: 1'),
  'doc-kitex-error-boundary fallback missing',
)
await boundaryDemo.press('Retry preview')
assert(
  boundaryDemo.contains('Preview: Doc A') && boundaryDemo.contains('Crash preview'),
  'doc-kitex-error-boundary reset failed',
)
await boundaryDemo.press('Crash preview')
assert(boundaryDemo.contains('Errors caught: 2'), 'doc-kitex-error-boundary second error not counted')
await boundaryDemo.press('Doc B')
assert(
  boundaryDemo.contains('Preview: Doc B') && boundaryDemo.contains('Crash preview'),
  'doc-kitex-error-boundary ResetKeys recovery failed',
)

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

async function verify(name, exercise) {
  const demo = mountTerminal(`doc-${name}`)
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

await verify('elements-login', async (d, expect) => {
  await d.press('Sign in')
  expect('Password', 'Enter password', 'Sign in', 'Enter a password')
  const visible = d.lines().map(line => line.trim()).filter(Boolean)
  assert.deepEqual(visible, ['Password', 'Enter password', 'Sign in', 'Enter a password'])
  assert.equal(d.background('Enter password'), '#1e293b')
  await d.press('Enter password')
  await d.type('abc')
  assert.equal(d.background('•••'), '#25354f')
  expect('•••', 'Ready to sign in')
  assert(!d.contains('abc'))
  await d.press('Sign in')
  expect('Signed in')
})
await verify('elements-label', async (d, expect) => {
  await d.press('Send release notes')
  expect('[X]')
  await d.press('Your name')
  await d.type('Ada')
  expect('Ada')
})
await verify('elements-dialog', async (d, expect) => {
  await d.press('About')
  expect('Release monitor', 'Close')
  await d.press('Close')
  expect('About')
  assert(!d.contains('Release monitor'))
})
await verify('elements-button', async (d, expect) => {
  expect('Deploy', 'Disable', 'Pressed 0 times')
  await d.press('Deploy')
  expect('Pressed 1 times')
  await d.press('Disable')
  expect('Enable')
  await d.press('Deploy')
  expect('Pressed 1 times')
  await d.press('Enable')
  expect('Disable')
})
await verify('elements-input', async (d, expect) => {
  expect('Branch name', '0 chars')
  await d.press('Branch name')
  await d.type('main')
  expect('main', '4 chars')
})
await verify('elements-textarea', async (d, expect) => {
  expect('Fix build', 'Add tests', 'Lines: 2')
})
await verify('elements-checkbox', async (d, expect) => {
  expect('[ ]', 'Email alerts', 'Notifications: Off')
  await d.press('Email alerts')
  expect('[X]', 'Notifications: On')
})
await verify('elements-radio', async (d, expect) => {
  expect('(•)', 'Daily', 'Weekly', 'Digest: daily')
  await d.press('Weekly')
  expect('Digest: weekly')
})
await verify('elements-select', async (d, expect) => {
  expect('Europe', 'Selected value: eu')
  await d.press('Europe')
  expect('North America')
  await d.press('North America')
  expect('Selected value: na')
})
await verify('elements-form', async (d, expect) => {
  expect('Username', 'Admin', 'Submit', 'Fill', 'Reset')
  await d.press('Fill')
  expect('ada', '[X]')
  await d.press('Submit')
  expect('user="ada" admin=true')
  await d.press('Reset')
  expect('Username', '[ ]', 'user="" admin=false')
})
await verify('elements-lists', async (d, expect) => {
  expect('Requirements', 'Go toolchain', 'Git', 'Release steps', '1.', 'Build the binary', '2.', 'Run the tests')
})
await verify('elements-table', async (d, expect) => {
  expect('Platform', 'Job', 'Linux', 'Build', 'Test', '2 jobs')
})
await verify('elements-overlay', async (d, expect) => {
  expect('Help')
  await d.press('Help')
  expect('Press Tab')
  await d.press('Help')
  assert(!d.contains('Press Tab'))
})
await verify('styling-when', async (d, expect) => {
  await d.press('Toggle failure')
  expect('Build failed')
  await d.press('Toggle failure')
  expect('Build passing')
})
await verify('styling-borders', (_, expect) => expect('Single', 'Rounded', 'Double', 'Empty'))
await verify('styling-scheme', async (d, expect) => {
  await d.press('Light')
  expect('Light panel')
  assert.equal(d.background('Light panel'), '#fafafa')
  await d.press('Dark')
  expect('Dark panel')
  assert.equal(d.background('Dark panel'), '#111a2e')
})
await verify('layout-flex', async (d, expect) => {
  expect('All changes saved', 'Publish')
  const col = d.column('Publish')
  await d.press('Switch axis')
  assert(d.column('Publish') < col)
  await d.press('Switch axis')
  assert.equal(d.column('Publish'), col)
  await d.press('Publish')
  expect('Published')
})
await verify('layout-list', async (d, expect) => {
  expect('Continuous integ…', '• Lint')
  await d.press('Next marker')
  expect('○ Lint')
  await d.press('Next marker')
  expect('1. Lint', '2. Test')
})
await verify('events-key', async (d, expect) => {
  await d.press('Search')
  await d.type('query')
  await d.pressKey('Enter')
  expect('query', 'Matched Enter')
  await d.pressKey('Escape')
  expect('Matched Esc')
  await d.press('Clear')
  expect('Search', 'Cleared')
})
await verify('events-focus', async (d, expect) => {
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
await verify('animation-color', async (d, expect) => {
  await d.press('Replay')
  expect('Deploying...')
  await wait(1250)
  expect('Deployment complete')
  assert.equal(d.background('Deployment complete'), '#14532d')
})
await verify('animation-grid', async (d) => {
  const narrow = d.column('Content')
  await d.press('Toggle')
  await wait(1050)
  assert.equal(d.column('Content'), narrow + 11)
  await d.press('Toggle')
  await wait(1050)
  assert.equal(d.column('Content'), narrow)
})
await verify('kitex-card', async (d, expect) => {
  const first = d.lines().findIndex(line => line.includes('Build'))
  await d.press('Reorder')
  expect('Build', 'Test', 'Ship')
  assert(d.lines()[first].includes('Ship'))
})
await verify('kitex-ref', async (d, expect) => {
  await d.press('Focus input')
  await d.type('Find')
  expect('Find')
})
await verify('kitex-state', async (d, expect) => {
  await d.press('Increment')
  expect('Count: 1')
  await d.press('Reset')
  expect('Count: 0')
})
await verify('kitex-context', async (d, expect) => {
  await d.press('Change theme')
  expect('Theme: Dark')
  await d.press('Change theme')
  expect('Theme: Light')
})
await verify('trail', async (d, expect) => {
  expect('$ kite release v2.4.0', 'LIVE', '0/4', 'lint')
  await d.press('Next step')
  expect('✓ lint', '1/4', 'build')
  await d.press('Log note')
  expect('[log] cache hit: go-build')
  await d.press('Next step')
  expect('✓ build', '2/4', 'test')
  await d.press('Next step')
  expect('✓ test', '3/4', 'ship')
  await d.press('Next step')
  expect('✓ ship', 'DONE', '4/4', 'Release complete (4/4)')
  await d.press('Reset')
  expect('LIVE', '0/4', 'lint')
  assert(!d.contains('✓ lint') && !d.contains('[log]'))
})
await verify('flight', async (d, expect) => {
  expect('Inbox', 'Build passed', 'Review requested')
  await d.press('Read message')
  expect('Message: Build passed')
  await d.press('← Back')
  expect('Inbox')
})
await verify('stage', async (d, expect) => {
  expect('Task actions', 'Save task', 'Label', 'Disabled', 'Priority')
  await d.press('Normal')
  await d.press('Save task')
  expect('Submitted: High')
  await d.press('Clear')
  await d.press('[ ]')
  await d.press('Save task')
  assert(!d.contains('Submitted:'))
})

// Curated examples compiled from examples/term/*/main.go
{
  const fl = mountTerminal('example-flight')
  try {
    await wait(100)
    assert(fl.contains('Home Screen'), 'example-flight Home Screen missing')
    await fl.press('View Details (ID: 42)')
    assert(fl.contains('Details Screen'), 'example-flight Details Screen missing')
    await fl.press('Go Back Home (Esc)')
    assert(fl.contains('Home Screen'), 'example-flight back navigation failed')
  } finally {
    fl.close()
  }
}

async function verifyExample(slug, expectedLabels, exercise) {
  const demoName = `example-${slug}`
  const d = mountTerminal(demoName)
  try {
    await wait(120)
    const rendered = d.lines()
    assert(
      rendered.some(line => line.trim().length > 0),
      `${demoName} rendered empty canvas`,
    )
    const expect = (...labels) => {
      for (const label of labels) {
        assert(d.contains(label), `${demoName} missing "${label}"\n${d.lines().join('\n')}`)
      }
    }
    expect(...expectedLabels)
    if (exercise) {
      await exercise(d, expect)
    }
  } finally {
    d.close()
  }
}

// Controls, Text & Canvas (3)
await verifyExample('widgets', ['Component gallery', '14 of 14 components', 'Span and Br'], async (d, expect) => {
  await d.press('Forms')
  expect('6 of 14 components')
  assert(!d.contains('Span and Br'), 'example-widgets Forms category kept a text card')
})
await verifyExample('text', ['Terminal Text & Unicode Showcase', 'KITE / TERM', 'Combining marks'])
await verifyExample('canvas', ['TRAFFIC', 'Move over a chart for coordinates'])

// Layout, Styling, Capabilities, Focus & Animation (5)
await verifyExample('layout', ['Layout Algorithms & Responsive Showcase', 'KITE / LAYOUT', '1: Flex', 'Distribution, Direction & Grow', 'Wrapping & Explicit Order'], async (d, expect) => {
  await d.press('2: Grid')
  expect('PRESET 1/3', 'Hero (col span 2)')
  await d.pressKey('n')
  expect('PRESET 2/3', '(2,2)')
  await d.pressKey('n')
  expect('PRESET 3/3', 'HEADER', 'FOOTER')

  await d.press('3: Table')
  expect('Table Border Collapse & Cell Spanning', 'Release')

  await d.press('4: List')
  expect('Virtual List Markers & Nested Lists', 'Dynamic List (3 items)', 'Nested Step A')

  await d.press('5: Scrollbars')
  expect('Overflow & Interactive Scrollbars', 'Two-Axis Scrolling with Corner Clearance')

  await d.press('6: Responsive')
  expect('WIDE (>= 80 cols)', 'Viewport: 100x42')
})
await verifyExample('styling', ['Kite Term Styling', 'RGBA Color Blending & Scrim Tints', 'RED BAND', 'AMBER BAND'], async (d, expect) => {
  await d.pressKey('+')
  expect('Alpha: 165/255 · Opacity: 0.65')
  await d.press('Cyan')
  expect('Bg RGBA(165)', 'Fg RGBA(165)')
  await d.pressKey('o')
  expect('Translucent Backdrop Overlay')
  await d.press('Close [o]')
  assert(!d.contains('Translucent Backdrop Overlay'), 'example-styling did not close backdrop overlay')

  await d.press('2: Overlays')
  expect(
    'Top-Layer Dialog & Anchored Overlays',
    'Anchor: Center | Placement: Bottom | Flip: true',
    'ANCHOR',
    'I am an Overlay',
  )
  await d.press('Right Edge')
  expect('Anchor: Right Edge')
  await d.press('Centered Dialog')
  expect('I am a Top-Layer Dialog!')
  await d.press('Close Overlay')
  assert(!d.contains('I am a Top-Layer Dialog!'), 'example-styling did not close dialog overlay')

  await d.press('3: Borders')
  expect('Border Styles, Custom Glyphs & Precedence', '+~~~~~~~~+', 'Top-Left (Double)', 'Log entry #01', 'ScrollY: 0')
  await d.press('Scroll Down')
  expect('ScrollY: 3', 'Log entry #04')

  await d.press('4: Pseudo')
  expect(':hover, :focus, :focus-visible & :active', ':focus-within Container', 'Disabled Action')
  await d.press('Hover / Focus / Press Me')
  expect('Presses: 1')
  await d.press('Toggle Disabled')
  expect('Enabled Action')

  await d.press('5: Themes')
  expect('Theme Context Provider', 'Theme: Midnight', 'Host ColorScheme Media Rules')
  await d.press('Ocean')
  expect('Theme: Ocean')
})
await verifyExample('capabilities', ['Terminal Protocol & Host Capabilities', 'Terminal Bell (BEL)', 'Native Progress Bar (OSC 9;4)', 'State: Hide | Progress: 40%'], async (d, expect) => {
  await d.press('Ring Terminal Bell')
  expect('Rings: 1')

  await d.press('Set 50%')
  expect('State: Normal | Progress: 50%')
  await d.press('Indeterminate')
  expect('State: Indeterminate | Progress: 50%')
  await d.press('Error')
  expect('State: Error | Progress: 50%')
  await d.press('Paused')
  expect('State: Paused | Progress: 50%')
  await d.press('Hide')
  expect('State: Hide | Progress: 50%')

  await d.press('2: Title & Viewport')
  expect('Window Title (OSC 2) & Viewport', 'Active Title: Kite Capabilities', 'Viewport: 100 x 42 cells', 'Kite Terminal Backend Capabilities')
  await d.press('Build Running')
  expect('Active Title: Build Running')

  await d.press('3: Input & Mouse')
  expect('Keyboard & Mouse Event Monitor', 'Target Clicks: 0')
  await d.pressKey('k', { ctrlKey: true })
  expect('Key: k', 'Mods: Ctrl')
  await d.press('Interactive Mouse Target')
  expect('Target Clicks: 1', 'Event: click')
})
await verifyExample('navigation', ['SIDEBAR MENU', 'LOG CONSOLE', 'Arrow keys', 'Last Key: None'])
await verifyExample('animation', ['KITE INTERACTIVE ANIMATION SHOWCASE', 'EaseInOutCubic', 'Run Animation (Forward)', 'Status: Idle (At Start)', 'Kite Engine'], async (d, expect) => {
  await d.press('2: Grid Tracks')
  expect('Grid Animation Interpolator Showcase', 'Item 1', 'Item 6', 'Animate Grid Tracks')
  const initialCol2 = d.column('Item 2')
  await d.press('Animate Grid Tracks')
  await wait(1150)
  assert(d.column('Item 2') > initialCol2, 'example-animation Grid Tracks did not expand first grid column')
  assert(d.contains('Animate Grid Tracks'), 'example-animation Grid Tracks button did not restore label')
})

// Kitex (2)
await verifyExample('kitex', ['Kitex Reactive Components Showcase', 'Kitex VDOM Reconciler Dashboard', 'Item A (Clicks: 0)'], async (d, expect) => {
  await d.press('Add Item')
  expect('Item D (Clicks: 0)')

  await d.press('2: Hooks')
  expect('Kitex Convenience Hooks Demo', 'Last key: None')

  await d.press('3: Context')
  expect('Kitex Context System Demo', 'Default Consumer - Outside Provider (Theme: light)')

  await d.press('4: Refs')
  expect('Kitex Ref & Hook Demonstration', "Ref Clicks (won't update UI directly): 0", 'Focus Input Field via Ref')

  await d.press('5: Effects')
  expect('Kitex Effect Hooks & Lifecycle Demo', 'Elapsed Time:', 'Total Messages Received: 0')

  await d.press('6: Reducer')
  expect('Kitex VDOM UseReducer Form Demo', 'Role: Developer')
  await d.press('SUBMIT')
  expect('Form Submitted Successfully!')
})
await verifyExample('autocomplete', ['Kitex Autocomplete Demo', 'Ctrl+Space opens autocomplete'])

// Ecosystem & Apps (remaining 4)
await verifyExample('form', ['Create Cyber Profile', 'Awaiting submission...'], async (d, expect) => {
  await d.press('Initialize Profile')
  expect("SUCCESS: Profile for 'neo' initialized.", 'Username: neo | Access: operator')
})
await verifyExample('kites', ['Kite Global State Manager Demo', 'Count A: 0', 'Count B: 0'], async (d, expect) => {
  await d.press('Increment A')
  expect('Count A: 1')
  await d.press('Increment B')
  expect('Count B: 1')
  await d.press('+10 B')
  expect('Count B: 11')
})
await verifyExample('wind', ['Kite Async Data Fetching Demo', 'Loading initial status...'], async (d, expect) => {
  await wait(1150)
  expect('Running (updated at')
  await d.press('Restart Pod')
  expect('Restarting Pod...')
  await wait(1950)
  expect('Running (updated at')
})
await verifyExample('stage', ['SCENES', 'Basic Counter', 'Current Count', 'Log Value'], async (d, expect) => {
  await d.press('Log Value')
  expect('Count is 0')
})

const registered = kiteDemos.list()
assert.equal(registered.length, 64, `Expected 64 registered demos, got ${registered.length}`)
for (const name of registered) {
  assert(testedDemos.has(name), `Demo "${name}" in kiteDemos.list() was never tested`)
}
assert.equal(testedDemos.size, registered.length)

console.log(`PASS: all ${registered.length} WASM demos verified and closed without leaked canvas listeners`)
process.exit(0)
