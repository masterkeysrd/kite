const { preact, tags, hooks, ui, registerPlugin } = window.KiteDevTools;
const { h } = preact;
const { div, span, button, input } = tags;
const { useState, useEffect, useRef } = hooks;
const { PrettyJSON } = ui;

function parseSelectedId(selectedId) {
  if (!selectedId || typeof selectedId !== 'string') {
    return { storeId: null, mode: 'live', seq: null };
  }
  const atIdx = selectedId.indexOf('@');
  if (atIdx < 0) {
    return { storeId: selectedId, mode: 'live', seq: null };
  }
  const storeId = selectedId.slice(0, atIdx);
  const rest = selectedId.slice(atIdx + 1);
  if (rest === 'init') {
    return { storeId, mode: 'init', seq: 0 };
  }
  if (rest.startsWith('seq:')) {
    const num = Number(rest.slice(4));
    if (Number.isFinite(num) && num > 0) {
      return { storeId, mode: 'seq', seq: num };
    }
  }
  return { storeId, mode: 'live', seq: null };
}

function makeSelectionId(storeId, mode, seq) {
  if (!storeId) return null;
  if (mode === 'init') return `${storeId}@init`;
  if (mode === 'seq' && seq > 0) return `${storeId}@seq:${seq}`;
  return storeId;
}

function formatInlinePrimitive(val) {
  if (val === null || val === undefined) return 'null';
  if (typeof val === 'string') {
    if (val === 'ƒ () {}' || val === 'fn') return 'ƒ () {}';
    return val.length > 22 ? `"${val.slice(0, 22)}…"` : `"${val}"`;
  }
  if (typeof val === 'object') {
    return Array.isArray(val) ? '[…]' : '{…}';
  }
  return String(val);
}

function formatInlineSummary(val) {
  if (val === null || val === undefined) return 'null';
  if (typeof val === 'string') {
    if (val === 'ƒ () {}' || val === 'fn') return 'ƒ () {}';
    return val.length > 48 ? `"${val.slice(0, 48)}…"` : `"${val}"`;
  }
  if (typeof val !== 'object') return String(val);
  if (Array.isArray(val)) {
    if (val.length === 0) return '[]';
    const preview = val.slice(0, 3).map(formatInlinePrimitive).join(', ');
    return `[${preview}${val.length > 3 ? ', …' : ''}]`;
  }
  if ('R' in val && 'G' in val && 'B' in val) {
    const a = val.A !== undefined ? Number((val.A / 255).toFixed(2)) : 1;
    return `rgba(${val.R}, ${val.G}, ${val.B}, ${a})`;
  }
  const keys = Object.keys(val);
  if (keys.length === 0) return '{}';
  const pairs = keys.slice(0, 3).map((k) => `${k}: ${formatInlinePrimitive(val[k])}`);
  return `{${pairs.join(', ')}${keys.length > 3 ? ', …' : ''}}`;
}

function renderValueToken(val) {
  if (val === null || val === undefined) {
    return span({ class: 'rdt-val-null' }, 'null');
  }
  if (typeof val === 'boolean') {
    return span({ class: 'rdt-val-bool' }, String(val));
  }
  if (typeof val === 'number') {
    return span({ class: 'rdt-val-number' }, String(val));
  }
  if (typeof val === 'string') {
    if (val === 'ƒ () {}' || val === 'fn' || val.startsWith('ƒ ')) {
      return span({ class: 'rdt-val-fn' }, val === 'fn' ? 'ƒ () {}' : val);
    }
    return span({ class: 'rdt-val-string' }, `"${val}"`);
  }
  return span({ class: 'rdt-val-text' }, String(val));
}

function formatTimestamp(ts) {
  if (!ts) return '';
  try {
    const d = new Date(ts);
    if (!Number.isNaN(d.getTime())) {
      const hh = String(d.getHours()).padStart(2, '0');
      const mm = String(d.getMinutes()).padStart(2, '0');
      const ss = String(d.getSeconds()).padStart(2, '0');
      const ms = String(d.getMilliseconds()).padStart(3, '0');
      return `${hh}:${mm}:${ss}.${ms}`;
    }
  } catch {
    // fallback to raw string
  }
  return String(ts);
}

function unwrapOptional(val) {
  if (typeof val === 'object' && val !== null && 'Val' in val && 'Set' in val) {
    return val.Set ? val.Val : null;
  }
  return val;
}

function deepEqual(a, b) {
  const ua = unwrapOptional(a);
  const ub = unwrapOptional(b);
  if (Object.is(ua, ub)) return true;
  if (typeof ua !== typeof ub || ua === null || ub === null || typeof ua !== 'object') {
    return false;
  }
  if (Array.isArray(ua) !== Array.isArray(ub)) return false;
  if (Array.isArray(ua)) {
    if (ua.length !== ub.length) return false;
    for (let i = 0; i < ua.length; i++) {
      if (!deepEqual(ua[i], ub[i])) return false;
    }
    return true;
  }
  const ka = Object.keys(ua);
  const kb = Object.keys(ub);
  if (ka.length !== kb.length) return false;
  for (const k of ka) {
    if (!Object.prototype.hasOwnProperty.call(ub, k)) return false;
    if (!deepEqual(ua[k], ub[k])) return false;
  }
  return true;
}

