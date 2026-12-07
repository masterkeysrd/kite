import gfxSizesJson from './gfx-sizes.generated.json'
import { loadDemos, type DemoHandle } from './wasmLoader'

const gfxSizes = gfxSizesJson as Record<string, { width: number; height: number }>

function upgradeDocSplit(split: HTMLElement) {
  if (split.hasAttribute('data-split-card')) return
  const codePane = split.querySelector<HTMLElement>('.doc-split-code')
  const previewPane = split.querySelector<HTMLElement>('.doc-split-preview')
  const demoEl = previewPane?.querySelector('kite-demo')
  if (!codePane || !previewPane || !demoEl) return

  const name = demoEl.getAttribute('name')?.trim() ?? ''
  const title = demoEl.getAttribute('title') || demoEl.getAttribute('file') || name || 'main.go'
  const hint = demoEl.getAttribute('hint') ?? ''
  const isTabs = split.dataset.layout === 'tabs'
  const isGfx = demoEl.getAttribute('port')?.trim() === 'gfx'

  split.setAttribute('data-split-card', '')

  const header = document.createElement('header')
  header.className = 'split-header'
  const badge = document.createElement('span')
  badge.className = isGfx ? 'split-status live' : 'split-status loading'
  badge.setAttribute('data-split-status', '')
  badge.textContent = isGfx ? 'WebGL2' : 'WASM'

  if (isTabs) {
    const headerLeft = document.createElement('div')
    headerLeft.className = 'split-header-left'

    const titleEl = document.createElement('span')
    titleEl.className = 'split-title'
    titleEl.textContent = title

    const tablist = document.createElement('div')
    tablist.className = 'split-tabs'
    tablist.setAttribute('role', 'tablist')
    tablist.setAttribute('aria-label', `${title} view`)

    const previewBtn = document.createElement('button')
    previewBtn.type = 'button'
    previewBtn.className = 'split-tab-btn is-active'
    previewBtn.setAttribute('role', 'tab')
    previewBtn.setAttribute('aria-selected', 'true')
    previewBtn.dataset.tab = 'preview'
    previewBtn.textContent = 'Preview'

    const codeBtn = document.createElement('button')
    codeBtn.type = 'button'
    codeBtn.className = 'split-tab-btn'
    codeBtn.setAttribute('role', 'tab')
    codeBtn.setAttribute('aria-selected', 'false')
    codeBtn.dataset.tab = 'code'
    codeBtn.textContent = 'Code'

    tablist.append(previewBtn, codeBtn)
    headerLeft.append(titleEl, tablist)
    header.append(headerLeft, badge)

    codePane.hidden = true
    previewPane.hidden = false
    codePane.setAttribute('role', 'tabpanel')
    previewPane.setAttribute('role', 'tabpanel')
    split.dataset.activeTab = 'preview'
  } else {
    const headerLeft = document.createElement('div')
    headerLeft.className = 'split-header-left'

    const titleEl = document.createElement('span')
    titleEl.className = 'split-title'
    titleEl.textContent = title

    headerLeft.append(titleEl)
    header.append(headerLeft, badge)
  }

  codePane.classList.add('split-code')
  previewPane.classList.add('split-preview')
  const body = document.createElement('div')
  body.className = 'split-body'
  body.append(codePane, previewPane)

  const footer = document.createElement('footer')
  footer.className = 'split-footer'
  footer.tabIndex = -1
  footer.setAttribute('data-split-footer', '')

  const footerLeft = document.createElement('div')
  footerLeft.className = 'split-footer-left'
  const toggle = document.createElement('button')
  toggle.type = 'button'
  toggle.className = 'split-toggle'
  toggle.hidden = true
  toggle.setAttribute('aria-expanded', 'false')
  toggle.setAttribute('data-split-toggle', '')
  const icon = document.createElement('span')
  icon.className = 'split-toggle-icon'
  icon.setAttribute('aria-hidden', 'true')
  icon.innerHTML = '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6l4 4 4-4" /></svg>'
  const label = document.createElement('span')
  label.className = 'split-toggle-label'
  label.textContent = 'Show more'
  toggle.append(icon, label)
  footerLeft.append(toggle)

  const hintEl = document.createElement('div')
  hintEl.className = 'split-hint'
  if (hint) {
    const hintSpan = document.createElement('span')
    hintSpan.textContent = `${hint} `
    hintEl.append(hintSpan)
  }
  const kbd = document.createElement('kbd')
  kbd.textContent = 'Esc'
  hintEl.append(kbd, ' to leave')

  footer.append(footerLeft, hintEl)
  split.replaceChildren(header, body, footer)
  split.dispatchEvent(new CustomEvent('kite-split-header-ready', { bubbles: true }))
}

