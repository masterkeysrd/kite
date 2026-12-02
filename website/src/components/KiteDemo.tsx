import { useEffect, useRef, useState } from 'preact/hooks'
import { loadDemos, type DemoHandle } from '../lib/wasmLoader'

type Props = { name: string; title?: string; hint?: string; minHeight?: number }

export default function KiteDemo({ name, title = name, hint = '', minHeight = 0 }: Props) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const stage = useRef<HTMLDivElement>(null)
  const caption = useRef<HTMLElement>(null)
  const [status, setStatus] = useState('loading')
  const [error, setError] = useState('')

  useEffect(() => {
    let disposed = false
    let handle: DemoHandle | null = null
    let observer: ResizeObserver | undefined
    setStatus('loading')
    setError('')
    loadDemos().then(demos => {
      if (disposed) return
      const el = canvas.current!
      const host = stage.current!
      handle = demos.mount(name, el)
      if (!handle) throw new Error('Canvas preview unavailable.')
      const fit = () => {
        const scale = Math.min(1, host.clientWidth / el.offsetWidth)
        el.style.transform = `scale(${scale})`
        host.style.height = `${el.offsetHeight * scale}px`
      }
      fit()
      observer = new ResizeObserver(fit)
      observer.observe(host)
      observer.observe(el)
      setStatus('live')
    }).catch(reason => {
      if (disposed) return
      setError(reason instanceof Error ? reason.message : 'Preview unavailable.')
      setStatus('error')
    })
    return () => {
      disposed = true
      observer?.disconnect()
      handle?.unmount()
    }
  }, [name])

  return (
    <figure class="kd-window" data-demo={name}>
      <header><span class="kd-lights" aria-hidden="true">● ● ●</span><span>{title}</span><b class={status}>WASM</b></header>
      <div class="kd-stage" ref={stage} style={{ minHeight }}>
        <canvas ref={canvas} tabIndex={0} aria-label={`${title}. ${hint} Escape to leave.`}
          onKeyDownCapture={event => {
            if (event.key !== 'Escape') return
            event.preventDefault()
            event.stopImmediatePropagation()
            caption.current?.focus()
          }} />
        {status !== 'live' && <div role="status" class={`kd-overlay ${status}`}>{error || 'Starting terminal…'}</div>}
      </div>
      <figcaption ref={caption} tabIndex={-1}>{hint} <kbd>Esc</kbd> to leave</figcaption>
    </figure>
  )
}
