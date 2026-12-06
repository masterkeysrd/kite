const { preact, tags, hooks, ui, registerPlugin } = window.KiteDevTools;
const { h } = preact;
const { div, span, button, pre } = tags;
const { useState, useEffect, useMemo } = hooks;
const { PrettyJSON } = ui;

const SOURCE_STYLES = {
  static: {
    dot: '#4ade80',
    backgroundColor: 'rgba(22, 163, 74, 0.26)',
    color: '#bbf7d0',
    borderColor: 'rgba(74, 222, 128, 0.5)',
  },
  println: {
    dot: '#60a5fa',
    backgroundColor: 'rgba(37, 99, 235, 0.26)',
    color: '#bfdbfe',
    borderColor: 'rgba(96, 165, 250, 0.5)',
  },
  log: {
    dot: '#fbbf24',
    backgroundColor: 'rgba(217, 119, 6, 0.28)',
    color: '#fde68a',
    borderColor: 'rgba(251, 191, 36, 0.55)',
  },
  insert: {
    dot: '#c084fc',
    backgroundColor: 'rgba(147, 51, 234, 0.26)',
    color: '#e9d5ff',
    borderColor: 'rgba(192, 132, 252, 0.5)',
  },
};

function getSourceStyle(source) {
  return (
    SOURCE_STYLES[source] || {
      dot: '#94a3b8',
      backgroundColor: 'rgba(100, 116, 139, 0.26)',
      color: '#cbd5e1',
      borderColor: 'rgba(148, 163, 184, 0.45)',
    }
  );
}

function getStatusInfo(data) {
  if (data && data.exiting) {
    return {
      label: 'exiting',
      dot: '#fbbf24',
      backgroundColor: 'rgba(217, 119, 6, 0.28)',
      color: '#fde68a',
      borderColor: 'rgba(251, 191, 36, 0.55)',
    };
  }
  if (data && data.running) {
    return {
      label: 'running',
      dot: '#4ade80',
      backgroundColor: 'rgba(22, 163, 74, 0.26)',
      color: '#bbf7d0',
      borderColor: 'rgba(74, 222, 128, 0.5)',
    };
  }
  return {
    label: 'idle',
    dot: '#94a3b8',
    backgroundColor: 'rgba(100, 116, 139, 0.24)',
    color: '#cbd5e1',
    borderColor: 'rgba(148, 163, 184, 0.45)',
  };
}

function PillBadge({ label, styleSpec, selected = false }) {
  return span(
    {
      class: 'badge',
      style: {
        display: 'inline-flex',
        alignItems: 'center',
        gap: '5px',
        backgroundColor: selected ? 'rgba(0, 0, 0, 0.38)' : styleSpec.backgroundColor,
        color: selected ? '#ffffff' : styleSpec.color,
        border: `1px solid ${selected ? 'rgba(255, 255, 255, 0.45)' : styleSpec.borderColor}`,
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
        backgroundColor: styleSpec.dot,
        flexShrink: 0,
      },
    }),
    label,
  );
}