function computeDiffEntries(prevVal, nextVal, prefix = '') {
  const ua = unwrapOptional(prevVal);
  const ub = unwrapOptional(nextVal);
  if (deepEqual(ua, ub)) return [];

  const isPlainObj = (v) => typeof v === 'object' && v !== null && !Array.isArray(v);
  const isArr = (v) => Array.isArray(v);

  if (isPlainObj(ua) && isPlainObj(ub)) {
    const keys = Array.from(new Set([...Object.keys(ua), ...Object.keys(ub)]));
    const out = [];
    for (const k of keys) {
      const path = prefix ? `${prefix}.${k}` : k;
      const hasA = Object.prototype.hasOwnProperty.call(ua, k);
      const hasB = Object.prototype.hasOwnProperty.call(ub, k);
      if (!hasA && hasB) {
        out.push({ kind: 'added', path, next: ub[k] });
      } else if (hasA && !hasB) {
        out.push({ kind: 'removed', path, prev: ua[k] });
      } else if (!deepEqual(ua[k], ub[k])) {
        const sub = computeDiffEntries(ua[k], ub[k], path);
        if (sub.length > 0) {
          out.push(...sub);
        } else {
          out.push({ kind: 'changed', path, prev: ua[k], next: ub[k] });
        }
      }
    }
    return out;
  }

  if (isArr(ua) && isArr(ub)) {
    const maxLen = Math.max(ua.length, ub.length);
    const out = [];
    for (let i = 0; i < maxLen; i++) {
      const path = `${prefix || 'items'}[${i}]`;
      if (i >= ua.length) {
        out.push({ kind: 'added', path, next: ub[i] });
      } else if (i >= ub.length) {
        out.push({ kind: 'removed', path, prev: ua[i] });
      } else if (!deepEqual(ua[i], ub[i])) {
        const sub = computeDiffEntries(ua[i], ub[i], path);
        if (sub.length > 0) {
          out.push(...sub);
        } else {
          out.push({ kind: 'changed', path, prev: ua[i], next: ub[i] });
        }
      }
    }
    return out;
  }

  return [{ kind: 'changed', path: prefix || 'state', prev: ua, next: ub }];
}

const DIFF_OLD_STYLE = {
  color: '#fca5a5',
  backgroundColor: 'rgba(239, 68, 68, 0.18)',
  textDecoration: 'line-through',
  padding: '1px 6px',
  borderRadius: '4px',
  fontFamily: 'var(--font-mono)',
  fontSize: '11.5px',
};

const DIFF_NEW_STYLE = {
  color: '#86efac',
  backgroundColor: 'rgba(34, 197, 94, 0.18)',
  padding: '1px 6px',
  borderRadius: '4px',
  fontFamily: 'var(--font-mono)',
  fontSize: '11.5px',
};

function renderDiffView(prevState, nextState, label) {
  const diffs = computeDiffEntries(prevState, nextState);
  if (diffs.length === 0) {
    return div(
      {
        class: 'rdt-empty-inline',
        style: { padding: '16px 12px', fontSize: '12px', color: 'var(--text-muted)' },
      },
      'States are equal (no fields changed)',
    );
  }

  return div(
    { class: 'rdt-section' },
    div(
      { class: 'rdt-section-header' },
      span({ class: 'rdt-section-title' }, `${label} (${diffs.length} ${diffs.length === 1 ? 'change' : 'changes'})`),
      h(CopyButton, { data: { prev: prevState, next: nextState }, title: 'Copy diff states to clipboard' }),
    ),
    div(
      { class: 'rdt-section-body', style: { display: 'flex', flexDirection: 'column', gap: '6px' } },
      diffs.map((entry, idx) =>
        div(
          {
            key: `${entry.path}-${idx}`,
            style: {
              display: 'flex',
              alignItems: 'center',
              flexWrap: 'wrap',
              gap: '8px',
              padding: '5px 8px',
              borderRadius: '5px',
              backgroundColor: 'rgba(148, 163, 184, 0.06)',
              border: '1px solid rgba(148, 163, 184, 0.14)',
              fontFamily: 'var(--font-mono)',
              fontSize: '12px',
            },
          },
          span(
            {
              class: 'rdt-prop-name',
              style: { fontWeight: 600, minWidth: '110px' },
            },
            entry.path,
          ),
          entry.kind === 'changed'
            ? [
                span({ style: DIFF_OLD_STYLE }, formatInlineSummary(entry.prev)),
                span({ style: { color: 'var(--text-muted)', fontWeight: 600 } }, '→'),
                span({ style: DIFF_NEW_STYLE }, formatInlineSummary(entry.next)),
              ]
            : entry.kind === 'added'
              ? [
                  span({ style: { color: '#86efac', fontSize: '10.5px', fontWeight: 700 } }, '+ ADDED'),
                  span({ style: DIFF_NEW_STYLE }, formatInlineSummary(entry.next)),
                ]
              : [
                  span({ style: { color: '#fca5a5', fontSize: '10.5px', fontWeight: 700 } }, '- REMOVED'),
                  span({ style: DIFF_OLD_STYLE }, formatInlineSummary(entry.prev)),
                ],
        ),
      ),
    ),
  );
}

