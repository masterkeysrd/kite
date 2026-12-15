import { useState, useEffect, useRef, useCallback, useMemo } from 'preact/hooks';
import { Tree } from './components/Tree';
import { FragmentTree } from './components/FragmentTree';
import { Details, FragmentDetails } from './components/Details';
import {
  findFragmentByIdInPayload,
  findNodeByIdInPayload,
  findNodeByKeyInPayload,
  nodeUniqueId,
  type ExtensionSnapshot,
} from './utils';
import {
  ensurePluginScriptLoaded,
  dispatchExtensionAction,
  getPlugin,
  subscribePlugins,
  preact,
  tags,
  hooks,
  ui,
  type MiniPluginContext,
  type MiniPluginDefinition,
} from './pluginHost';
import {
  ProfilerSidebar,
  ProfilerFlamechart,
  parseTraceSpans,
} from './components/Profiler';
import type { Span } from './components/Profiler';
import './app.css';

interface Payload {
  debugXRay?: boolean;
  hasOverlay?: boolean;
  hasHighlight?: boolean;
  hasGrid?: boolean;
  hasPseudo?: boolean;
  debugGrid?: number;
  pickerActive?: boolean;
  highlightedKey?: string;
  selectedKey?: string;
  selectionSeq?: number;
  dom: any;
  overlays?: any[];
  fragments?: any;
  overlayFragments?: any[];
  extensions?: ExtensionSnapshot[];
}

type ViewMode = 'dom' | 'fragments' | 'profiler' | `ext:${string}`;

interface MiniPluginHostProps {
  component?: (ctx: MiniPluginContext) => any;
  mountFn?: (container: HTMLElement, ctx: MiniPluginContext) => void | (() => void);
  ctx: MiniPluginContext;
  className?: string;
}

function MiniPluginHost({ component: Component, mountFn, ctx, className }: MiniPluginHostProps) {
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (Component || !mountFn) return;
    const el = containerRef.current;
    if (!el) return;
    const cleanup = mountFn(el, ctx);
    return () => {
      if (typeof cleanup === 'function') {
        cleanup();
      }
      el.innerHTML = '';
    };
  }, [
    Component,
    mountFn,
    ctx.id,
    ctx.title,
    ctx.data,
    ctx.payload,
    ctx.selectedId,
    ctx.searchQuery,
    ctx.expandAllVersion,
    ctx.collapseAllVersion,
    ctx.dispatch,
    ctx.jumpToDOM,
    ctx.setSelectedId,
  ]);

  if (Component) {
    return (
      <div class={className || 'mini-plugin-host'}>
        <Component {...ctx} />
      </div>
    );
  }

  return <div ref={containerRef} class={className || 'mini-plugin-host'} />;
}

const iconPaths = {
  kite: 'M12 2 21 8 14 17 5 9Z M12 2l2 15 M5 9l16-1 M14 17c-1 5-5 0-7 5',
  pause: 'M8 5v14 M16 5v14',
  resume: 'm7 4 12 8-12 8Z',
  export: 'M12 3v12 m-5-5 5 5 5-5 M4 16v4h16v-4',
  expand: 'M5 4h14v16H5Z M8 12h8 M12 8v8',
  collapse: 'M5 4h14v16H5Z M8 12h8',
  picker: 'M4 4l7 16 2.5-6.5L20 11 4 4Z',
  grid: 'M3 3h18v18H3Z M9 3v18 M15 3v18 M3 9h18 M3 15h18',
  xray: 'M4 4h16v16H4Z M8 8h8v8H8Z',
};

function ToolbarIcon({ name }: { name: keyof typeof iconPaths }) {
  return <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d={iconPaths[name]} /></svg>;
}

type Target = { name: string; path: string };

