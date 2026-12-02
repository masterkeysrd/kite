const asset = (name: string) => `${import.meta.env.BASE_URL.replace(/\/$/, '')}/${name}`

export interface DemoHandle { unmount(): void }
interface Demos {
  ready: boolean
  mount(name: string, canvas: HTMLCanvasElement): DemoHandle | null
}
declare global {
  interface Window {
    kiteDemos?: Demos
    Go: new () => { importObject: WebAssembly.Imports; run(instance: WebAssembly.Instance): Promise<void> }
  }
}

let pending: Promise<Demos> | undefined

async function boot(): Promise<Demos> {
  if (!window.Go) {
    await new Promise<void>((resolve, reject) => {
      const script = document.createElement('script')
      script.src = asset('wasm_exec.js')
      script.onload = () => resolve()
      script.onerror = () => { script.remove(); reject(new Error('Could not load the Go runtime.')) }
      document.head.append(script)
    })
  }
  const go = new window.Go()
  const response = await fetch(asset('demos.wasm'))
  if (!response.ok) throw new Error(`Demo download failed (${response.status}).`)
  let result: WebAssembly.WebAssemblyInstantiatedSource
  try {
    result = await WebAssembly.instantiateStreaming(response.clone(), go.importObject)
  } catch {
    result = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject)
  }
  return new Promise((resolve, reject) => {
    const ready = () => resolve(window.kiteDemos!)
    window.addEventListener('kite-demos-ready', ready, { once: true })
    go.run(result.instance).then(() => reject(new Error('Go runtime exited.')), reject)
      .finally(() => window.removeEventListener('kite-demos-ready', ready))
  })
}

export function loadDemos(): Promise<Demos> {
  if (typeof window === 'undefined') return Promise.reject(new Error('Browser required.'))
  if (window.kiteDemos?.ready) return Promise.resolve(window.kiteDemos)
  return pending ??= boot().catch(error => { pending = undefined; throw error })
}