function InspectorEntry({
  labelNode,
  value,
  depth = 0,
  defaultExpanded = false,
  expandAllVersion = 0,
  collapseAllVersion = 0,
}) {
  const [expanded, setExpanded] = useState(defaultExpanded);
  const prevExpandRef = useRef(expandAllVersion);
  const prevCollapseRef = useRef(collapseAllVersion);

  useEffect(() => {
    if (expandAllVersion !== prevExpandRef.current) {
      prevExpandRef.current = expandAllVersion;
      if (expandAllVersion > 0) setExpanded(true);
    }
  }, [expandAllVersion]);

  useEffect(() => {
    if (collapseAllVersion !== prevCollapseRef.current) {
      prevCollapseRef.current = collapseAllVersion;
      if (collapseAllVersion > 0) setExpanded(false);
    }
  }, [collapseAllVersion]);

  const unwrapped = unwrapOptional(value);

  const isColor =
    typeof unwrapped === 'object' &&
    unwrapped !== null &&
    'R' in unwrapped &&
    'G' in unwrapped &&
    'B' in unwrapped;

  const isExpandable =
    typeof unwrapped === 'object' &&
    unwrapped !== null &&
    !isColor &&
    (Array.isArray(unwrapped) ? unwrapped.length > 0 : Object.keys(unwrapped).length > 0);

  if (!isExpandable) {
    let valueNode;
    if (isColor) {
      const rgba = formatInlineSummary(unwrapped);
      valueNode = span(
        { class: 'rdt-color-inline' },
        span({ class: 'color-swatch', style: { backgroundColor: rgba } }),
        span({ class: 'rdt-val-number' }, rgba),
      );
    } else if (typeof unwrapped === 'object' && unwrapped !== null) {
      valueNode = span({ class: 'rdt-val-bracket' }, Array.isArray(unwrapped) ? '[]' : '{}');
    } else {
      valueNode = renderValueToken(unwrapped);
    }

    return div(
      { class: 'rdt-entry-row', style: { paddingLeft: `${depth * 14}px` } },
      span({ class: 'rdt-caret rdt-caret-hidden' }, '▸'),
      labelNode,
      span({ class: 'rdt-colon' }, ': '),
      valueNode,
    );
  }

  const entries = Array.isArray(unwrapped)
    ? unwrapped.map((v, i) => [String(i), v])
    : Object.entries(unwrapped);

  return div(
    { class: 'rdt-entry-group' },
    div(
      {
        class: 'rdt-entry-row rdt-entry-expandable',
        style: { paddingLeft: `${depth * 14}px` },
        onClick: () => setExpanded(!expanded),
      },
      span({ class: 'rdt-caret' }, expanded ? '▾' : '▸'),
      labelNode,
      span({ class: 'rdt-colon' }, ': '),
      !expanded
        ? span({ class: 'rdt-inline-preview' }, formatInlineSummary(unwrapped))
        : span({ class: 'rdt-val-bracket' }, Array.isArray(unwrapped) ? '[' : '{'),
    ),
    expanded
      ? div(
          { class: 'rdt-entry-children' },
          entries.map(([k, v]) =>
            h(InspectorEntry, {
              key: k,
              labelNode: span({ class: 'rdt-prop-name' }, k),
              value: v,
              depth: depth + 1,
              expandAllVersion,
              collapseAllVersion,
            }),
          ),
        )
      : null,
  );
}

function renderValueEntries(val, expandAllVersion, collapseAllVersion) {
  if (val === null || val === undefined) {
    return div({ class: 'rdt-empty-inline' }, 'null');
  }
  if (typeof val === 'object' && !Array.isArray(val)) {
    const entries = Object.entries(val);
    if (entries.length === 0) {
      return div({ class: 'rdt-empty-inline' }, '{}');
    }
    return entries.map(([key, itemVal]) =>
      h(InspectorEntry, {
        key,
        labelNode: span({ class: 'rdt-prop-name' }, key),
        value: itemVal,
        defaultExpanded: true,
        expandAllVersion,
        collapseAllVersion,
      }),
    );
  }
  return h(InspectorEntry, {
    labelNode: span({ class: 'rdt-prop-name' }, 'value'),
    value: val,
    defaultExpanded: true,
    expandAllVersion,
    collapseAllVersion,
  });
}

