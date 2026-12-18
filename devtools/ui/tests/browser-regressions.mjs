import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';

const asset = new URL('../../static/index.html', import.meta.url);
const binary = process.env.CHROME_BIN || (process.platform === 'darwin'
  ? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' : 'google-chrome');

function installFixtures() {
  const size = { Width: 80, Height: 24 };
  const payload = {
    dom: { name: 'root', rect: { Size: size }, children: [{ name: 'box', children: [
      { name: 'section', children: [{ name: 'span', id: 'message',
        raw: { Display: 'flex', Italic: true }, computed: { Display: 'flex', Italic: true } }] },
    ] }] },
    extensions: [{ id: 'kitex', title: 'Kitex', payload: [{ name: 'App', kind: 'component', uniqueId: 'app',
      children: [{ name: 'box', kind: 'host', uniqueId: 'box' }] }] }],
    fragments: { name: 'View', size, children: [{ name: 'Text', size }] },
  };
  const events = [
    ['Frame', 'B', 1000], ['Phase:Layout', 'B', 2000],
    ['Phase:Layout', 'E', 5000], ['Frame', 'E', 9000],
  ].map(([name, ph, ts]) => ({ name, ph, ts, tid: 1, pid: 1 }));
  window.WebSocket = class {
    static OPEN = 1;
    readyState = 1;
    constructor(url) {
      if (String(url) !== `ws://${location.host}/kdp`) throw Error(`Unexpected URL: ${url}`);
      queueMicrotask(() => this.onopen());
    }
    send(data) {
      const { id, method } = JSON.parse(data);
      const emit = msg => queueMicrotask(() => this.onmessage({ data: JSON.stringify(msg) }));
      if (method === 'Inspector.enable') {
        emit({ id, result: {} });
        emit({ method: 'Inspector.snapshot', params: payload });
      } else if (method === 'Tracing.start') {
        emit({ id, result: { status: 'started' } });
      } else if (method === 'Tracing.stop') {
        emit({ id, result: { trace: events } });
      } else throw Error(`Unexpected method: ${method}`);
    }
    close() { this.onclose(); }
  };
}

function connect(browser) {
  const pending = new Map();
  let sequence = 0;
  let buffer = '';
  browser.stdio[4].setEncoding('utf8').on('data', chunk => {
    buffer += chunk;
    let end;
    while ((end = buffer.indexOf('\0')) >= 0) {
      const message = JSON.parse(buffer.slice(0, end));
      buffer = buffer.slice(end + 1);
      pending.get(message.id)?.(message);
    }
  });
  return function send(method, params = {}, sessionId) {
    const id = ++sequence;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => { pending.delete(id); reject(Error(`Chrome timed out: ${method}`)); }, 8000);
      pending.set(id, message => {
        clearTimeout(timer);
        pending.delete(id);
        if (message.error) reject(Error(`${method}: ${message.error.message}`));
        else resolve(message.result);
      });
      browser.stdio[3].write(JSON.stringify({ id, method, params, sessionId }) + '\0');
    });
  };
}