function CopyButton({ text, title }) {
  const [copied, setCopied] = useState(false);
  const onCopy = (e) => {
    e.stopPropagation();
    try {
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

function findNodeUniqueIdByKey(node, targetKey) {
  if (!node || !targetKey) return null;
  if (node.key === targetKey) {
    const kind = node.kind || 'unknown';
    const name = node.name || 'unnamed';
    const id = node.id || '';
    const x = node.rect?.Origin?.X ?? 0;
    const y = node.rect?.Origin?.Y ?? 0;
    return `${kind}:${name}:${id}:${x},${y}`;
  }
  if (Array.isArray(node.children)) {
    for (const child of node.children) {
      const found = findNodeUniqueIdByKey(child, targetKey);
      if (found) return found;
    }
  }
  return null;
}

function resolveLiveRootTarget(data, payload) {
  if (!data) return null;
  if (data.containerDomId) return data.containerDomId;
  if (data.containerKey && payload && payload.dom) {
    return findNodeUniqueIdByKey(payload.dom, data.containerKey);
  }
  return null;
}

function entryId(entry) {
  return `flush-${entry.seq}`;
}

function formatShortTime(ts) {
  if (!ts) return '—';
  try {
    const d = new Date(ts);
    if (Number.isNaN(d.getTime())) return ts;
    return d.toLocaleTimeString([], {
      hour12: false,
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  } catch {
    return ts;
  }
}

function MetricCell({ label, value }) {
  return div(
    {
      style: {
        display: 'flex',
        flexDirection: 'column',
        gap: '1px',
        padding: '4px 7px',
        borderRadius: '4px',
        backgroundColor: 'rgba(148, 163, 184, 0.08)',
        border: '1px solid rgba(148, 163, 184, 0.16)',
        minWidth: 0,
      },
    },
    span(
      {
        style: {
          fontSize: '9.5px',
          textTransform: 'uppercase',
          letterSpacing: '0.04em',
          color: '#94a3b8',
        },
      },
      label,
    ),
    span(
      {
        style: {
          fontSize: '12px',
          fontWeight: 600,
          color: '#e2e8f0',
          fontVariantNumeric: 'tabular-nums',
        },
      },
      value,
    ),
  );
}

function Sidebar(ctx) {
  const [sourceFilter, setSourceFilter] = useState('all');
  const [clearing, setClearing] = useState(false);

  const data = ctx.data && typeof ctx.data === 'object' ? ctx.data : {};
  const rawEntries = Array.isArray(data.entries) ? data.entries : [];
  const entries = useMemo(() => [...rawEntries].reverse(), [rawEntries]);
  const search = (ctx.searchQuery || '').trim().toLowerCase();

  const filtered = useMemo(() => {
    return entries.filter((item) => {
      if (sourceFilter !== 'all' && item.source !== sourceFilter) {
        return false;
      }
      if (!search) return true;
      const src = (item.source || '').toLowerCase();
      const seqStr = `#${item.seq}`;
      const text = Array.isArray(item.lines) ? item.lines.join('\n').toLowerCase() : '';
      return src.includes(search) || seqStr.includes(search) || text.includes(search);
    });
  }, [entries, sourceFilter, search]);

  const idsSig = filtered.map(entryId).join('\0');
  useEffect(() => {
    if (filtered.length === 0) return;
    const exists = ctx.selectedId && filtered.some((item) => entryId(item) === ctx.selectedId);
    if (!exists && ctx.setSelectedId) {
      ctx.setSelectedId(entryId(filtered[0]));
    }
  }, [ctx.selectedId, idsSig]);

  const statusInfo = getStatusInfo(data);
  const liveRootTarget = resolveLiveRootTarget(data, ctx.payload);

  const onClear = async () => {
    if (!ctx.dispatch || clearing) return;
    setClearing(true);
    try {
      await ctx.dispatch('clear');
      if (ctx.setSelectedId) {
        ctx.setSelectedId(null);
      }
    } finally {
      setClearing(false);
    }
  };

  const sources = ['all', 'static', 'println', 'log', 'insert'];

  return div(
    { class: 'rdt-sidebar-wrap' },
    // Top metrics summary card
    div(
      {
        style: {
          padding: '8px 10px',
          borderBottom: '1px solid rgba(148, 163, 184, 0.18)',
          display: 'flex',
          flexDirection: 'column',
          gap: '7px',
        },
      },
      div(
        {
          style: {
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: '6px',
            flexWrap: 'wrap',
          },
        },
        div(
          { style: { display: 'flex', alignItems: 'center', gap: '6px' } },
          h(PillBadge, { label: statusInfo.label, styleSpec: statusInfo }),
          data.interceptLog
            ? span(
                {
                  style: {
                    fontSize: '10px',
                    padding: '1px 5px',
                    borderRadius: '4px',
                    backgroundColor: 'rgba(251, 191, 36, 0.14)',
                    color: '#fde68a',
                    border: '1px solid rgba(251, 191, 36, 0.35)',
                  },
                },
                'log intercept',
              )
            : null,
        ),
        div(
          { style: { display: 'flex', alignItems: 'center', gap: '5px' } },
          liveRootTarget && ctx.jumpToDOM
            ? button(
                {
                  type: 'button',
                  class: 'rdt-icon-btn',
                  onClick: () => ctx.jumpToDOM(liveRootTarget),
                  title: 'Inspect live inline root element in DOM tab',
                },
                'Inspect Live Root',
              )
            : null,
          button(
            {
              type: 'button',
              class: 'rdt-icon-btn',
              disabled: clearing || rawEntries.length === 0,
              onClick: onClear,
              title: 'Clear captured scrollback history in DevTools',
            },
            'Clear',
          ),
        ),
      ),
      div(
        {
          style: {
            display: 'grid',
            gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
            gap: '5px',
          },
        },
        h(MetricCell, { label: 'Live Height', value: `${data.liveHeight ?? 0} rows` }),
        h(MetricCell, { label: 'Viewport', value: `${data.viewportWidth ?? 0} cols` }),
        h(MetricCell, { label: 'Scrollback', value: `${data.totalLines ?? 0} lines` }),
      ),
      div(
        {
          style: {
            display: 'flex',
            alignItems: 'center',
            gap: '4px',
            flexWrap: 'wrap',
          },
        },
        sources.map((src) =>
          button(
            {
              key: src,
              type: 'button',
              class: `rdt-icon-btn ${sourceFilter === src ? 'active' : ''}`,
              style: { fontSize: '10.5px', padding: '1px 6px' },
              onClick: () => setSourceFilter(src),
            },
            src,
          ),
        ),
        span(
          {
            style: {
              marginLeft: 'auto',
              fontSize: '10.5px',
              color: '#94a3b8',
              fontVariantNumeric: 'tabular-nums',
            },
          },
          `${filtered.length}/${rawEntries.length}`,
        ),
      ),
    ),

    // Scrollback flush list
    rawEntries.length === 0
      ? div({ class: 'empty-msg' }, 'No scrollback flushes captured yet')
      : filtered.length === 0
        ? div(
            { class: 'empty-msg' },
            search
              ? `No flushes match "${(ctx.searchQuery || '').trim()}"`
              : `No "${sourceFilter}" flushes`,
          )
        : div(
            { class: 'rdt-tree-list' },
            filtered.map((item) => {
              const id = entryId(item);
              const isSelected = ctx.selectedId === id;
              const preview =
                Array.isArray(item.lines) && item.lines.length > 0
                  ? item.lines[0]
                  : '(empty)';
              return div(
                {
                  key: id,
                  class: `rdt-tree-row ${isSelected ? 'selected' : ''}`,
                  style: { paddingLeft: '10px', gap: '6px' },
                  onClick: () => ctx.setSelectedId && ctx.setSelectedId(id),
                },
                span(
                  {
                    style: {
                      fontSize: '10.5px',
                      color: isSelected ? 'rgba(255, 255, 255, 0.85)' : '#94a3b8',
                      fontVariantNumeric: 'tabular-nums',
                      flexShrink: 0,
                    },
                  },
                  `#${item.seq}`,
                ),
                h(PillBadge, {
                  label: item.source || 'static',
                  styleSpec: getSourceStyle(item.source),
                  selected: isSelected,
                }),
                span(
                  {
                    class: 'rdt-comp-label',
                    style: {
                      flex: 1,
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                      color: isSelected ? '#ffffff' : '#e2e8f0',
                      fontWeight: isSelected ? 600 : 400,
                    },
                    title: preview,
                  },
                  preview,
                ),
                span(
                  {
                    style: {
                      flexShrink: 0,
                      fontSize: '10.5px',
                      fontWeight: 600,
                      padding: '1px 5px',
                      borderRadius: '4px',
                      backgroundColor: isSelected
                        ? 'rgba(0, 0, 0, 0.35)'
                        : 'rgba(148, 163, 184, 0.16)',
                      color: isSelected ? '#ffffff' : '#cbd5e1',
                    },
                    title: `${item.lineCount ?? 0} line(s)`,
                  },
                  `${item.lineCount ?? 0}L`,
                ),
              );
            }),
          ),
  );
}

function MetaRow({ label, value }) {
  return div(
    { class: 'rdt-entry-row' },
    span({ class: 'rdt-caret rdt-caret-hidden' }, '▸'),
    span({ class: 'rdt-prop-name' }, label),
    span({ class: 'rdt-colon' }, ': '),
    span(
      {
        class:
          typeof value === 'number'
            ? 'rdt-val-number'
            : typeof value === 'boolean'
              ? 'rdt-val-bool'
              : 'rdt-val-string',
      },
      typeof value === 'string' ? `"${value}"` : String(value),
    ),
  );
}

function Details(ctx) {
  const [showRaw, setShowRaw] = useState(false);

  const data = ctx.data && typeof ctx.data === 'object' ? ctx.data : {};
  const entries = Array.isArray(data.entries) ? data.entries : [];
  const selected =
    (ctx.selectedId ? entries.find((item) => entryId(item) === ctx.selectedId) : null) ||
    entries[entries.length - 1] ||
    null;

  if (!selected) {
    return div(
      { class: 'rdt-details-pane' },
      div(
        { class: 'details-empty' },
        'Emit output via <Static>, Println, or LogWriter to inspect scrollback flushes',
      ),
    );
  }

  const lines = Array.isArray(selected.lines) ? selected.lines : [];
  const joinedLines = lines.join('\n');

  return div(
    { class: 'rdt-details-pane' },
    div(
      { class: 'rdt-header-bar' },
      div(
        { class: 'rdt-header-title', style: { minWidth: 0, overflow: 'hidden', gap: '8px' } },
        span({ class: 'rdt-header-comp-name' }, `Flush #${selected.seq}`),
        h(PillBadge, {
          label: selected.source || 'static',
          styleSpec: getSourceStyle(selected.source),
        }),
        span(
          {
            style: {
              fontSize: '11px',
              color: '#94a3b8',
              fontVariantNumeric: 'tabular-nums',
            },
          },
          `${selected.lineCount ?? lines.length} line${(selected.lineCount ?? lines.length) === 1 ? '' : 's'}`,
        ),
      ),
      div(
        { class: 'rdt-header-actions' },
        h(CopyButton, { text: joinedLines, title: 'Copy flushed lines' }),
        button(
          {
            type: 'button',
            class: `rdt-icon-btn ${showRaw ? 'active' : ''}`,
            onClick: () => setShowRaw(!showRaw),
            title: 'Toggle raw flush JSON',
          },
          '<>',
        ),
      ),
    ),
    showRaw
      ? div(
          { class: 'rdt-section', style: { flex: 1, overflowY: 'auto' } },
          PrettyJSON
            ? h(PrettyJSON, { value: selected, title: `Raw Flush (#${selected.seq})` })
            : pre({ class: 'raw-data' }, JSON.stringify(selected, null, 2)),
        )
      : div(
          { class: 'rdt-sections-scroll' },
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'flush metadata'),
            ),
            div(
              { class: 'rdt-section-body' },
              h(MetaRow, { label: 'seq', value: selected.seq }),
              h(MetaRow, { label: 'source', value: selected.source || 'static' }),
              h(MetaRow, { label: 'lineCount', value: selected.lineCount ?? lines.length }),
              h(MetaRow, { label: 'time', value: selected.time || '—' }),
              h(MetaRow, { label: 'localTime', value: formatShortTime(selected.time) }),
            ),
          ),
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'rendered lines'),
              h(CopyButton, { text: joinedLines, title: 'Copy lines to clipboard' }),
            ),
            div(
              {
                class: 'rdt-section-body',
                style: {
                  fontFamily: 'var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace)',
                  fontSize: '12px',
                  lineHeight: '1.5',
                  padding: '6px 10px',
                },
              },
              lines.length === 0
                ? div({ class: 'rdt-empty-inline' }, '(no lines)')
                : lines.map((line, idx) =>
                    div(
                      {
                        key: String(idx),
                        style: {
                          display: 'flex',
                          gap: '10px',
                          alignItems: 'baseline',
                          padding: '1px 0',
                        },
                      },
                      span(
                        {
                          style: {
                            color: '#64748b',
                            userSelect: 'none',
                            minWidth: '24px',
                            textAlign: 'right',
                            fontVariantNumeric: 'tabular-nums',
                            flexShrink: 0,
                          },
                        },
                        String(idx + 1),
                      ),
                      span(
                        {
                          style: {
                            whiteSpace: 'pre-wrap',
                            wordBreak: 'break-word',
                            color: '#e2e8f0',
                          },
                        },
                        line === '' ? ' ' : line,
                      ),
                    ),
                  ),
            ),
          ),
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'session summary'),
            ),
            div(
              { class: 'rdt-section-body' },
              h(MetaRow, { label: 'running', value: Boolean(data.running) }),
              h(MetaRow, { label: 'exiting', value: Boolean(data.exiting) }),
              h(MetaRow, { label: 'liveHeight', value: data.liveHeight ?? 0 }),
              h(MetaRow, { label: 'viewportWidth', value: data.viewportWidth ?? 0 }),
              h(MetaRow, { label: 'totalFlushes', value: data.totalFlushes ?? 0 }),
              h(MetaRow, { label: 'totalLines', value: data.totalLines ?? 0 }),
            ),
          ),
        ),
  );
}

registerPlugin({
  id: 'trail',
  Sidebar,
  Details,
});