function CopyButton({ data, title }) {
  const [copied, setCopied] = useState(false);
  const onCopy = (e) => {
    e.stopPropagation();
    try {
      navigator.clipboard?.writeText(JSON.stringify(data, null, 2));
      setCopied(true);
      setTimeout(() => setCopied(false), 1200);
    } catch {
      // ignore clipboard failures
    }
  };
  return button(
    {
      type: 'button',
      class: 'rdt-icon-btn',
      onClick: onCopy,
      title: title || 'Copy to clipboard',
    },
    copied ? '✓' : '⧉',
  );
}

function resolveStoreAndSelection(stores, selectedId) {
  const parsed = parseSelectedId(selectedId);
  const store =
    (parsed.storeId ? stores.find((s) => s && s.id === parsed.storeId) : null) ||
    stores[0] ||
    null;

  if (!store) {
    return { store: null, mode: 'live', seq: null, index: 0, item: null, prevItem: null };
  }

  const history = Array.isArray(store.history) ? store.history : [];
  if (parsed.mode === 'init') {
    return { store, mode: 'init', seq: 0, index: 0, item: null, prevItem: null };
  }
  if (parsed.mode === 'seq' && parsed.seq !== null) {
    const idx = history.findIndex((h) => h && h.seq === parsed.seq);
    if (idx >= 0) {
      return {
        store,
        mode: 'seq',
        seq: parsed.seq,
        index: idx + 1,
        item: history[idx],
        prevItem: idx > 0 ? history[idx - 1] : null,
      };
    }
  }
  return {
    store,
    mode: 'live',
    seq: null,
    index: history.length,
    item: history.length > 0 ? history[history.length - 1] : null,
    prevItem: history.length > 1 ? history[history.length - 2] : null,
  };
}