function TargetPicker() {
  const [targets, setTargets] = useState<Target[]>([]);
  useEffect(() => {
    if (!location.pathname.startsWith('/targets/')) return;
    const controller = new AbortController();
    const refresh = async () => {
      try {
        const res = await fetch('/targets', { signal: controller.signal });
        if (res.ok) setTargets(await res.json());
      } catch {
        return;
      }
    };
    void refresh();
    const timer = window.setInterval(refresh, 1000);
    return () => {
      controller.abort();
      clearInterval(timer);
    };
  }, []);
  if (!targets.length) return null;
  return (
    <select
      class="topbar-btn"
      aria-label="Inspected window"
      value={location.pathname}
      onChange={(event) => location.assign(event.currentTarget.value)}
    >
      {!targets.some((t) => t.path === location.pathname) && (
        <option value={location.pathname} disabled>Closed</option>
      )}
      {targets.map((t) => <option key={t.path} value={t.path}>{t.name}</option>)}
    </select>
  );
}

export function App() {
  const [payload, setPayload] = useState<Payload | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [selectedFragmentId, setSelectedFragmentId] = useState<string | null>(null);
  const [view, setView] = useState<ViewMode>('dom');
  const [sidebarWidth, setSidebarWidth] = useState(450);
  const [isResizing, setIsResizing] = useState(false);
  const [pluginTick, setPluginTick] = useState(0);
  const [pluginError, setPluginError] = useState<string | null>(null);

  // Stream status & pause/resume
  const [connStatus, setConnStatus] = useState<
    'connected' | 'reconnecting' | 'not responding'
  >('reconnecting');
  const [isPaused, setIsPaused] = useState(false);
  const isPausedRef = useRef(false);
  const latestPayloadRef = useRef<Payload | null>(null);
  const lastSelectionSeqRef = useRef(0);
  const lastHighlightKeyRef = useRef<string | null>(null);

  // Tree search & expand/collapse controls
  const [searchQuery, setSearchQuery] = useState('');
  const [treeToggleVersion, setTreeToggleVersion] = useState(0);
  const expandAllVersion = Math.ceil(treeToggleVersion / 2);
  const collapseAllVersion = Math.floor(treeToggleVersion / 2);
  const nextTreeAction = expandAllVersion > collapseAllVersion ? 'collapse' : 'expand';
  const treeActionLabel = nextTreeAction === 'expand' ? 'Expand all nodes' : 'Collapse all nodes';

  // Profiler State
  const [isProfiling, setIsProfiling] = useState(false);
  const [traceEvents, setTraceEvents] = useState<any[] | null>(null);
  const [selectedSpan, setSelectedSpan] = useState<Span | null>(null);
  const [hoveredJobId, setHoveredJobId] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  // Zoom and Timeframe Filter States
  const [zoom, setZoom] = useState(1);
  const [filterStart, setFilterStart] = useState(0);
  const [filterEnd, setFilterEnd] = useState(0);

  useEffect(() => {
    isPausedRef.current = isPaused;
  }, [isPaused]);

  useEffect(() => {
    const handleMouseMove = (e: MouseEvent) => {
      if (!isResizing) return;
      const newWidth = Math.max(200, Math.min(e.clientX, window.innerWidth * 0.7));
      setSidebarWidth(newWidth);
    };

    const handleMouseUp = () => {
      setIsResizing(false);
    };

    if (isResizing) {
      window.addEventListener('mousemove', handleMouseMove);
      window.addEventListener('mouseup', handleMouseUp);
    }

    return () => {
      window.removeEventListener('mousemove', handleMouseMove);
      window.removeEventListener('mouseup', handleMouseUp);
    };
  }, [isResizing]);

  useEffect(() => {
    const evtSource = new EventSource('stream');
    evtSource.onopen = () => {
      setConnStatus('connected');
    };
    evtSource.onerror = () => {
      setConnStatus('reconnecting');
    };
    evtSource.onmessage = (event) => {
      const message = JSON.parse(event.data);
      if (message.status === 'not responding') {
        setConnStatus('not responding');
        return;
      }
      setConnStatus('connected');
      const data: Payload = message;
      latestPayloadRef.current = data;
      if (!isPausedRef.current) {
        setPayload(data);
      }
    };
    return () => evtSource.close();
  }, []);

  useEffect(() => {
    return subscribePlugins(() => setPluginTick((t) => t + 1));
  }, []);

  useEffect(() => {
    if (!payload) return;
    const seq = payload.selectionSeq ?? 0;
    if (seq > lastSelectionSeqRef.current && payload.selectedKey) {
      lastSelectionSeqRef.current = seq;
      const picked = findNodeByKeyInPayload(payload, payload.selectedKey);
      if (picked) {
        setView('dom');
        setSelectedId(nodeUniqueId(picked));
      }
    }
  }, [payload]);

  const postDebug = useCallback((path: string, body: unknown) => {
    fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }).catch(() => {});
  }, []);

  const togglePicker = useCallback(() => {
    postDebug('debug/picker', { active: !(payload?.pickerActive ?? false) });
  }, [payload?.pickerActive, postDebug]);

  const cycleGrid = useCallback(() => {
    const cur = payload?.debugGrid ?? 0;
    const next = cur <= 0 ? 8 : cur < 16 ? 16 : 0;
    postDebug('debug/grid', { step: next });
  }, [payload?.debugGrid, postDebug]);

  const toggleXRay = useCallback(() => {
    postDebug('debug/xray', { enabled: !(payload?.debugXRay ?? false) });
  }, [payload?.debugXRay, postDebug]);

  const canHighlight = Boolean(payload?.hasHighlight || payload?.hasOverlay);
  const canGrid = Boolean(payload?.hasGrid);

  const handleTreeHover = useCallback((nodeKey: string | null) => {
    if (!canHighlight) return;
    const next = nodeKey ?? '';
    if (lastHighlightKeyRef.current === next) return;
    lastHighlightKeyRef.current = next;
    postDebug('debug/highlight', { key: next });
  }, [canHighlight, postDebug]);

  const handleTogglePseudo = useCallback((nodeKey: string, state: string, enabled: boolean) => {
    postDebug('debug/pseudo', { key: nodeKey, state, enabled });
  }, [postDebug]);

  const togglePause = () => {
    setIsPaused((prev) => {
      const next = !prev;
      if (!next && latestPayloadRef.current) {
        setPayload(latestPayloadRef.current);
      }
      return next;
    });
  };

  const activeExtId = view.startsWith('ext:') ? view.slice(4) : null;
  const activeExt: ExtensionSnapshot | null = activeExtId
    ? payload?.extensions?.find((ext) => ext.id === activeExtId) ?? null
    : null;
  const filterLabel = view === 'fragments' ? 'Filter fragments'
    : activeExt ? `Filter ${activeExt.title.toLowerCase()}` : 'Filter nodes';

  useEffect(() => {
    setPluginError(null);
    if (activeExtId) {
      let cancelled = false;
      ensurePluginScriptLoaded(activeExtId).catch((err) => {
        console.error('Failed to load mini-plugin UI:', err);
        if (!cancelled) {
          setPluginError(err instanceof Error ? err.message : String(err));
        }
      });
      return () => {
        cancelled = true;
      };
    }
  }, [activeExtId]);

  const activePlugin: MiniPluginDefinition | undefined =
    activeExtId && pluginTick >= 0 ? getPlugin(activeExtId) : undefined;

  const jumpToDOM = useCallback((domUniqueId: string) => {
    setView('dom');
    setSelectedId(domUniqueId);
  }, []);

  const dispatchActiveAction = useCallback(
    (action: string, params?: any) => {
      if (!activeExtId) {
        return Promise.reject(new Error('No active extension'));
      }
      return dispatchExtensionAction(activeExtId, action, params);
    },
    [activeExtId],
  );

  const miniPluginCtx: MiniPluginContext | null = activeExt
    ? {
        id: activeExt.id,
        title: activeExt.title,
        data: activeExt.payload,
        payload,
        selectedId,
        setSelectedId,
        searchQuery,
        expandAllVersion,
        collapseAllVersion,
        dispatch: dispatchActiveAction,
        jumpToDOM,
        preact,
        tags,
        hooks,
        ui,
      }
    : null;

  let selectedDOMNode: any = null;
  if (selectedId && payload && view === 'dom') {
    selectedDOMNode = findNodeByIdInPayload(payload, selectedId);
  }

  const selectedFragment =
    view === 'fragments' && payload
      ? findFragmentByIdInPayload(payload, selectedFragmentId)
      : null;

  const rootSize =
    payload?.dom?.rect?.Size ??
    payload?.dom?.rect?.size ??
    payload?.fragments?.size ??
    payload?.fragments?.Size;
  const rawW = rootSize?.Width ?? rootSize?.width ?? 0;
  const rawH = rootSize?.Height ?? rootSize?.height ?? 0;
  const viewport = {
    width: rawW > 0 ? Math.round(rawW) : 80,
    height: rawH > 0 ? Math.round(rawH) : 24,
  };

  const downloadDump = () => {
    if (!payload) return;
    const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `kite-dump-${new Date().toISOString()}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  // Reconstruct spans from trace events
  const spans = useMemo(() => traceEvents ? parseTraceSpans(traceEvents) : [], [traceEvents]);
  const minTs = spans.length > 0 ? Math.min(...spans.map((s) => s.start)) : 0;
  const maxTs = spans.length > 0 ? Math.max(...spans.map((s) => s.end)) : 0;
  const totalDuration = maxTs - minTs;

  // Sync zoom and range filters when traceEvents is updated
  useEffect(() => {
    if (traceEvents && spans.length > 0) {
      const durationMs = totalDuration / 1000;
      setFilterStart(0);
      setFilterEnd(durationMs);
      setZoom(1);
    }
  }, [traceEvents]);

  // Group spans by thread ID
  const spansByTid: { [tid: number]: Span[] } = {};
  for (const span of spans) {
    if (!spansByTid[span.tid]) {
      spansByTid[span.tid] = [];
    }
    spansByTid[span.tid].push(span);
  }

  const sortedTids = Object.keys(spansByTid)
    .map(Number)
    .sort((a, b) => {
      if (a === 1) return -1;
      if (b === 1) return 1;
      return a - b;
    });

  return (
    <div class="app-shell">
      <header class="app-topbar">
        <div class="topbar-left">
          <div class="topbar-brand">
            <ToolbarIcon name="kite" />
            <span class="brand-title">Kite DevTools</span>
          </div>
          <nav class="topbar-tabs" aria-label="Inspector Views">
            {([
              { id: 'dom', title: 'DOM' },
              ...(payload?.extensions || []).map(ext => ({ id: `ext:${ext.id}` as const, title: ext.title })),
              { id: 'fragments', title: 'Fragments' },
              { id: 'profiler', title: 'Profiler' },
            ] as const).map(tab => (
              <button
                key={tab.id}
                class={view === tab.id ? 'active' : ''}
                aria-current={view === tab.id ? 'page' : undefined}
                onClick={() => setView(tab.id)}
              >
                {tab.title}
              </button>
            ))}
          </nav>
        </div>
        <div class="topbar-controls">
          <TargetPicker />
          {canHighlight && (
            <button
              class={`topbar-btn ${payload?.pickerActive ? 'topbar-btn-active' : ''}`}
              onClick={togglePicker}
              title="Select an element in the app to inspect it (Ctrl+Shift+C / Alt+P)"
            >
              <ToolbarIcon name="picker" />
              {payload?.pickerActive ? 'Picking…' : 'Pick'}
            </button>
          )}
          {canGrid && (
            <button
              class={`topbar-btn ${(payload?.debugGrid ?? 0) > 0 ? 'topbar-btn-active' : ''}`}
              onClick={cycleGrid}
              title="Cycle alignment grid overlay: Off → 8px → 16px (Ctrl+G)"
            >
              <ToolbarIcon name="grid" />
              {(payload?.debugGrid ?? 0) > 0 ? `Grid ${payload?.debugGrid}px` : 'Grid'}
            </button>
          )}
          <button
            class={`topbar-btn ${payload?.debugXRay ? 'topbar-btn-active' : ''}`}
            onClick={toggleXRay}
            disabled={!payload}
            title="Toggle X-Ray box-model overlay (Ctrl+D)"
          >
            <ToolbarIcon name="xray" />
            X-Ray
          </button>
          <span
            class={`status-pill ${connStatus === 'connected' ? 'status-connected' : 'status-reconnecting'}`}
            title={
              connStatus === 'connected'
                ? 'Connected to Kite SSE stream'
                : 'Reconnecting to Kite SSE stream'
            }
          >
            <span class="status-dot" />
            {connStatus === 'not responding' ? connStatus :
              connStatus === 'connected' ? 'Connected' : 'Reconnecting'}
          </span>
          <button
            class={`topbar-btn ${isPaused ? 'topbar-btn-paused' : ''}`}
            onClick={togglePause}
            title={isPaused ? 'Resume live SSE snapshot updates' : 'Pause live SSE snapshot updates'}
          >
            <ToolbarIcon name={isPaused ? 'resume' : 'pause'} />
            {isPaused ? 'Resume' : 'Pause'}
          </button>
          <button
            class="topbar-btn export-btn"
            onClick={downloadDump}
            disabled={!payload}
            title="Download JSON snapshot"
          >
            <ToolbarIcon name="export" /> Export JSON
          </button>
        </div>
      </header>

      <div class={`inspector-container ${isResizing ? 'resizing' : ''}`}>
        <aside class="sidebar" style={{ width: `${sidebarWidth}px` }}>
          {view !== 'profiler' && (
            <header class="sidebar-header">
              <div class="tree-filter-bar">
                <div class="tree-search-wrap">
                  <input
                    type="text"
                    class="tree-search-input"
                    value={searchQuery}
                    onInput={(e) => setSearchQuery((e.target as HTMLInputElement).value)}
                    aria-label={filterLabel}
                    placeholder={`${filterLabel}…`}
                    title={view === 'dom' ? 'Filter nodes (tag, #id, .class, text)' : filterLabel}
                  />
                  {searchQuery && (
                    <button
                      type="button"
                      class="tree-search-clear"
                      onClick={() => setSearchQuery('')}
                      title="Clear filter"
                      aria-label="Clear filter"
                    >
                      ×
                    </button>
                  )}
                </div>
                <div class="tree-expand-controls">
                  <button
                    type="button"
                    class="tree-ctrl-btn"
                    onClick={() => setTreeToggleVersion((v) => v + 1)}
                    title={treeActionLabel}
                    aria-label={treeActionLabel}
                  >
                    <ToolbarIcon name={nextTreeAction} />
                  </button>
                </div>
              </div>
            </header>
          )}
          <main id="tree">
            {view === 'profiler' ? (
              <ProfilerSidebar
                isProfiling={isProfiling}
                setIsProfiling={setIsProfiling}
                traceEvents={traceEvents}
                setTraceEvents={setTraceEvents}
                selectedSpan={selectedSpan}
                setSelectedSpan={setSelectedSpan}
                errorMsg={errorMsg}
                setErrorMsg={setErrorMsg}
                spans={spans}
                minTs={minTs}
                maxTs={maxTs}
                zoom={zoom}
                setZoom={setZoom}
                filterStart={filterStart}
                setFilterStart={setFilterStart}
                filterEnd={filterEnd}
                setFilterEnd={setFilterEnd}
                clearProfile={() => {
                  setTraceEvents(null);
                  setSelectedSpan(null);
                  setHoveredJobId(null);
                  setErrorMsg(null);
                  setZoom(1);
                  setFilterStart(0);
                  setFilterEnd(0);
                }}
              />
            ) : payload ? (
              view === 'dom' ? (
                <Tree
                  node={payload.dom}
                  overlays={payload.overlays}
                  selectedId={selectedId}
                  selectionSeq={payload.selectionSeq ?? 0}
                  onSelect={setSelectedId}
                  onHover={canHighlight ? handleTreeHover : undefined}
                  searchQuery={searchQuery}
                  expandAllVersion={expandAllVersion}
                  collapseAllVersion={collapseAllVersion}
                />
              ) : view.startsWith('ext:') ? (
                <div class="ext-sidebar-content">
                  {pluginError ? (
                    <div class="empty-msg">{pluginError}</div>
                  ) : !activePlugin || !miniPluginCtx ? (
                    <div class="loading">Loading plugin...</div>
                  ) : activePlugin.Sidebar ? (
                    <MiniPluginHost
                      key={activeExt!.id}
                      component={activePlugin.Sidebar}
                      ctx={miniPluginCtx}
                      className="mini-plugin-host mini-plugin-sidebar"
                    />
                  ) : activePlugin.renderSidebar ? (
                    <MiniPluginHost
                      key={activeExt!.id}
                      mountFn={activePlugin.renderSidebar}
                      ctx={miniPluginCtx}
                      className="mini-plugin-host mini-plugin-sidebar"
                    />
                  ) : null}
                </div>
              ) : (
                <FragmentTree
                  fragment={payload.fragments}
                  overlayFragments={payload.overlayFragments}
                  selectedId={selectedFragmentId}
                  onSelect={setSelectedFragmentId}
                  searchQuery={searchQuery}
                  expandAllVersion={expandAllVersion}
                  collapseAllVersion={collapseAllVersion}
                />
              )
            ) : (
              <div class="loading">Connecting to engine...</div>
            )}
          </main>
        </aside>
        <div class="resizer" onMouseDown={() => setIsResizing(true)} />
        <main id="details">
          {view === 'profiler' ? (
            <ProfilerFlamechart
              spans={spans}
              minTs={minTs}
              spansByTid={spansByTid}
              sortedTids={sortedTids}
              hoveredJobId={hoveredJobId}
              setHoveredJobId={setHoveredJobId}
              selectedSpan={selectedSpan}
              setSelectedSpan={setSelectedSpan}
              isProfiling={isProfiling}
              zoom={zoom}
              setZoom={setZoom}
              filterStart={filterStart}
              setFilterStart={setFilterStart}
              filterEnd={filterEnd}
              setFilterEnd={setFilterEnd}
            />
          ) : view.startsWith('ext:') ? (
            pluginError ? (
              <div class="details-empty">{pluginError}</div>
            ) : !activePlugin || !miniPluginCtx ? (
              <div class="details-empty">Loading plugin...</div>
            ) : activePlugin.Details ? (
              <MiniPluginHost
                key={activeExt!.id}
                component={activePlugin.Details}
                ctx={miniPluginCtx}
                className="mini-plugin-host mini-plugin-details"
              />
            ) : activePlugin.renderDetails ? (
              <MiniPluginHost
                key={activeExt!.id}
                mountFn={activePlugin.renderDetails}
                ctx={miniPluginCtx}
                className="mini-plugin-host mini-plugin-details"
              />
            ) : activePlugin.render ? (
              <MiniPluginHost
                key={activeExt!.id}
                mountFn={activePlugin.render}
                ctx={miniPluginCtx}
                className="mini-plugin-host mini-plugin-full"
              />
            ) : (
              <div class="details-empty">No details view available</div>
            )
          ) : view === 'fragments' ? (
            <FragmentDetails
              fragment={selectedFragment?.fragment ?? null}
              absOrigin={selectedFragment?.absOrigin}
              isOverlay={selectedFragment?.isOverlay}
              viewport={viewport}
            />
          ) : (
            <Details
              node={selectedDOMNode}
              viewport={viewport}
              hasPseudo={Boolean(payload?.hasPseudo)}
              onTogglePseudo={handleTogglePseudo}
            />
          )}
        </main>
      </div>
    </div>
  );
}