function initSplitToggle(card: HTMLElement) {
  if (card.hasAttribute('data-split-init')) return
  const codePane = card.querySelector<HTMLElement>('.split-code')
  const previewPane = card.querySelector<HTMLElement>('.split-preview')
  const toggle = card.querySelector<HTMLButtonElement>('[data-split-toggle]')
  const icon = toggle?.querySelector<HTMLElement>('.split-toggle-icon')
  const label = toggle?.querySelector<HTMLElement>('.split-toggle-label')
  if (!codePane || !toggle || !icon || !label) return

  card.setAttribute('data-split-init', '')
  const isTabs = card.dataset.layout === 'tabs'

  const syncOverflow = () => {
    if (isTabs) {
      codePane.style.removeProperty('--split-code-max')
      if (codePane.hidden) {
        toggle.hidden = true
        return
      }
    } else if (previewPane && window.innerWidth > 860) {
      const previewHeight = Math.ceil(previewPane.getBoundingClientRect().height)
      codePane.style.setProperty('--split-code-max', `${Math.max(320, previewHeight)}px`)
    } else {
      codePane.style.removeProperty('--split-code-max')
    }
    if (card.classList.contains('is-expanded')) {
      toggle.hidden = false
      return
    }
    toggle.hidden = !(codePane.scrollHeight > codePane.clientHeight + 8)
  }

  if (isTabs) {
    const tablist = card.querySelector<HTMLElement>('.split-tabs')
    const tabButtons = Array.from(card.querySelectorAll<HTMLButtonElement>('.split-tab-btn[data-tab]'))
    const setActiveTab = (nextTab: 'preview' | 'code') => {
      const showCode = nextTab === 'code'
      codePane.hidden = !showCode
      if (previewPane) previewPane.hidden = showCode
      card.dataset.activeTab = nextTab
      for (const btn of tabButtons) {
        const active = btn.dataset.tab === nextTab
        btn.classList.toggle('is-active', active)
        btn.setAttribute('aria-selected', String(active))
      }
      syncOverflow()
    }

    for (const btn of tabButtons) {
      btn.addEventListener('click', () => {
        const tab = btn.dataset.tab === 'code' ? 'code' : 'preview'
        setActiveTab(tab)
      })
    }

    tablist?.addEventListener('keydown', event => {
      if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
      if (tabButtons.length < 2) return
      event.preventDefault()
      const idx = tabButtons.findIndex(btn => btn === document.activeElement)
      const current = idx === -1 ? 0 : idx
      const next = event.key === 'ArrowRight'
        ? (current + 1) % tabButtons.length
        : (current - 1 + tabButtons.length) % tabButtons.length
      const nextBtn = tabButtons[next]
      nextBtn.focus()
      setActiveTab(nextBtn.dataset.tab === 'code' ? 'code' : 'preview')
    })
  }

  toggle.addEventListener('click', () => {
    const expanded = card.classList.toggle('is-expanded')
    toggle.setAttribute('aria-expanded', String(expanded))
    label.textContent = expanded ? 'Show less' : 'Show more'
    if (!expanded) syncOverflow()
  })

  syncOverflow()
  if (typeof ResizeObserver !== 'undefined') {
    const ro = new ResizeObserver(syncOverflow)
    ro.observe(codePane)
    if (codePane.firstElementChild) ro.observe(codePane.firstElementChild)
    if (previewPane) ro.observe(previewPane)
  }
  document.addEventListener('kite-api-style-change', () => requestAnimationFrame(syncOverflow))
  document.fonts?.ready.then(syncOverflow)
}

