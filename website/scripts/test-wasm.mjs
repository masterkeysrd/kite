import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { setTimeout as wait } from 'node:timers/promises'
import { runInThisContext } from 'node:vm'

const assets = new URL('../public/', import.meta.url)
globalThis.document = { activeElement: null, title: '' }
globalThis.dispatchEvent = () => true
runInThisContext(await readFile(new URL('wasm_exec.js', assets), 'utf8'))

const go = new Go()
const binary = await readFile(new URL('demos.wasm', assets))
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
  expect('✓ Signed in')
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
  assert.equal(d.background('Deployment complete'), '#0f766e')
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
  const btn = mountTerminal('example-button')
  try {
    await wait(100)
    assert(btn.contains('Button Component Demonstration'), 'example-button title missing')
    assert(btn.contains('Clicks: 0'), 'example-button initial counter missing')
    assert(btn.contains('DANGER'), 'example-button DANGER button clipped')
    await btn.press('Click Me')
    assert(btn.contains('Clicks: 1'), 'example-button Click Me did not increment')
    await btn.press('DANGER')
    assert(btn.contains('Clicks: 0 (Reset!)'), 'example-button DANGER did not reset')
  } finally {
    btn.close()
  }
}
{
  const ga = mountTerminal('example-grid_animation')
  try {
    await wait(100)
    assert(ga.contains('Grid Animation Interpolator Showcase'), 'example-grid_animation title missing')
    assert(ga.contains('Item 1') && ga.contains('Item 6'), 'example-grid_animation grid items missing')
    assert(ga.contains('Animate Grid Tracks'), 'example-grid_animation button clipped')
    const initialCol2 = ga.column('Item 2')
    await ga.press('Animate Grid Tracks')
    await wait(1150)
    assert(ga.column('Item 2') > initialCol2, 'example-grid_animation did not expand first grid column')
    assert(ga.contains('Animate Grid Tracks'), 'example-grid_animation button did not restore label')
  } finally {
    ga.close()
  }
}
{
  const tbl = mountTerminal('example-table')
  try {
    await wait(100)
    for (const label of [
      'Well-formed Table',
      'Alice',
      'Total Users: 1 (Spanning)',
      'Malformed Table (Cells without Rows)',
      'Direct Cell 1',
      'Grouped Table (thead, tbody, tfoot)',
      'Body Row 2, C1',
      'Footer 1',
      'Footer 2',
    ]) {
      assert(tbl.contains(label), `example-table missing "${label}"\n${tbl.lines().join('\n')}`)
    }
  } finally {
    tbl.close()
  }
}
{
  const fl = mountTerminal('example-flight_demo')
  try {
    await wait(100)
    assert(fl.contains('Home Screen'), 'example-flight_demo Home Screen missing')
    await fl.press('View Details (ID: 42)')
    assert(fl.contains('Details Screen'), 'example-flight_demo Details Screen missing')
    await fl.press('Go Back Home (Esc)')
    assert(fl.contains('Home Screen'), 'example-flight_demo back navigation failed')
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

// Controls & Overlays (remaining 7)
await verifyExample('input', ['Sign In', 'Username value: (empty)'], async (d, expect) => {
  await d.press('Type username...')
  await d.type('ada')
  expect('Username value: ada')
})
await verifyExample('textarea', ['Kite Text Editor', 'Pos: (0, 0)'])
await verifyExample('checkbox_radio', ['Checkbox and Radio Components', 'Unchecked', 'None selected'])
await verifyExample('select', ['Select Component Demo', 'Selected: (none)'])
await verifyExample('dialog', ['Dialog Example'], async (d, expect) => {
  await d.pressKey('d')
  expect('Hello! I am a Dialog.')
  await d.pressKey('Escape')
  assert(!d.contains('Hello! I am a Dialog.'), 'example-dialog did not close on Escape')
})
await verifyExample('overlay', ['Overlay API Example'], async (d, expect) => {
  await d.pressKey('o')
  expect('I am an Overlay!')
  await d.pressKey('o')
  assert(!d.contains('I am an Overlay!'), 'example-overlay did not hide on o')
})
await verifyExample('overlay_tweaks', ['Overlay Tweaks Example', 'Placement: Bottom | Flip: true', 'I am an Overlay'], async (d, expect) => {
  await d.pressKey('1')
  expect('Placement: Top | Flip: true')
})

// Layout, Focus & Animation (remaining 7)
await verifyExample('flex', ['1. Inline Flex', '6. Flex Wrap', 'Long Item 6'])
await verifyExample('grid', ['1. Basic 2x2 Grid', '[1] Basic', 'Next >'], async (d, expect) => {
  await d.pressKey('n')
  expect('2. Spanning Grid')
  await d.press('[3] Auto')
  expect('3. Auto Placement')
  await d.press('Next >')
  expect('4. Mixed Tracks')
  await d.press('< Prev')
  expect('3. Auto Placement')
  await d.pressKey('6')
  expect('6. Holy Grail Layout')
})
await verifyExample('list', ['Kite List Components Demonstration', '• First item', '1. Initialize engine', 'Another parent item'])
await verifyExample('responsive', ['Responsive Styling & Hook Demo', 'WIDE SCREEN DETECTED (84 cells wide)'])
await verifyExample('opacity', ['Opacity & Color Blending Demonstration', 'Press [o] to toggle overlay', 'RED BAND'], async (d, expect) => {
  await d.pressKey('o')
  expect('Semi-Transparent Dialog')
})
await verifyExample('spatial_navigation', ['SIDEBAR MENU', 'LOG CONSOLE', 'Arrow keys', 'Last Key: None'])
await verifyExample('animation', ['KITE INTERACTIVE ANIMATION SHOWCASE', 'EaseInOutCubic', 'Run Animation (Forward)', 'Status: Idle (At Start)', 'Kite Engine'])

// Kitex (7)
await verifyExample('kitex_demo', ['Kitex VDOM Reconciler Dashboard', 'Item A (Clicks: 0)'], async (d, expect) => {
  await d.press('Add Item')
  expect('Item D (Clicks: 0)')
})
await verifyExample('kitex_hooks', ['Kitex Convenience Hooks Demo', 'Last key: None'])
await verifyExample('kitex_context_demo', ['Kitex Context System Demo', 'Default Consumer - Outside Provider (Theme: light)'])
await verifyExample('kitex_ref_demo', ['Kitex Ref & Hook Demonstration', "Ref Clicks (won't update UI directly): 0", 'Focus Input Field via Ref'])
await verifyExample('kitex_effects_demo', ['Kitex Effect Hooks & Lifecycle Demo', 'Elapsed Time:', 'Total Messages Received: 0'])
await verifyExample('kitex_autocomplete_demo', ['Kitex Autocomplete Demo', 'Ctrl+Space opens autocomplete'])
await verifyExample('reducer', ['Kitex VDOM UseReducer Form Demo', 'Role: Developer'], async (d, expect) => {
  await d.press('SUBMIT')
  expect('Form Submitted Successfully!')
})

// Ecosystem & Apps (remaining 5)
await verifyExample('form_demo', ['Create Cyber Profile', 'Awaiting submission...'], async (d, expect) => {
  await d.press('Initialize Profile')
  expect("SUCCESS: Profile for 'neo' initialized.", 'Username: neo | Access: operator')
})
await verifyExample('kites_demo', ['Kite Global State Manager Demo', 'Count A: 0', 'Count B: 0'], async (d, expect) => {
  await d.press('Increment A')
  expect('Count A: 1')
  await d.press('Increment B')
  expect('Count B: 1')
  await d.press('+10 B')
  expect('Count B: 11')
})
await verifyExample('wind_demo', ['Kite Async Data Fetching Demo', 'Loading initial status...'], async (d, expect) => {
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
await verifyExample('app1', ['Kite Layout Engine Test', 'Full LayoutNG engine'])

const registered = kiteDemos.list()
assert.equal(registered.length, 69, `Expected 69 registered demos, got ${registered.length}`)
for (const name of registered) {
  assert(testedDemos.has(name), `Demo "${name}" in kiteDemos.list() was never tested`)
}
assert.equal(testedDemos.size, registered.length)

console.log(`PASS: all ${registered.length} WASM demos verified and closed without leaked canvas listeners`)
process.exit(0)