async function checkTheme(send, theme) {
  const { targetId } = await send('Target.createTarget', { url: 'about:blank' });
  const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true });
  const page = (method, params) => send(method, params, sessionId);
  async function evaluate(expression) {
    const { result, exceptionDetails } = await page('Runtime.evaluate', { expression, returnByValue: true });
    if (exceptionDetails) throw Error(exceptionDetails.exception?.description || exceptionDetails.text);
    return result.value;
  }
  async function waitFor(expression) {
    const deadline = Date.now() + 5000;
    do {
      if (await evaluate(`Boolean(${expression})`)) return;
      await sleep(25);
    } while (Date.now() < deadline);
    throw Error(`${theme}: timed out waiting for ${expression}`);
  }
  async function click(selector) {
    const element = `document.querySelector(${JSON.stringify(selector)})`;
    await waitFor(element);
    await evaluate(`${element}.click()`);
  }
  const failures = [];
  async function checkWidth(view) {
    const [width, viewport] = await evaluate('[document.documentElement.scrollWidth, innerWidth]');
    if (width > viewport) failures.push(`${theme} ${view}: document is ${width}px wide in a ${viewport}px viewport`);
  }
  try {
    await page('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
    await page('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: theme }] });
    await page('Page.enable');
    await page('Page.addScriptToEvaluateOnNewDocument', { source: `(${installFixtures})()` });
    await page('Page.navigate', { url: `http://127.0.0.1:${server.address().port}/` });
    await waitFor("document.querySelector('.node-header')");
    assert.ok(await evaluate(`matchMedia('(prefers-color-scheme: ${theme})').matches`));
    await checkWidth('DOM');
    for (const [selector, count] of [['.status-pill', 1], ['.topbar-tabs button', 4],
      ['.topbar-btn[title^="Toggle X-Ray"]', 1], ['.topbar-btn[title^="Pause"]', 1],
      ['.topbar-btn:not(.export-btn)', 2],
      ['.export-btn', 1], ['.tree-search-input', 1], ['.tree-ctrl-btn', 1]]) {
      const heights = await evaluate(`Array.from(document.querySelectorAll('${selector}'), e => e.getBoundingClientRect().height)`);
      assert.deepEqual(heights, Array(count).fill(28), `${theme}: ${selector} heights: ${heights}`);
    }
    const rows = "document.querySelectorAll('.tree-content .node-header').length";
    assert.equal(await evaluate(rows), 3);
    for (const [action, count] of [['Expand', 4], ['Collapse', 1], ['Expand', 4]]) {
      await click(`.tree-ctrl-btn[aria-label^="${action}"]`);
      await waitFor(`${rows} === ${count}`);
    }
    await evaluate(`Array.from(document.querySelectorAll('.node-header .badge-id'))
      .find(badge => badge.textContent === '#message').closest('button').click()`);
    for (const [panel, propSelector] of [['styles', '.css-prop'], ['computed', '.computed-prop-name']]) {
      if (panel === 'computed') {
        await evaluate(`Array.from(document.querySelectorAll('.tabs-header .tab')).find(tab => tab.textContent === 'Computed').click()`);
      }
      const input = `document.querySelector('.${panel}-tab-panel .styles-filter-input')`;
      const props = `Array.from(document.querySelectorAll('.${panel}-tab-panel ${propSelector}'), el => el.textContent).join(',')`;
      const empty = `document.querySelector('.${panel}-tab-panel .empty-msg')`;
      await waitFor(`${props} === 'display,italic'`);
      assert.equal(await evaluate(`${input}.getBoundingClientRect().height`), 28, `${theme}: ${panel} filter height`);
      await evaluate(`${input}.focus()`);
      for (const [query, expected] of [['ITALIC', 'italic'], ['flex', 'display'], ['italic: true', 'italic'], ['italic: flex', '']]) {
        await evaluate(`${input}.select()`);
        await page('Input.insertText', { text: query });
        await waitFor(`${props} === '${expected}'`);
      }
      await waitFor(`${empty}?.textContent.includes('italic: flex')`);
      const clear = "document.querySelector('.styles-filter-clear')";
      const point = await evaluate(`(() => { const r = ${clear}.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`);
      for (const type of ['mousePressed', 'mouseReleased']) {
        await page('Input.dispatchMouseEvent', { type, ...point, button: 'left', clickCount: 1 });
      }
      const recovered = `${props} === 'display,italic' && !${empty} && ${input}.value === '' && document.activeElement === ${input}`;
      await waitFor(recovered);
      await page('Input.insertText', { text: 'display' });
      await waitFor(`${props} === 'display'`);
      for (const type of ['keyDown', 'keyUp']) await page('Input.dispatchKeyEvent', { type, key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
      await waitFor(recovered);
    }
    await page('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 0, y: 0 });
    await evaluate(`Array.from(document.querySelectorAll('.tabs-header .tab')).find(tab => tab.textContent === 'Raw').click()`);
    await waitFor("document.querySelector('.pjson-actions button')");
    const [foreground, background] = await evaluate(`(() => {
      const probe = document.body.appendChild(document.createElement('span'));
      probe.style.cssText = 'color: var(--text-muted); background-color: var(--bg-main)';
      const style = getComputedStyle(probe);
      const colors = [style.color, style.backgroundColor];
      probe.remove();
      return colors;
    })()`);
    const actions = await evaluate(`Array.from(document.querySelectorAll('.pjson-actions button'), button => {
      const style = getComputedStyle(button);
      return [button.textContent.trim(), button.getBoundingClientRect().height, style.color, style.backgroundColor];
    })`);
    assert.deepEqual(actions, ['Expand All', 'Collapse All', 'Copy JSON'].map(label => [label, 28, foreground, background]), `${theme}: Raw JSON buttons`);
    for (const view of ['Kitex', 'Fragments', 'Profiler']) {
      await evaluate(`Array.from(document.querySelectorAll('nav button')).find(button => button.textContent.trim() === '${view}').click()`);
      if (view === 'Kitex') {
        await waitFor("document.querySelector('.rdt-comp-label')?.textContent === 'App'");
        const pressed = `document.querySelector('.rdt-seg-btn[aria-pressed="true"]')?.textContent`;
        const host = "document.querySelector('.rdt-host-label')?.textContent ?? null";
        assert.equal(await evaluate(pressed), 'Components');
        assert.equal(await evaluate(host), null);
        for (const label of ['All Nodes', 'Components']) {
          await click('.rdt-seg-btn[aria-pressed="false"]');
          await waitFor(`${pressed} === '${label}'`);
          assert.equal(await evaluate(host), label === 'All Nodes' ? '<box>' : null);
        }
      }
      if (view === 'Fragments') {
        await waitFor("document.querySelector('.fragment-node')");
        await checkWidth(view);
      }
    }
    await click('.btn-start');
    await click('.btn-stop');
    await click('.phase-layout');
    await waitFor("document.querySelector('.event-name-val')?.textContent === 'Phase:Layout'");
    for (const [selector, label] of [['.phase-layout[aria-pressed="true"]', 'pressed state'], ['.phase-layout.selected-span', 'visual selection']]) {
      if (!await evaluate(`Boolean(document.querySelector(${JSON.stringify(selector)}))`)) failures.push(`${theme} Profiler: selected layout span lacks ${label}`);
    }
    await checkWidth('Profiler');
    return failures;
  } finally {
    await send('Target.closeTarget', { targetId });
  }
}

const pluginURL = new URL('../../../kitex/kitexdt/plugin.js', import.meta.url);
const [html, plugin] = await Promise.all([asset, pluginURL].map(url => readFile(url)));
const server = createServer(({ url }, res) => {
  if (url === '/') res.writeHead(200, { 'Content-Type': 'text/html' }).end(html);
  else if (url === '/extensions/kitex/plugin.js') res.writeHead(200, { 'Content-Type': 'text/javascript' }).end(plugin);
  else res.writeHead(404).end();
});
const profile = await mkdtemp(join(tmpdir(), 'kite-browser-regression-'));
let chrome;
try {
  await once(server.listen(0, '127.0.0.1'), 'listening');
  chrome = spawn(binary, ['--headless', '--disable-gpu', '--disable-background-networking', '--no-first-run',
    '--remote-debugging-pipe', `--user-data-dir=${profile}`, 'about:blank'], { stdio: ['ignore', 'ignore', 'inherit', 'pipe', 'pipe'] });
  await once(chrome, 'spawn');
  const send = connect(chrome);
  const failures = [];
  for (const theme of ['light', 'dark']) failures.push(...await checkTheme(send, theme));
  assert.equal(failures.length, 0, failures.join('\n'));
  console.log('PASS: control heights, DOM and Kitex toggles, profiler selection and page width in both themes');
} finally {
  server.close();
  if (chrome?.pid && chrome.exitCode === null && chrome.signalCode === null) {
    const exited = once(chrome, 'exit');
    chrome.kill();
    await exited;
  }
  await rm(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
}
