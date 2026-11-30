const { preact, tags, hooks, ui, registerPlugin } = window.KiteDevTools;
const { h } = preact;
const { div, span, button } = tags;
const { useState, useEffect, useRef } = hooks;
const { PrettyJSON } = ui;

function formatInlinePrimitive(val) {
  if (val === null || val === undefined) return 'null';
  if (typeof val === 'string') {
    if (val === 'ƒ () {}' || val === 'fn') return 'ƒ () {}';
    return val.length > 20 ? `"${val.slice(0, 20)}…"` : `"${val}"`;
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

  let unwrapped = value;
  if (typeof value === 'object' && value !== null && 'Val' in value && 'Set' in value) {
    unwrapped = value.Set ? value.Val : null;
  }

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

function Sidebar(ctx) {
  const stores = Array.isArray(ctx.data) ? ctx.data : [];
  const q = (ctx.searchQuery || '').trim().toLowerCase();

  const visibleStores = q
    ? stores.filter((s) => {
        if (!s) return false;
        const name = (s.name || '').toLowerCase();
        const typeName = (s.typeName || '').toLowerCase();
        const id = (s.id || '').toLowerCase();
        return name.includes(q) || typeName.includes(q) || id.includes(q);
      })
    : stores;

  useEffect(() => {
    if (stores.length === 0) return;
    const exists = ctx.selectedId && stores.some((s) => s && s.id === ctx.selectedId);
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

  return div(
    { class: 'rdt-sidebar-wrap' },
    div(
      { class: 'rdt-tree-list' },
      visibleStores.map((store) => {
        const isSelected = ctx.selectedId === store.id;
        const histCount = Array.isArray(store.history) ? store.history.length : 0;
        const subsCount = typeof store.subscribers === 'number' ? store.subscribers : 0;

        return div(
          {
            key: store.id,
            class: `rdt-tree-row ${isSelected ? 'selected' : ''}`,
            style: { paddingLeft: '10px', justifyContent: 'space-between', gap: '8px' },
            onClick: () => ctx.setSelectedId(store.id),
          },
          div(
            { style: { display: 'flex', alignItems: 'center', gap: '6px', minWidth: 0 } },
            span(
              {
                class: 'rdt-comp-label',
                style: {
                  color: isSelected ? '#ffffff' : '#e2e8f0',
                  fontWeight: isSelected ? 600 : 500,
                },
              },
              store.name || store.id,
            ),
            store.typeName
              ? span(
                  {
                    style: {
                      fontSize: '10.5px',
                      fontWeight: 600,
                      padding: '1px 6px',
                      borderRadius: '4px',
                      backgroundColor: isSelected
                        ? 'rgba(0, 0, 0, 0.35)'
                        : 'rgba(56, 189, 248, 0.18)',
                      color: isSelected ? '#ffffff' : '#bae6fd',
                      border: isSelected
                        ? '1px solid rgba(255, 255, 255, 0.4)'
                        : '1px solid rgba(56, 189, 248, 0.4)',
                    },
                    title: store.typeName,
                  },
                  store.typeName,
                )
              : null,
          ),
          div(
            { style: { display: 'flex', alignItems: 'center', gap: '6px', flexShrink: 0, fontSize: '11px' } },
            span(
              {
                style: {
                  color: isSelected ? 'rgba(255, 255, 255, 0.92)' : '#cbd5e1',
                  fontSize: '11px',
                },
                title: `${subsCount} active subscriber(s)`,
              },
              `subs=${subsCount}`,
            ),
            span(
              {
                style: {
                  fontSize: '10.5px',
                  fontWeight: 600,
                  padding: '1px 6px',
                  borderRadius: '4px',
                  backgroundColor: isSelected
                    ? 'rgba(0, 0, 0, 0.35)'
                    : 'rgba(148, 163, 184, 0.2)',
                  color: isSelected ? '#ffffff' : '#e2e8f0',
                  border: isSelected
                    ? '1px solid rgba(255, 255, 255, 0.35)'
                    : '1px solid rgba(148, 163, 184, 0.38)',
                },
                title: `${histCount} recorded state snapshot(s)`,
              },
              `${histCount}`,
            ),
          ),
        );
      }),
    ),
  );
}

function HistoryEntryRow({ item, storeId, onRevert, busySeq }) {
  const [expanded, setExpanded] = useState(false);
  const isBusy = busySeq === item.seq;

  return div(
    { class: 'rdt-entry-group', style: { borderBottom: '1px solid rgba(128, 128, 128, 0.12)', padding: '3px 0' } },
    div(
      {
        class: 'rdt-rendered-by-row',
        style: { gap: '8px', padding: '2px 0' },
      },
      div(
        {
          class: 'rdt-entry-expandable',
          style: { display: 'flex', alignItems: 'center', gap: '6px', minWidth: 0, flex: 1 },
          onClick: () => setExpanded(!expanded),
          title: 'Click to expand snapshot state',
        },
        span({ class: 'rdt-caret' }, expanded ? '▾' : '▸'),
        span({ class: 'rdt-key-pill' }, `#${item.seq}`),
        span(
          { class: 'rdt-rendered-by-loc', title: item.timestamp },
          formatTimestamp(item.timestamp),
        ),
        span(
          {
            class: 'rdt-inline-preview',
            style: { overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
          },
          formatInlineSummary(item.state),
        ),
      ),
      button(
        {
          type: 'button',
          class: 'rdt-icon-btn',
          disabled: isBusy,
          style: {
            border: '1px solid var(--border-color)',
            padding: '2px 8px',
            fontSize: '11px',
            flexShrink: 0,
          },
          onClick: (e) => {
            e.stopPropagation();
            onRevert(storeId, item.seq);
          },
          title: `Time-travel store back to snapshot #${item.seq}`,
        },
        isBusy ? 'Reverting…' : 'Revert',
      ),
    ),
    expanded
      ? div(
          { style: { paddingLeft: '18px', paddingTop: '4px', paddingBottom: '4px' } },
          renderValueEntries(item.state, 0, 0),
        )
      : null,
  );
}

function Details(ctx) {
  const [showRaw, setShowRaw] = useState(false);
  const [actionError, setActionError] = useState(null);
  const [busyAction, setBusyAction] = useState(null);
  const [busySeq, setBusySeq] = useState(null);

  const stores = Array.isArray(ctx.data) ? ctx.data : [];
  const store =
    (ctx.selectedId ? stores.find((s) => s && s.id === ctx.selectedId) : null) ||
    stores[0] ||
    null;

  if (!store) {
    return div({ class: 'details-empty' }, 'Select a store to inspect');
  }

  const history = Array.isArray(store.history) ? [...store.history].reverse() : [];
  const subsCount = typeof store.subscribers === 'number' ? store.subscribers : 0;

  const runAction = async (action, params, seq = null) => {
    setActionError(null);
    setBusyAction(action);
    setBusySeq(seq);
    try {
      await ctx.dispatch(action, params);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusyAction(null);
      setBusySeq(null);
    }
  };

  return div(
    { class: 'rdt-details-pane' },
    div(
      { class: 'rdt-header-bar' },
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
              backgroundColor: 'rgba(148, 163, 184, 0.18)',
              color: '#e2e8f0',
              border: '1px solid rgba(148, 163, 184, 0.35)',
            },
          },
          `${subsCount} ${subsCount === 1 ? 'subscriber' : 'subscribers'}`,
        ),
      ),
      div(
        { class: 'rdt-header-actions' },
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
            onClick: () => runAction('clear_history', { storeId: store.id }),
            title: 'Clear recorded mutation history',
          },
          '🧹 Clear History',
        ),
        button(
          {
            type: 'button',
            class: `rdt-icon-btn ${showRaw ? 'active' : ''}`,
            onClick: () => setShowRaw(!showRaw),
            title: 'Toggle raw store JSON',
          },
          '<>',
        ),
      ),
    ),

    actionError
      ? div(
          {
            class: 'rdt-section',
            style: { color: '#ef4444', fontSize: '11.5px', padding: '6px 12px' },
          },
          `Action error: ${actionError}`,
        )
      : null,

    showRaw
      ? div(
          { class: 'rdt-sections-scroll' },
          div(
            { class: 'rdt-section' },
            PrettyJSON
              ? h(PrettyJSON, { value: store, title: `Raw Store (${store.name || store.id})` })
              : div({ class: 'raw-data' }, JSON.stringify(store, null, 2)),
          ),
        )
      : div(
          {
            style: {
              display: 'flex',
              flexDirection: 'column',
              flex: 1,
              minHeight: 0,
              overflow: 'hidden',
            },
          },
          // Top pinned sections: Current State & Initial State
          div(
            {
              style: {
                flexShrink: 0,
                maxHeight: '45%',
                overflowY: 'auto',
              },
            },
            // Section 1: Current State
            div(
              { class: 'rdt-section' },
              div(
                { class: 'rdt-section-header' },
                span({ class: 'rdt-section-title' }, 'state'),
                h(CopyButton, { data: store.state, title: 'Copy current state to clipboard' }),
              ),
              div(
                { class: 'rdt-section-body' },
                renderValueEntries(
                  store.state,
                  ctx.expandAllVersion || 0,
                  ctx.collapseAllVersion || 0,
                ),
              ),
            ),

            // Section 2: Initial State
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
          ),

          // Section 3: Mutation History (Scrolls independently inside itself)
          div(
            {
              class: 'rdt-section',
              style: {
                display: 'flex',
                flexDirection: 'column',
                flex: 1,
                minHeight: 0,
                overflow: 'hidden',
                borderBottom: 'none',
              },
            },
            div(
              { class: 'rdt-section-header', style: { flexShrink: 0 } },
              span(
                { class: 'rdt-section-title' },
                `mutation history (${history.length})`,
              ),
              history.length > 0
                ? h(CopyButton, { data: history, title: 'Copy mutation history to clipboard' })
                : null,
            ),
            div(
              {
                class: 'rdt-section-body rdt-rendered-by-list',
                style: {
                  flex: 1,
                  minHeight: 0,
                  overflowY: 'auto',
                  paddingRight: '4px',
                },
              },
              history.length === 0
                ? div({ class: 'rdt-empty-inline' }, 'No mutations recorded yet')
                : history.map((item) =>
                    h(HistoryEntryRow, {
                      key: String(item.seq),
                      item,
                      storeId: store.id,
                      busySeq,
                      onRevert: (id, seq) => runAction('revert', { storeId: id, seq }, seq),
                    }),
                  ),
            ),
          ),
        ),
  );
}

registerPlugin({
  id: 'kites',
  Sidebar,
  Details,
});
