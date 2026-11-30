const { preact, tags, hooks, ui, registerPlugin } = window.KiteDevTools;
const { h } = preact;
const { div, span, button } = tags;
const { useState, useEffect } = hooks;
const { PrettyJSON } = ui;

const STATUS_STYLES = {
  fetching: {
    dot: '#60a5fa',
    backgroundColor: 'rgba(37, 99, 235, 0.28)',
    color: '#bfdbfe',
    borderColor: 'rgba(96, 165, 250, 0.55)',
  },
  success: {
    dot: '#4ade80',
    backgroundColor: 'rgba(22, 163, 74, 0.28)',
    color: '#bbf7d0',
    borderColor: 'rgba(74, 222, 128, 0.55)',
  },
  error: {
    dot: '#f87171',
    backgroundColor: 'rgba(220, 38, 38, 0.3)',
    color: '#fecaca',
    borderColor: 'rgba(248, 113, 113, 0.6)',
  },
  loading: {
    dot: '#fbbf24',
    backgroundColor: 'rgba(217, 119, 6, 0.3)',
    color: '#fde68a',
    borderColor: 'rgba(251, 191, 36, 0.6)',
  },
};

function getEffectiveStatus(q) {
  if (!q) return 'loading';
  if (q.isFetching) return 'fetching';
  if (q.status === 'success') return 'success';
  if (q.status === 'error') return 'error';
  return 'loading';
}

function StatusBadge({ status, selected = false }) {
  const s = STATUS_STYLES[status] || STATUS_STYLES.loading;
  return span(
    {
      class: 'badge',
      style: {
        display: 'inline-flex',
        alignItems: 'center',
        gap: '5px',
        backgroundColor: selected ? 'rgba(0, 0, 0, 0.38)' : s.backgroundColor,
        color: selected ? '#ffffff' : s.color,
        border: `1px solid ${selected ? 'rgba(255, 255, 255, 0.45)' : s.borderColor}`,
        padding: '1px 7px',
        fontSize: '10.5px',
        fontWeight: 600,
        lineHeight: '15px',
        borderRadius: '4px',
        flexShrink: 0,
      },
    },
    span({
      style: {
        width: '6px',
        height: '6px',
        borderRadius: '50%',
        backgroundColor: s.dot,
        flexShrink: 0,
      },
    }),
    status,
  );
}

function formatInlinePrimitive(val) {
  if (val === null || val === undefined) return 'null';
  if (typeof val === 'string') {
    return val.length > 24 ? `"${val.slice(0, 24)}…"` : `"${val}"`;
  }
  if (typeof val === 'object') {
    return Array.isArray(val) ? '[…]' : '{…}';
  }
  return String(val);
}

function formatInlineSummary(val) {
  if (val === null || val === undefined) return 'null';
  if (typeof val !== 'object') return formatInlinePrimitive(val);
  if (Array.isArray(val)) {
    if (val.length === 0) return '[]';
    const preview = val.slice(0, 3).map(formatInlinePrimitive).join(', ');
    return `[${preview}${val.length > 3 ? ', …' : ''}]`;
  }
  const keys = Object.keys(val);
  if (keys.length === 0) return '{}';
  const pairs = keys.slice(0, 2).map((k) => `${k}: ${formatInlinePrimitive(val[k])}`);
  return `{${pairs.join(', ')}${keys.length > 2 ? ', …' : ''}}`;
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
    return span({ class: 'rdt-val-string' }, `"${val}"`);
  }
  return span({ class: 'rdt-val-text' }, String(val));
}

function DataEntry({ label, value, depth = 0 }) {
  const [expanded, setExpanded] = useState(depth < 1);

  const isExpandable =
    typeof value === 'object' &&
    value !== null &&
    (Array.isArray(value) ? value.length > 0 : Object.keys(value).length > 0);

  if (!isExpandable) {
    let valueNode;
    if (typeof value === 'object' && value !== null) {
      valueNode = span({ class: 'rdt-val-bracket' }, Array.isArray(value) ? '[]' : '{}');
    } else {
      valueNode = renderValueToken(value);
    }

    return div(
      { class: 'rdt-entry-row', style: { paddingLeft: `${depth * 14}px` } },
      span({ class: 'rdt-caret rdt-caret-hidden' }, '▸'),
      span({ class: 'rdt-prop-name' }, label),
      span({ class: 'rdt-colon' }, ': '),
      valueNode,
    );
  }

  const entries = Array.isArray(value)
    ? value.map((v, i) => [String(i), v])
    : Object.entries(value);

  return div(
    { class: 'rdt-entry-group' },
    div(
      {
        class: 'rdt-entry-row rdt-entry-expandable',
        style: { paddingLeft: `${depth * 14}px` },
        onClick: () => setExpanded(!expanded),
      },
      span({ class: 'rdt-caret' }, expanded ? '▾' : '▸'),
      span({ class: 'rdt-prop-name' }, label),
      span({ class: 'rdt-colon' }, ': '),
      !expanded
        ? span({ class: 'rdt-inline-preview' }, formatInlineSummary(value))
        : span({ class: 'rdt-val-bracket' }, Array.isArray(value) ? '[' : '{'),
    ),
    expanded
      ? div(
          { class: 'rdt-entry-children' },
          entries.map(([k, v]) =>
            h(DataEntry, {
              key: k,
              label: k,
              value: v,
              depth: depth + 1,
            }),
          ),
        )
      : null,
  );
}

