interface TabGroupConfig {
  storageKey: string
  syncEvent: string
  markerTag: string
  ariaLabel: string
  idPrefix: string
}

function stored(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function remember(config: TabGroupConfig, label: string) {
  try {
    localStorage.setItem(config.storageKey, label)
  } catch {}
  document.dispatchEvent(new CustomEvent(config.syncEvent, { detail: label }))
}

let nextId = 0

function defineSyncedTabs(tagName: string, config: TabGroupConfig) {
  if (customElements.get(tagName)) return

  class SyncedTabs extends HTMLElement {
    private tabs: HTMLButtonElement[] = []
    private panels: HTMLElement[] = []
    private list?: HTMLElement
    private ready = false

    connectedCallback() {
      if (this.ready) {
        this.syncListSlot()
        return
      }
      const groups: { label: string; nodes: Element[] }[] = []
      for (const child of Array.from(this.children)) {
        const marker = child.matches(config.markerTag) ? child : child.querySelector(config.markerTag)
        if (marker) {
          groups.push({ label: marker.getAttribute('label')?.trim() || `Tab ${groups.length + 1}`, nodes: [] })
          child.remove()
        } else if (groups.length > 0) {
          groups[groups.length - 1].nodes.push(child)
        }
      }
      if (groups.length < 2) return
      this.ready = true

      const id = `${config.idPrefix}-${nextId++}`
      const list = document.createElement('div')
      list.className = 'platform-tablist'
      list.setAttribute('role', 'tablist')
      list.setAttribute('aria-label', config.ariaLabel)
      this.list = list
      this.syncListSlot()

      groups.forEach((group, index) => {
        const tab = document.createElement('button')
        tab.type = 'button'
        tab.className = 'platform-tab'
        tab.id = `${id}-tab-${index}`
        tab.setAttribute('role', 'tab')
        tab.setAttribute('aria-controls', `${id}-panel-${index}`)
        tab.textContent = group.label
        tab.addEventListener('click', () => remember(config, group.label))
        tab.addEventListener('keydown', event => {
          const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
          if (!step) return
          const next = (index + step + this.tabs.length) % this.tabs.length
          this.tabs[next].focus()
          remember(config, this.tabs[next].textContent ?? '')
          event.preventDefault()
        })
        list.append(tab)
        this.tabs.push(tab)

        const panel = document.createElement('div')
        panel.className = 'platform-panel'
        panel.id = `${id}-panel-${index}`
        panel.setAttribute('role', 'tabpanel')
        panel.setAttribute('aria-labelledby', tab.id)
        panel.append(...group.nodes)
        this.append(panel)
        this.panels.push(panel)
      })

      this.select(stored(config.storageKey) ?? groups[0].label)
      document.addEventListener(config.syncEvent, event => this.select((event as CustomEvent<string>).detail))
      document.addEventListener('kite-split-header-ready', () => this.syncListSlot())
    }

    private syncListSlot() {
      if (!this.list) return
      const headerLeft = this.closest('[data-split-card]')?.querySelector(':scope > .split-header .split-header-left')
      if (headerLeft) {
        if (this.list.parentElement !== headerLeft) {
          this.list.classList.add('platform-tablist--header')
          headerLeft.append(this.list)
        }
      } else if (this.list.parentElement !== this) {
        this.list.classList.remove('platform-tablist--header')
        this.prepend(this.list)
      }
    }

    private select(label: string) {
      const match = this.tabs.some(tab => tab.textContent === label)
      const active = match ? label : this.tabs[0]?.textContent
      this.tabs.forEach((tab, index) => {
        const on = tab.textContent === active
        tab.setAttribute('aria-selected', String(on))
        tab.tabIndex = on ? 0 : -1
        this.panels[index].hidden = !on
      })
    }
  }

  customElements.define(tagName, SyncedTabs)
}

defineSyncedTabs('kite-platforms', {
  storageKey: 'kite-platform',
  syncEvent: 'kite-platform-change',
  markerTag: 'kite-platform',
  ariaLabel: 'Platform',
  idPrefix: 'kite-platforms',
})

defineSyncedTabs('kite-api-tabs', {
  storageKey: 'kite-api-style',
  syncEvent: 'kite-api-style-change',
  markerTag: 'kite-api-tab',
  ariaLabel: 'Authoring style',
  idPrefix: 'kite-api-tabs',
})
