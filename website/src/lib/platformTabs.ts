const STORAGE_KEY = 'kite-platform'
const SYNC_EVENT = 'kite-platform-change'

function stored(): string | null {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    return null
  }
}

function remember(label: string) {
  try {
    localStorage.setItem(STORAGE_KEY, label)
  } catch {}
  document.dispatchEvent(new CustomEvent(SYNC_EVENT, { detail: label }))
}

let nextId = 0

class KitePlatforms extends HTMLElement {
  private tabs: HTMLButtonElement[] = []
  private panels: HTMLElement[] = []
  private ready = false

  connectedCallback() {
    if (this.ready) return
    const groups: { label: string; nodes: Element[] }[] = []
    for (const child of Array.from(this.children)) {
      const marker = child.matches('kite-platform') ? child : child.querySelector('kite-platform')
      if (marker) {
        groups.push({ label: marker.getAttribute('label')?.trim() || `Tab ${groups.length + 1}`, nodes: [] })
        child.remove()
      } else if (groups.length > 0) {
        groups[groups.length - 1].nodes.push(child)
      }
    }
    if (groups.length < 2) return
    this.ready = true

    const id = `kite-platforms-${nextId++}`
    const list = document.createElement('div')
    list.className = 'platform-tablist'
    list.setAttribute('role', 'tablist')
    list.setAttribute('aria-label', 'Platform')
    this.append(list)

    groups.forEach((group, index) => {
      const tab = document.createElement('button')
      tab.type = 'button'
      tab.className = 'platform-tab'
      tab.id = `${id}-tab-${index}`
      tab.setAttribute('role', 'tab')
      tab.setAttribute('aria-controls', `${id}-panel-${index}`)
      tab.textContent = group.label
      tab.addEventListener('click', () => remember(group.label))
      tab.addEventListener('keydown', event => {
        const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
        if (!step) return
        const next = (index + step + this.tabs.length) % this.tabs.length
        this.tabs[next].focus()
        remember(this.tabs[next].textContent ?? '')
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

    this.select(stored() ?? groups[0].label)
    document.addEventListener(SYNC_EVENT, event => this.select((event as CustomEvent<string>).detail))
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

if (!customElements.get('kite-platforms')) customElements.define('kite-platforms', KitePlatforms)