function CopyButton({ data, title }) {
  const [copied, setCopied] = useState(false);
  const onCopy = (e) => {
    e.stopPropagation();
    try {
      const text = typeof data === 'string' ? data : JSON.stringify(data, null, 2);
      navigator.clipboard?.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1200);
    } catch {
      // ignore clipboard errors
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

function renderDataExplorer(q) {
  if (!q.hasData) {
    return div({ class: 'rdt-empty-inline' }, 'No data');
  }
  const data = q.data;
  if (typeof data === 'object' && data !== null && !Array.isArray(data)) {
    const entries = Object.entries(data);
    if (entries.length === 0) {
      return h(DataEntry, { label: 'data', value: {} });
    }
    return entries.map(([k, v]) =>
      h(DataEntry, {
        key: k,
        label: k,
        value: v,
      }),
    );
  }
  return h(DataEntry, { label: 'data', value: data });
}

function Sidebar(ctx) {
  const queries = Array.isArray(ctx.data) ? ctx.data : [];
  const search = (ctx.searchQuery || '').trim().toLowerCase();

  const filtered = search
    ? queries.filter((item) => {
        const key = (item.key || '').toLowerCase();
        const status = (item.status || '').toLowerCase();
        const eff = getEffectiveStatus(item).toLowerCase();
        return key.includes(search) || status.includes(search) || eff.includes(search);
      })
    : queries;

  const keysSignature = filtered.map((item) => item.id || item.key).join('\0');
  useEffect(() => {
    if (filtered.length === 0) return;
    const exists =
      ctx.selectedId && filtered.some((item) => (item.id || item.key) === ctx.selectedId);
    if (!exists && ctx.setSelectedId) {
      ctx.setSelectedId(filtered[0].id || filtered[0].key);
    }
  }, [ctx.selectedId, keysSignature]);

  if (queries.length === 0) {
    return div({ class: 'empty-msg' }, 'No queries found');
  }

  if (filtered.length === 0) {
    return div({ class: 'empty-msg' }, `No queries match "${(ctx.searchQuery || '').trim()}"`);
  }

  return div(
    { class: 'rdt-sidebar-wrap' },
    div(
      { class: 'rdt-tree-list' },
      filtered.map((q) => {
        const rowId = q.id || q.key;
        const isSelected = ctx.selectedId === rowId;
        const effStatus = getEffectiveStatus(q);
        return div(
          {
            key: rowId,
            class: `rdt-tree-row ${isSelected ? 'selected' : ''}`,
            style: { paddingLeft: '10px', gap: '6px' },
            onClick: () => ctx.setSelectedId && ctx.setSelectedId(rowId),
          },
          h(StatusBadge, { status: effStatus, selected: isSelected }),
          span(
            {
              class: 'rdt-comp-label',
              style: {
                flex: 1,
                overflow: 'hidden',
                textOverflow: 'ellipsis',
                color: isSelected ? '#ffffff' : '#e2e8f0',
                fontWeight: isSelected ? 600 : 500,
              },
              title: q.key,
            },
            q.key,
          ),
          span(
            {
              style: {
                flexShrink: 0,
                fontSize: '10.5px',
                fontWeight: 600,
                padding: '1px 6px',
                borderRadius: '4px',
                backgroundColor: isSelected ? 'rgba(0, 0, 0, 0.35)' : 'rgba(148, 163, 184, 0.18)',
                color: isSelected ? '#ffffff' : '#cbd5e1',
                border: isSelected
                  ? '1px solid rgba(255, 255, 255, 0.35)'
                  : '1px solid rgba(148, 163, 184, 0.35)',
              },
              title: `${q.subscribers ?? 0} subscriber(s)`,
            },
            `${q.subscribers ?? 0}n`,
          ),
        );
      }),
    ),
  );
}

function Details(ctx) {
  const [showRaw, setShowRaw] = useState(false);
  const [actionError, setActionError] = useState(null);
  const [pendingAction, setPendingAction] = useState(null);

  const queries = Array.isArray(ctx.data) ? ctx.data : [];
  const q =
    (ctx.selectedId ? queries.find((item) => (item.id || item.key) === ctx.selectedId) : null) ||
    queries[0] ||
    null;

  useEffect(() => {
    setActionError(null);
  }, [q ? q.id || q.key : null]);

  if (!q) {
    return div({ class: 'details-empty' }, 'Select a query to inspect');
  }

  const effStatus = getEffectiveStatus(q);

  const runAction = async (action) => {
    if (!ctx.dispatch || pendingAction) return;
    setActionError(null);
    setPendingAction(action);
    try {
      await ctx.dispatch(action, { id: q.id || q.key, key: q.key });
    } catch (err) {
      setActionError(err && err.message ? err.message : String(err));
    } finally {
      setPendingAction(null);
    }
  };

  return div(
    { class: 'rdt-details-pane' },
    div(
      { class: 'rdt-header-bar' },
      div(
        { class: 'rdt-header-title', style: { minWidth: 0, overflow: 'hidden' } },
        span(
          {
            class: 'rdt-header-comp-name',
            style: { overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
            title: q.key,
          },
          q.key,
        ),
        h(StatusBadge, { status: effStatus }),
      ),
      div(
        { class: 'rdt-header-actions' },
        button(
          {
            type: 'button',
            class: 'rdt-icon-btn',
            disabled: Boolean(pendingAction),
            onClick: () => runAction('refetch'),
            title: 'Refetch query',
          },
          '⟳ Refetch',
        ),
        button(
          {
            type: 'button',
            class: 'rdt-icon-btn',
            disabled: Boolean(pendingAction),
            onClick: () => runAction('invalidate'),
            title: 'Invalidate query',
          },
          '⚡ Invalidate',
        ),
        button(
          {
            type: 'button',
            class: 'rdt-icon-btn',
            disabled: Boolean(pendingAction),
            onClick: () => runAction('cancel'),
            title: 'Cancel in-flight fetch',
          },
          '✕ Cancel',
        ),
        button(
          {
            type: 'button',
            class: 'rdt-icon-btn',
            disabled: Boolean(pendingAction),
            onClick: () => runAction('remove'),
            title: 'Remove query from cache',
          },
          '🗑 Remove',
        ),
        button(
          {
            type: 'button',
            class: `rdt-icon-btn ${showRaw ? 'active' : ''}`,
            onClick: () => setShowRaw(!showRaw),
            title: 'Toggle raw query JSON',
          },
          '<>',
        ),
      ),
    ),
    actionError
      ? div(
          {
            class: 'rdt-section',
            style: { color: '#ef4444', backgroundColor: 'rgba(239, 68, 68, 0.08)' },
          },
          `Action failed: ${actionError}`,
        )
      : null,
    showRaw
      ? div(
          { class: 'rdt-section', style: { flex: 1, overflowY: 'auto' } },
          PrettyJSON
            ? h(PrettyJSON, { value: q, title: `Raw Query (${q.key})` })
            : div({ class: 'raw-data' }, JSON.stringify(q, null, 2)),
        )
      : div(
          { class: 'rdt-sections-scroll' },
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'query details'),
            ),
            div(
              { class: 'rdt-section-body' },
              h(DataEntry, { label: 'key', value: q.key }),
              h(DataEntry, { label: 'status', value: q.status }),
              h(DataEntry, { label: 'isFetching', value: Boolean(q.isFetching) }),
              h(DataEntry, { label: 'subscribers', value: q.subscribers ?? 0 }),
              h(DataEntry, { label: 'version', value: q.version ?? 0 }),
              h(DataEntry, { label: 'updatedAt', value: q.updatedAt || '—' }),
            ),
          ),
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'data'),
              q.hasData
                ? h(CopyButton, { data: q.data, title: 'Copy data to clipboard' })
                : null,
            ),
            div({ class: 'rdt-section-body' }, renderDataExplorer(q)),
          ),
          q.error
            ? div(
                { class: 'rdt-section' },
                div(
                  { class: 'rdt-section-header' },
                  span({ class: 'rdt-section-title' }, 'error'),
                  h(CopyButton, { data: q.error, title: 'Copy error to clipboard' }),
                ),
                div(
                  {
                    class: 'rdt-section-body',
                    style: {
                      color: '#ef4444',
                      whiteSpace: 'pre-wrap',
                      wordBreak: 'break-word',
                      paddingLeft: '14px',
                    },
                  },
                  q.error,
                ),
              )
            : null,
        ),
  );
}

registerPlugin({
  id: 'wind',
  Sidebar,
  Details,
});