function Sidebar(ctx) {
  const [jumpingKey, setJumpingKey] = useState(null);
  const stores = Array.isArray(ctx.data) ? ctx.data : [];
  const q = (ctx.searchQuery || '').trim().toLowerCase();

  const visibleStores = q
    ? stores.filter((s) => {
        if (!s) return false;
        const name = (s.name || '').toLowerCase();
        const typeName = (s.typeName || '').toLowerCase();
        const id = (s.id || '').toLowerCase();
        const hasMatchingAction =
          Array.isArray(s.history) &&
          s.history.some((h) => h && (h.action || '').toLowerCase().includes(q));
        return name.includes(q) || typeName.includes(q) || id.includes(q) || hasMatchingAction;
      })
    : stores;

  const { store: activeStore, mode, seq: activeSeq } = resolveStoreAndSelection(stores, ctx.selectedId);

  useEffect(() => {
    if (stores.length === 0) return;
    const parsed = parseSelectedId(ctx.selectedId);
    const exists = parsed.storeId && stores.some((s) => s && s.id === parsed.storeId);
    if (!exists) {
      const first = visibleStores[0] || stores[0];
      if (first && first.id) {
        ctx.setSelectedId(first.id);
      }
    }
  }, [stores, visibleStores, ctx.selectedId]);

  if (stores.length === 0) {
    return div(
      { class: 'empty-msg' },
      'No stores tracked. Call kitesdt.Track("name", store) to inspect stores.',
    );
  }

  if (visibleStores.length === 0) {
    return div({ class: 'empty-msg' }, `No stores match "${(ctx.searchQuery || '').trim()}"`);
  }

  const history = activeStore && Array.isArray(activeStore.history) ? activeStore.history : [];
  const filteredHistory = q
    ? history.filter((h) => !h || (h.action || 'Update').toLowerCase().includes(q) || `#${h.seq}`.includes(q))
    : history;

  const handleJump = async (e, storeId, targetSeq) => {
    e.stopPropagation();
    const key = `${storeId}:${targetSeq}`;
    setJumpingKey(key);
    try {
      if (targetSeq === 0) {
        await ctx.dispatch('reset', { storeId });
        ctx.setSelectedId(makeSelectionId(storeId, 'init', 0));
      } else {
        await ctx.dispatch('revert', { storeId, seq: targetSeq });
        ctx.setSelectedId(makeSelectionId(storeId, 'seq', targetSeq));
      }
    } catch {
      // ignore; Details surfaces dispatch errors if invoked there
    } finally {
      setJumpingKey(null);
    }
  };

  return div(
    {
      class: 'rdt-sidebar-wrap',
      style: { display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' },
    },
    // Top: Tracked Stores Selector
    div(
      {
        style: {
          flexShrink: 0,
          borderBottom: '1px solid var(--border-color)',
          maxHeight: '40%',
          overflowY: 'auto',
          paddingBottom: '4px',
        },
      },
      div(
        {
          style: {
            padding: '6px 10px 4px',
            fontSize: '10.5px',
            fontWeight: 700,
            letterSpacing: '0.06em',
            textTransform: 'uppercase',
            color: 'var(--text-muted)',
          },
        },
        `Stores (${visibleStores.length})`,
      ),
      visibleStores.map((store) => {
        const isSelected = activeStore && activeStore.id === store.id;
        const histCount = Array.isArray(store.history) ? store.history.length : 0;
        const subsCount = typeof store.subscribers === 'number' ? store.subscribers : 0;

        return div(
          {
            key: store.id,
            class: `rdt-tree-row ${isSelected ? 'selected' : ''}`,
            style: { paddingLeft: '10px', paddingRight: '8px', justifyContent: 'space-between', gap: '8px' },
            onClick: () => ctx.setSelectedId(store.id),
          },
          div(
            { style: { display: 'flex', alignItems: 'center', gap: '6px', minWidth: 0 } },
            span(
              {
                class: 'rdt-comp-label',
                style: {
                  color: isSelected ? '#ffffff' : 'var(--text-main)',
                  fontWeight: isSelected ? 600 : 500,
                },
              },
              store.name || store.id,
            ),
            store.typeName
              ? span(
                  {
                    style: {
                      fontSize: '10px',
                      fontWeight: 600,
                      padding: '1px 5px',
                      borderRadius: '4px',
                      backgroundColor: isSelected
                        ? 'rgba(0, 0, 0, 0.35)'
                        : 'rgba(56, 189, 248, 0.18)',
                      color: isSelected ? '#ffffff' : '#bae6fd',
                      border: isSelected
                        ? '1px solid rgba(255, 255, 255, 0.4)'
                        : '1px solid rgba(56, 189, 248, 0.4)',
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                      maxWidth: '140px',
                    },
                    title: store.typeName,
                  },
                  store.typeName,
                )
              : null,
          ),
          div(
            { style: { display: 'flex', alignItems: 'center', gap: '5px', flexShrink: 0, fontSize: '11px' } },
            span(
              {
                style: {
                  color: isSelected ? 'rgba(255, 255, 255, 0.92)' : 'var(--text-muted)',
                  fontSize: '10.5px',
                },
                title: `${subsCount} active subscriber(s)`,
              },
              `subs=${subsCount}`,
            ),
            span(
              {
                style: {
                  fontSize: '10px',
                  fontWeight: 600,
                  padding: '1px 5px',
                  borderRadius: '4px',
                  backgroundColor: isSelected
                    ? 'rgba(0, 0, 0, 0.35)'
                    : 'rgba(148, 163, 184, 0.2)',
                  color: isSelected ? '#ffffff' : 'var(--text-main)',
                  border: isSelected
                    ? '1px solid rgba(255, 255, 255, 0.35)'
                    : '1px solid rgba(148, 163, 184, 0.38)',
                },
                title: `${histCount} recorded action(s)`,
              },
              `${histCount}`,
            ),
          ),
        );
      }),
    ),

    // Bottom: Action Timeline List for the selected store
    activeStore
      ? div(
          {
            style: {
              display: 'flex',
              flexDirection: 'column',
              flex: 1,
              minHeight: 0,
              overflow: 'hidden',
            },
          },
          div(
            {
              style: {
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                padding: '6px 10px 4px',
                borderBottom: '1px solid rgba(128, 128, 128, 0.14)',
                flexShrink: 0,
              },
            },
            span(
              {
                style: {
                  fontSize: '10.5px',
                  fontWeight: 700,
                  letterSpacing: '0.06em',
                  textTransform: 'uppercase',
                  color: 'var(--text-muted)',
                },
              },
              `Actions (${history.length})`,
            ),
            button(
              {
                type: 'button',
                class: `rdt-icon-btn ${mode === 'live' ? 'active' : ''}`,
                style: { fontSize: '10.5px', padding: '1px 7px', fontWeight: 600 },
                onClick: () => ctx.setSelectedId(activeStore.id),
                title: 'Inspect live store state',
              },
              'LIVE',
            ),
          ),
          div(
            { style: { flex: 1, overflowY: 'auto', padding: '4px 0' } },
            // #0 @@INIT row
            div(
              {
                key: 'init-0',
                class: `rdt-tree-row ${mode === 'init' ? 'selected' : ''}`,
                style: {
                  paddingLeft: '10px',
                  paddingRight: '8px',
                  justifyContent: 'space-between',
                  gap: '6px',
                  fontFamily: 'var(--font-mono)',
                  fontSize: '11.5px',
                },
                onClick: () => ctx.setSelectedId(makeSelectionId(activeStore.id, 'init', 0)),
              },
              div(
                { style: { display: 'flex', alignItems: 'center', gap: '6px', minWidth: 0 } },
                span(
                  {
                    style: {
                      fontSize: '10.5px',
                      opacity: 0.75,
                      minWidth: '24px',
                    },
                  },
                  '#0',
                ),
                span(
                  {
                    style: {
                      fontWeight: 600,
                      color: mode === 'init' ? '#ffffff' : '#94a3b8',
                    },
                  },
                  '@@INIT',
                ),
              ),
              button(
                {
                  type: 'button',
                  class: 'rdt-icon-btn',
                  disabled: jumpingKey === `${activeStore.id}:0`,
                  style: {
                    fontSize: '10px',
                    padding: '1px 6px',
                    border: mode === 'init'
                      ? '1px solid rgba(255,255,255,0.45)'
                      : '1px solid var(--border-color)',
                    color: mode === 'init' ? '#ffffff' : 'var(--text-muted)',
                  },
                  onClick: (e) => handleJump(e, activeStore.id, 0),
                  title: 'Reset live store back to @@INIT',
                },
                jumpingKey === `${activeStore.id}:0` ? '…' : 'Jump',
              ),
            ),

            // Recorded action rows
            filteredHistory.map((item) => {
              const isActionSelected = mode === 'seq' && activeSeq === item.seq;
              const isJumping = jumpingKey === `${activeStore.id}:${item.seq}`;
              const actionLabel = item.action || 'Update';

              return div(
                {
                  key: String(item.seq),
                  class: `rdt-tree-row ${isActionSelected ? 'selected' : ''}`,
                  style: {
                    paddingLeft: '10px',
                    paddingRight: '8px',
                    justifyContent: 'space-between',
                    gap: '6px',
                    fontFamily: 'var(--font-mono)',
                    fontSize: '11.5px',
                  },
                  onClick: () => ctx.setSelectedId(makeSelectionId(activeStore.id, 'seq', item.seq)),
                },
                div(
                  {
                    style: {
                      display: 'flex',
                      alignItems: 'center',
                      gap: '6px',
                      minWidth: 0,
                      flex: 1,
                    },
                  },
                  span(
                    {
                      style: {
                        fontSize: '10.5px',
                        opacity: 0.75,
                        minWidth: '24px',
                        flexShrink: 0,
                      },
                    },
                    `#${item.seq}`,
                  ),
                  span(
                    {
                      style: {
                        fontWeight: 600,
                        color: isActionSelected ? '#ffffff' : '#38bdf8',
                        overflow: 'hidden',
                        textOverflow: 'ellipsis',
                        whiteSpace: 'nowrap',
                      },
                      title: actionLabel,
                    },
                    actionLabel,
                  ),
                  span(
                    {
                      style: {
                        fontSize: '10px',
                        color: isActionSelected ? 'rgba(255,255,255,0.85)' : 'var(--text-muted)',
                        flexShrink: 0,
                        marginLeft: 'auto',
                      },
                      title: item.timestamp,
                    },
                    formatTimestamp(item.timestamp),
                  ),
                ),
                button(
                  {
                    type: 'button',
                    class: 'rdt-icon-btn',
                    disabled: isJumping,
                    style: {
                      fontSize: '10px',
                      padding: '1px 6px',
                      flexShrink: 0,
                      border: isActionSelected
                        ? '1px solid rgba(255,255,255,0.45)'
                        : '1px solid var(--border-color)',
                      color: isActionSelected ? '#ffffff' : 'var(--text-muted)',
                    },
                    onClick: (e) => handleJump(e, activeStore.id, item.seq),
                    title: `Time-travel live store to #${item.seq} (${actionLabel})`,
                  },
                  isJumping ? '…' : 'Jump',
                ),
              );
            }),
          ),
        )
      : null,
  );
}

function Details(ctx) {
  const [activeTab, setActiveTab] = useState('diff');
  const [actionError, setActionError] = useState(null);
  const [busyAction, setBusyAction] = useState(null);

  const stores = Array.isArray(ctx.data) ? ctx.data : [];
  const { store, mode, index, item, prevItem } = resolveStoreAndSelection(stores, ctx.selectedId);

  if (!store) {
    return div({ class: 'details-empty' }, 'Select a store to inspect');
  }

  const history = Array.isArray(store.history) ? store.history : [];
  const subsCount = typeof store.subscribers === 'number' ? store.subscribers : 0;

  let inspectedBadge = 'LIVE';
  let inspectedState = store.state;
  let diffPrevState = store.initial;
  let diffNextState = store.state;
  let diffLabel = 'diff (initial → live)';
  let rawPayload = store;

  if (mode === 'init') {
    inspectedBadge = '#0 @@INIT';
    inspectedState = store.initial;
    diffPrevState = store.initial;
    diffNextState = store.initial;
    diffLabel = '@@INIT baseline';
    rawPayload = { action: '@@INIT', seq: 0, state: store.initial };
  } else if (mode === 'seq' && item) {
    const actionName = item.action || 'Update';
    inspectedBadge = `#${item.seq} ${actionName}`;
    inspectedState = item.state;
    diffPrevState = item.prevState !== undefined ? item.prevState : (prevItem ? prevItem.state : store.initial);
    diffNextState = item.state;
    diffLabel = `diff (${inspectedBadge})`;
    rawPayload = item;
  }

  const scrubberMax = history.length;
  const scrubberIndex = Math.min(Math.max(0, index), scrubberMax);
  const scrubberActionName =
    scrubberIndex === 0
      ? '@@INIT'
      : (history[scrubberIndex - 1] && history[scrubberIndex - 1].action) || 'Update';

  const selectScrubberIndex = (nextIdx) => {
    const clamped = Math.min(Math.max(0, nextIdx), scrubberMax);
    if (clamped === 0) {
      ctx.setSelectedId(makeSelectionId(store.id, 'init', 0));
    } else {
      const target = history[clamped - 1];
      if (target) {
        ctx.setSelectedId(makeSelectionId(store.id, 'seq', target.seq));
      } else {
        ctx.setSelectedId(store.id);
      }
    }
  };

  const runAction = async (action, params) => {
    setActionError(null);
    setBusyAction(action);
    try {
      await ctx.dispatch(action, params);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusyAction(null);
    }
  };

  const timeTravelToScrubber = () => {
    if (scrubberIndex === 0) {
      runAction('reset', { storeId: store.id });
      return;
    }
    const target = history[scrubberIndex - 1];
    if (target) {
      runAction('revert', { storeId: store.id, seq: target.seq });
    }
  };

  return div(
    {
      class: 'rdt-details-pane',
      style: { display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' },
    },
    // Top Header Bar
    div(
      { class: 'rdt-header-bar', style: { flexWrap: 'wrap', gap: '8px' } },
      div(
        { class: 'rdt-header-title', style: { flexWrap: 'wrap' } },
        span({ class: 'rdt-header-comp-name' }, store.name || store.id),
        store.typeName
          ? span(
              {
                style: {
                  fontSize: '11px',
                  fontWeight: 600,
                  padding: '1px 7px',
                  borderRadius: '4px',
                  backgroundColor: 'rgba(56, 189, 248, 0.18)',
                  color: '#bae6fd',
                  border: '1px solid rgba(56, 189, 248, 0.4)',
                },
                title: `Go type: ${store.typeName}`,
              },
              store.typeName,
            )
          : null,
        span(
          {
            style: {
              fontSize: '11px',
              fontWeight: 600,
              padding: '1px 7px',
              borderRadius: '4px',
              backgroundColor: mode === 'live' ? 'rgba(34, 197, 94, 0.18)' : 'rgba(168, 85, 247, 0.2)',
              color: mode === 'live' ? '#86efac' : '#e9d5ff',
              border: mode === 'live'
                ? '1px solid rgba(34, 197, 94, 0.4)'
                : '1px solid rgba(168, 85, 247, 0.45)',
              fontFamily: 'var(--font-mono)',
            },
            title: 'Currently inspected action or live snapshot',
          },
          inspectedBadge,
        ),
        span(
          {
            style: {
              fontSize: '11px',
              fontWeight: 600,
              padding: '1px 7px',
              borderRadius: '4px',
              backgroundColor: 'rgba(148, 163, 184, 0.18)',
              color: 'var(--text-main)',
              border: '1px solid rgba(148, 163, 184, 0.35)',
            },
          },
          `${subsCount} ${subsCount === 1 ? 'subscriber' : 'subscribers'}`,
        ),
      ),
      div(
        { class: 'rdt-header-actions', style: { flexWrap: 'wrap' } },
        button(
          {
            type: 'button',
            class: 'rdt-icon-btn',
            disabled: busyAction !== null,
            onClick: () => runAction('reset', { storeId: store.id }),
            title: 'Reset store to its initial state',
          },
          '↺ Reset',
        ),
        button(
          {
            type: 'button',
            class: 'rdt-icon-btn',
            disabled: busyAction !== null || history.length === 0,
            onClick: () => {
              runAction('clear_history', { storeId: store.id });
              ctx.setSelectedId(store.id);
            },
            title: 'Commit current state and clear recorded action history',
          },
          '🧹 Commit / Clear',
        ),
        span({ style: { width: '1px', height: '14px', backgroundColor: 'var(--border-color)', margin: '0 4px' } }),
        ['diff', 'state', 'raw'].map((tab) =>
          button(
            {
              key: tab,
              type: 'button',
              class: `rdt-icon-btn ${activeTab === tab ? 'active' : ''}`,
              style: { fontWeight: activeTab === tab ? 600 : 500, textTransform: 'capitalize' },
              onClick: () => setActiveTab(tab),
            },
            tab === 'diff' ? 'Diff' : tab === 'state' ? 'State' : 'Raw',
          ),
        ),
      ),
    ),

    actionError
      ? div(
          {
            class: 'rdt-section',
            style: { color: '#ef4444', fontSize: '11.5px', padding: '6px 12px', flexShrink: 0 },
          },
          `Action error: ${actionError}`,
        )
      : null,

    // Main Tab Content
    div(
      { class: 'rdt-sections-scroll', style: { flex: 1, minHeight: 0, overflowY: 'auto' } },
      activeTab === 'diff'
        ? mode === 'init'
          ? [
              div(
                {
                  class: 'rdt-section',
                  style: { color: 'var(--text-muted)', fontSize: '12px' },
                },
                'Initial state (@@INIT) — baseline snapshot before any actions.',
              ),
              div(
                { class: 'rdt-section' },
                div(
                  { class: 'rdt-section-header' },
                  span({ class: 'rdt-section-title' }, 'initial state'),
                  h(CopyButton, { data: store.initial, title: 'Copy initial state' }),
                ),
                div(
                  { class: 'rdt-section-body' },
                  renderValueEntries(
                    store.initial,
                    ctx.expandAllVersion || 0,
                    ctx.collapseAllVersion || 0,
                  ),
                ),
              ),
            ]
          : renderDiffView(diffPrevState, diffNextState, diffLabel)
        : activeTab === 'state'
          ? [
              div(
                { class: 'rdt-section' },
                div(
                  { class: 'rdt-section-header' },
                  span(
                    { class: 'rdt-section-title' },
                    mode === 'live' ? 'live state' : `state @ ${inspectedBadge}`,
                  ),
                  h(CopyButton, { data: inspectedState, title: 'Copy inspected state to clipboard' }),
                ),
                div(
                  { class: 'rdt-section-body' },
                  renderValueEntries(
                    inspectedState,
                    ctx.expandAllVersion || 0,
                    ctx.collapseAllVersion || 0,
                  ),
                ),
              ),
              div(
                { class: 'rdt-section' },
                div(
                  { class: 'rdt-section-header' },
                  span({ class: 'rdt-section-title' }, 'initial state'),
                  h(CopyButton, { data: store.initial, title: 'Copy initial state to clipboard' }),
                ),
                div(
                  { class: 'rdt-section-body' },
                  renderValueEntries(
                    store.initial,
                    ctx.expandAllVersion || 0,
                    ctx.collapseAllVersion || 0,
                  ),
                ),
              ),
            ]
          : div(
              { class: 'rdt-section' },
              PrettyJSON
                ? h(PrettyJSON, { value: rawPayload, title: `Raw (${inspectedBadge})` })
                : div({ class: 'raw-data' }, JSON.stringify(rawPayload, null, 2)),
            ),
    ),

    // Bottom Time-Travel Scrubber Bar
    div(
      {
        style: {
          flexShrink: 0,
          display: 'flex',
          alignItems: 'center',
          gap: '8px',
          padding: '8px 12px',
          borderTop: '1px solid var(--border-color)',
          background: 'var(--bg-sidebar)',
          flexWrap: 'wrap',
        },
      },
      button(
        {
          type: 'button',
          class: 'rdt-icon-btn',
          disabled: scrubberIndex <= 0,
          style: { border: '1px solid var(--border-color)', padding: '3px 8px', fontSize: '11px' },
          onClick: () => selectScrubberIndex(scrubberIndex - 1),
          title: 'Inspect previous action',
        },
        '◀ Prev',
      ),
      button(
        {
          type: 'button',
          class: 'rdt-icon-btn',
          disabled: scrubberIndex >= scrubberMax,
          style: { border: '1px solid var(--border-color)', padding: '3px 8px', fontSize: '11px' },
          onClick: () => selectScrubberIndex(scrubberIndex + 1),
          title: 'Inspect next action',
        },
        'Next ▶',
      ),
      input({
        type: 'range',
        min: 0,
        max: scrubberMax,
        value: scrubberIndex,
        disabled: scrubberMax === 0,
        style: { flex: 1, minWidth: '100px', cursor: scrubberMax > 0 ? 'pointer' : 'default' },
        onInput: (e) => selectScrubberIndex(Number(e.target.value)),
        onChange: (e) => selectScrubberIndex(Number(e.target.value)),
      }),
      span(
        {
          style: {
            fontFamily: 'var(--font-mono)',
            fontSize: '11px',
            color: 'var(--text-main)',
            whiteSpace: 'nowrap',
          },
        },
        `Action ${scrubberIndex} / ${scrubberMax} (${scrubberActionName})`,
      ),
      button(
        {
          type: 'button',
          class: 'rdt-icon-btn active',
          disabled: busyAction !== null,
          style: {
            padding: '3px 9px',
            fontSize: '11px',
            fontWeight: 600,
            border: '1px solid var(--border-color)',
          },
          onClick: timeTravelToScrubber,
          title: `Time-travel live store to Action ${scrubberIndex} (${scrubberActionName})`,
        },
        busyAction ? 'Traveling…' : '⏪ Time-Travel Here',
      ),
    ),
  );
}

registerPlugin({
  id: 'kites',
  Sidebar,
  Details,
});