if (typeof window !== 'undefined') {
  document.querySelectorAll<HTMLElement>('.doc-split').forEach(upgradeDocSplit)
  document.querySelectorAll<HTMLElement>('[data-split-card]').forEach(initSplitToggle)

  if (!customElements.get('kite-demo')) {
    customElements.define('kite-demo', class extends HTMLElement {
      private dispose?: () => void

      connectedCallback() {
        if (this.dispose) return
        const split = this.closest<HTMLElement>('.doc-split')
        if (split && !split.hasAttribute('data-split-card')) {
          upgradeDocSplit(split)
          initSplitToggle(split)
          if (this.dispose) return
        }

        const name = this.getAttribute('name')?.trim() ?? ''
        const title = this.getAttribute('title') ?? name
        const hint = this.getAttribute('hint') ?? ''
        const height = this.getAttribute('min-height')?.trim() || '0'
        const port = this.getAttribute('port')?.trim() ?? ''
        const embedded = Boolean(split)

        if (port === 'gfx') {
          const base = import.meta.env.BASE_URL.replace(/\/$/, '')
          const size = gfxSizes[name] ?? { width: 420, height: 240 }

          const stage = document.createElement('div')
          stage.className = 'kd-gfx-stage'
          const frame = document.createElement('iframe')
          frame.title = `${title} interactive preview`
          frame.dataset.gfxDemo = name
          frame.dataset.src = `${base}/gfx-${name}.html`
          stage.append(frame)

          if (embedded && split) {
            const container = document.createElement('div')
            container.className = 'kd-embedded kd-embedded--gfx'
            container.dataset.demo = name
            container.style.setProperty('--width', `${size.width}px`)
            container.style.setProperty('--height', `${size.height}px`)
            container.append(stage)
            this.replaceChildren(container)

            const badge = split.querySelector<HTMLElement>('[data-split-status]')
            if (badge) {
              badge.className = 'split-status live'
              badge.textContent = 'WebGL2'
            }
          } else {
            const figure = document.createElement('figure')
            figure.className = 'kd-window kd-window--gfx'
            figure.tabIndex = -1
            figure.dataset.demo = name
            figure.style.setProperty('--width', `${size.width}px`)
            figure.style.setProperty('--height', `${size.height}px`)

            const header = document.createElement('header')
            const lights = document.createElement('span')
            lights.className = 'kd-lights'
            lights.setAttribute('aria-hidden', 'true')
            lights.textContent = '● ● ●'
            const titleEl = document.createElement('span')
            titleEl.textContent = title
            const badge = document.createElement('b')
            badge.className = 'live'
            badge.textContent = 'WebGL2'
            header.append(lights, titleEl, badge)

            const caption = document.createElement('figcaption')
            caption.tabIndex = -1
            if (hint) caption.append(`${hint} `)
            const kbd = document.createElement('kbd')
            kbd.textContent = 'Esc'
            caption.append(kbd, ' to leave')

            figure.append(header, stage, caption)
            this.replaceChildren(figure)
          }

          const visibilityTargets = new Set<HTMLElement>()
          let cur: HTMLElement | null = this.parentElement
          while (cur) {
            if (cur.getAttribute('role') === 'tabpanel' || cur.classList.contains('split-preview')) {
              visibilityTargets.add(cur)
            }
            cur = cur.parentElement
          }
          const isHidden = () => Array.from(visibilityTargets).some(el => el.hasAttribute('hidden'))

          let intersection: IntersectionObserver | undefined
          let visibility: MutationObserver | undefined
          const load = () => {
            if (!isHidden() && !frame.hasAttribute('src')) {
              frame.src = frame.dataset.src!
              intersection?.unobserve(frame)
            }
          }
          if (typeof IntersectionObserver !== 'undefined') {
            intersection = new IntersectionObserver(entries => {
              if (entries.some(entry => entry.isIntersecting)) load()
            })
          }
          const sync = () => {
            if (isHidden()) {
              intersection?.unobserve(frame)
              frame.removeAttribute('src')
            } else if (intersection) {
              intersection.observe(frame)
            } else {
              load()
            }
          }
          if (visibilityTargets.size > 0 && typeof MutationObserver !== 'undefined') {
            visibility = new MutationObserver(sync)
            for (const target of visibilityTargets) {
              visibility.observe(target, { attributes: true, attributeFilter: ['hidden'] })
            }
          }
          sync()

          this.dispose = () => {
            intersection?.disconnect()
            visibility?.disconnect()
            frame.removeAttribute('src')
          }
          return
        }

        let badge: HTMLElement | null = null
        let focusTarget: HTMLElement | null = null
        if (embedded && split) {
          this.innerHTML = `<div class="kd-embedded"><div class="kd-stage"><canvas tabindex="0"></canvas><div role="status" class="kd-overlay loading">Starting terminal…</div></div></div>`
          this.querySelector<HTMLElement>('.kd-embedded')!.dataset.demo = name
          badge = split.querySelector<HTMLElement>('[data-split-status]')
          focusTarget = split.querySelector<HTMLElement>('[data-split-footer]')
        } else {
          this.innerHTML = `<figure class="kd-window"><header><span class="kd-lights" aria-hidden="true">● ● ●</span><span></span><b class="loading">WASM</b></header><div class="kd-stage"><canvas tabindex="0"></canvas><div role="status" class="kd-overlay loading">Starting terminal…</div></div><figcaption tabindex="-1"><kbd>Esc</kbd> to leave</figcaption></figure>`
          this.querySelector('figure')!.dataset.demo = name
          this.querySelector('header span:nth-child(2)')!.textContent = title
          badge = this.querySelector('b')!
          const caption = this.querySelector('figcaption')!
          caption.prepend(`${hint} `)
          focusTarget = caption
        }

        const host = this.querySelector<HTMLDivElement>('.kd-stage')!
        const canvas = this.querySelector('canvas')!
        const overlay = this.querySelector('.kd-overlay')!
        if (!embedded || height !== '0') {
          host.style.minHeight = /^\d*\.?\d+$/.test(height) ? `${height}px` : height
        }
        canvas.setAttribute('aria-label', `${title}. ${hint} Escape to leave.`)
        const controller = new AbortController()
        canvas.addEventListener('keydown', event => {
          if (event.key !== 'Escape') return
          event.preventDefault()
          if (name !== 'doc-events-key') event.stopImmediatePropagation()
          focusTarget?.focus()
        }, { capture: true, signal: controller.signal })

        let observer: IntersectionObserver | undefined
        let resize: ResizeObserver | undefined
        let handle: DemoHandle | null = null
        let started = false
        this.dispose = () => {
          controller.abort()
          observer?.disconnect()
          resize?.disconnect()
          handle?.unmount()
        }
        const mount = async () => {
          if (started || controller.signal.aborted) return
          started = true
          observer?.disconnect()
          try {
            if (!name) throw new Error('A demo name is required.')
            const demos = await loadDemos()
            if (controller.signal.aborted) return
            handle = demos.mount(name, canvas)
            if (!handle) throw new Error('Canvas preview unavailable.')
            const fit = () => {
              if (!canvas.offsetWidth || !host.clientWidth) return
              if (host.clientWidth >= canvas.offsetWidth) {
                canvas.style.transform = ''
                host.style.height = ''
                return
              }
              const scale = host.clientWidth / canvas.offsetWidth
              canvas.style.transform = `scale(${scale})`
              host.style.height = `${Math.ceil(canvas.offsetHeight * scale)}px`
            }
            fit()
            resize = new ResizeObserver(fit)
            resize.observe(host)
            resize.observe(canvas)
            if (badge) badge.className = embedded ? 'split-status live' : 'live'
            overlay.remove()
          } catch (error) {
            if (controller.signal.aborted) return
            if (badge) badge.className = embedded ? 'split-status error' : 'error'
            overlay.className = 'kd-overlay error'
            overlay.textContent = error instanceof Error ? error.message : 'Preview unavailable.'
          }
        }
        if (typeof IntersectionObserver === 'undefined') void mount()
        else {
          observer = new IntersectionObserver(entries => {
            if (entries.some(entry => entry.isIntersecting)) void mount()
          }, { rootMargin: '200px' })
          observer.observe(this)
        }
      }

      disconnectedCallback() {
        this.dispose?.()
        this.dispose = undefined
      }
    })
  }
}