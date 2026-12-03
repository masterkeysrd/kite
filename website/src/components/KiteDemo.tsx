import type { JSX } from 'preact'
import { useEffect, useRef, useState } from 'preact/hooks'
import { loadDemos, type DemoHandle } from '../lib/wasmLoader'

type Props = { name: string; title?: string; hint?: string; minHeight?: number; embedded?: boolean }

export default function KiteDemo({ name, title = name, hint = '', minHeight = 0, embedded = false }: Props) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const stage = useRef<HTMLDivElement>(null)
  const caption = useRef<HTMLElement>(null)
  const [status, setStatus] = useState('loading')
  const [error, setError] = useState('')

  useEffect(() => {
    if (!embedded) return
    const badge = stage.current?.closest('.demo-split, .doc-split')?.querySelector('[data-split-status]')
    if (badge) badge.className = `split-status ${status}`
  }, [embedded, status])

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
        if (!el.offsetWidth || !host.clientWidth) return
        if (host.clientWidth >= el.offsetWidth) {
          el.style.transform = ''
          host.style.height = ''
          return
        }
        const scale = host.clientWidth / el.offsetWidth
        el.style.transform = `scale(${scale})`
        host.style.height = `${Math.ceil(el.offsetHeight * scale)}px`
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

  const onCanvasKeyDown = (event: JSX.TargetedKeyboardEvent<HTMLCanvasElement>) => {
    if (event.key !== 'Escape') return
    event.preventDefault()
    event.stopImmediatePropagation()
    if (embedded) {
      const footer = stage.current?.closest('.demo-split, .doc-split')?.querySelector<HTMLElement>('[data-split-footer]')
      footer?.focus()
    } else {
      caption.current?.focus()
    }
  }

  if (embedded) {
    return (
      <div class="kd-embedded" data-demo={name}>
        <div class="kd-stage" ref={stage} style={minHeight ? { minHeight } : undefined}>
          <canvas ref={canvas} tabIndex={0} aria-label={`${title}. ${hint} Escape to leave.`} onKeyDownCapture={onCanvasKeyDown} />
          {status !== 'live' && <div role="status" class={`kd-overlay ${status}`}>{error || 'Starting terminal…'}</div>}
        </div>
      </div>
    )
  }

  return (
    <figure class="kd-window" data-demo={name}>
      <header><span class="kd-lights" aria-hidden="true">● ● ●</span><span>{title}</span><b class={status}>WASM</b></header>
      <div class="kd-stage" ref={stage} style={{ minHeight }}>
        <canvas ref={canvas} tabIndex={0} aria-label={`${title}. ${hint} Escape to leave.`} onKeyDownCapture={onCanvasKeyDown} />
        {status !== 'live' && <div role="status" class={`kd-overlay ${status}`}>{error || 'Starting terminal…'}</div>}
      </div>
      <figcaption ref={caption} tabIndex={-1}>{hint} <kbd>Esc</kbd> to leave</figcaption>
    </figure>
  )
}
