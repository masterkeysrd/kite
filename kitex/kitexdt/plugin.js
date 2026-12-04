const { preact, tags, hooks, ui, registerPlugin } = window.KiteDevTools;
const { h } = preact;
const { div, span, button } = tags;
const { useState, useEffect, useRef } = hooks;
const { PrettyJSON } = ui;

function isComponentNode(node) {
  if (!node) return false;
  if (node.kind) {
    return node.kind === 'component' || node.kind === 'provider';
  }
  return Array.isArray(node.hooks) || Boolean(node.declFile);
}

function isEmptyOrHiddenHostNode(node) {
  if (!node) return true;
  if (node.name === '#empty') return true;
  if (node.name === '#text') {
    return typeof node.props !== 'string' || node.props.trim() === '';
  }
  return false;
}

function collectVisibleChildren(node, showHostNodes) {
  if (!node || !Array.isArray(node.children)) return [];
  if (showHostNodes) {
    return node.children.filter((c) => !isEmptyOrHiddenHostNode(c));
  }

  const out = [];
  for (const child of node.children) {
    if (!child) continue;
    if (isComponentNode(child)) {
      out.push(child);
    } else {
      out.push(...collectVisibleChildren(child, false));
    }
  }
  return out;
}

function collectVisibleRoots(roots, showHostNodes) {
  if (!Array.isArray(roots)) return [];
  if (showHostNodes) {
    return roots.filter((r) => !isEmptyOrHiddenHostNode(r));
  }

  const out = [];
  for (const root of roots) {
    if (!root) continue;
    if (isComponentNode(root)) {
      out.push(root);
    } else {
      out.push(...collectVisibleChildren(root, false));
    }
  }
  return out.length > 0 ? out : roots.filter(Boolean);
}

function findNodeWithAncestors(nodes, targetId, ancestors = []) {
  if (!Array.isArray(nodes)) return null;
  for (const node of nodes) {
    if (!node) continue;
    if (node.uniqueId === targetId) {
      return { node, ancestors };
    }
    if (Array.isArray(node.children) && node.children.length > 0) {
      const nextAncestors = isComponentNode(node) ? [node, ...ancestors] : ancestors;
      const found = findNodeWithAncestors(node.children, targetId, nextAncestors);
      if (found) return found;
    }
  }
  return null;
}

function getFileBasename(path) {
  if (!path) return '';
  const parts = path.split('/');
  return parts[parts.length - 1];
}

function nodeSelfMatches(node, q) {
  if (!q) return true;
  if (!node) return false;
  const name = (node.name || '').toLowerCase();
  const key = (node.key || '').toLowerCase();
  const domId = (node.domId || '').toLowerCase();
  const text = node.name === '#text' && typeof node.props === 'string' ? node.props.toLowerCase() : '';
  return (
    name.includes(q) ||
    key.includes(q) ||
    `key=${key}`.includes(q) ||
    domId.includes(q) ||
    `#${domId}`.includes(q) ||
    (text && text.includes(q))
  );
}

function nodeSubtreeMatches(node, q, showHostNodes) {
  if (!q) return true;
  if (!node) return false;
  if (nodeSelfMatches(node, q)) return true;
  const children = collectVisibleChildren(node, showHostNodes);
  return children.some((c) => nodeSubtreeMatches(c, q, showHostNodes));
}

function formatInlineSummary(val) {
  if (val === null || val === undefined) return 'null';
  if (typeof val === 'string') {
    if (val === 'ƒ () {}' || val === 'fn') return 'ƒ () {}';
    return `"${val}"`;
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
  const pairs = keys.slice(0, 2).map((k) => `${k}: ${formatInlinePrimitive(val[k])}`);
  return `{${pairs.join(', ')}${keys.length > 2 ? ', …' : ''}}`;
}

function formatInlinePrimitive(val) {
  if (val === null || val === undefined) return 'null';
  if (typeof val === 'string') {
    if (val === 'ƒ () {}' || val === 'fn') return 'ƒ () {}';
    return val.length > 16 ? `"${val.slice(0, 16)}…"` : `"${val}"`;
  }
  if (typeof val === 'object') {
    return Array.isArray(val) ? `[…]` : `{…}`;
  }
  return String(val);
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

function InspectorEntry({ labelNode, value, depth = 0 }) {
  const [expanded, setExpanded] = useState(false);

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
        : span({ class: 'rdt-val-bracket' }, Array.isArray(unwrapped) ? `[` : `{`),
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
            }),
          ),
        )
      : null,
  );
}

function TreeNode({
  node,
  selectedId,
  onSelect,
  depth,
  query,
  showHostNodes,
  expandAllVersion,
  collapseAllVersion,
}) {
  const [expanded, setExpanded] = useState(
    expandAllVersion === 0 ? depth < 4 : expandAllVersion > collapseAllVersion || depth === 0,
  );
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
      if (collapseAllVersion > 0) setExpanded(depth === 0);
    }
  }, [collapseAllVersion, depth]);

  const id = node.uniqueId;
  const isSelected = selectedId === id;
  const allChildren = collectVisibleChildren(node, showHostNodes);
  const selfMatched = nodeSelfMatches(node, query);
  const visibleChildren =
    query && !selfMatched
      ? allChildren.filter((c) => nodeSubtreeMatches(c, query, showHostNodes))
      : allChildren;
  const hasChildren = visibleChildren.length > 0;
  const isOpen = query ? true : expanded;
  const isComp = isComponentNode(node);
  const isTextNode = !isComp && node.name === '#text';
  const textPreview = isTextNode && typeof node.props === 'string' ? node.props : '';

  return div(
    { class: 'rdt-tree-node' },
    div(
      {
        class: `rdt-tree-row ${isSelected ? 'selected' : ''}`,
        style: { paddingLeft: `${8 + depth * 14}px` },
        onClick: () => onSelect(id),
      },
      span(
        {
          class: `rdt-tree-caret ${hasChildren ? '' : 'hidden'}`,
          onClick: (e) => {
            e.stopPropagation();
            setExpanded(!isOpen);
          },
        },
        hasChildren ? (isOpen ? '▾' : '▸') : '',
      ),
      span(
        { class: isComp ? 'rdt-comp-label' : 'rdt-host-label' },
        isComp ? node.name || 'Component' : isTextNode ? '#text' : `<${node.name || 'node'}>`,
      ),
      isTextNode && textPreview
        ? span({ class: 'text-preview', title: textPreview }, `"${textPreview}"`)
        : null,
      node.key
        ? span(
            { class: 'rdt-inline-key' },
            span({ class: 'rdt-key-attr' }, 'key='),
            span({ class: 'rdt-key-val' }, `"${node.key}"`),
          )
        : null,
      node.domId ? span({ class: 'badge badge-id' }, `#${node.domId}`) : null,
    ),
    isOpen && hasChildren
      ? div(
          { class: 'rdt-tree-children' },
          visibleChildren.map((child) =>
            h(TreeNode, {
              key: child.uniqueId,
              node: child,
              selectedId,
              onSelect,
              depth: depth + 1,
              query,
              showHostNodes,
              expandAllVersion,
              collapseAllVersion,
            }),
          ),
        )
      : null,
  );
}

function Sidebar(ctx) {
  const [showHostNodes, setShowHostNodes] = useState(false);
  const rawRoots = Array.isArray(ctx.data) ? ctx.data : [];
  const roots = collectVisibleRoots(rawRoots, showHostNodes);

  if (roots.length === 0) {
    return div({ class: 'empty-msg' }, 'No components found');
  }

  const q = (ctx.searchQuery || '').trim().toLowerCase();
  const visibleRoots = q
    ? roots.filter((r) => nodeSubtreeMatches(r, q, showHostNodes))
    : roots;

  return div(
    { class: 'rdt-sidebar-wrap' },
    div(
      { class: 'rdt-mode-bar' },
      div(
        { class: 'rdt-segmented-pill', role: 'group', 'aria-label': 'Tree node visibility' },
        button(
          {
            type: 'button',
            class: 'rdt-seg-btn',
            'aria-pressed': !showHostNodes,
            onClick: () => setShowHostNodes(false),
            title: 'Show Kitex components only',
          },
          'Components',
        ),
        button(
          {
            type: 'button',
            class: 'rdt-seg-btn',
            'aria-pressed': showHostNodes,
            onClick: () => setShowHostNodes(true),
            title: 'Show components and host DOM nodes',
          },
          'All Nodes',
        ),
      ),
    ),
    visibleRoots.length === 0
      ? div({ class: 'empty-msg' }, `No components match "${(ctx.searchQuery || '').trim()}"`)
      : div(
          { class: 'rdt-tree-list' },
          visibleRoots.map((node) =>
            h(TreeNode, {
              key: node.uniqueId,
              node,
              selectedId: ctx.selectedId,
              onSelect: ctx.setSelectedId,
              depth: 0,
              query: q,
              showHostNodes,
              expandAllVersion: ctx.expandAllVersion || 0,
              collapseAllVersion: ctx.collapseAllVersion || 0,
            }),
          ),
        ),
  );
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
      // ignore
    }
  };
  return button(
    {
      type: 'button',
      class: 'kitex-action',
      onClick: onCopy,
      title: title || 'Copy to clipboard',
      'aria-label': copied ? 'Copied' : title || 'Copy to clipboard',
    },
    copied ? 'Copied' : 'Copy',
  );
}

function renderPropsEntries(propsData) {
  if (propsData === null || propsData === undefined) {
    return div({ class: 'rdt-empty-inline' }, 'None');
  }
  if (typeof propsData === 'object' && !Array.isArray(propsData)) {
    const entries = Object.entries(propsData);
    if (entries.length === 0) {
      return div({ class: 'rdt-empty-inline' }, 'None');
    }
    return entries.map(([key, val]) =>
      h(InspectorEntry, {
        key,
        labelNode: span({ class: 'rdt-prop-name' }, key),
        value: val,
      }),
    );
  }
  return h(InspectorEntry, {
    labelNode: span({ class: 'rdt-prop-name' }, 'value'),
    value: propsData,
  });
}

function renderHooksEntries(node) {
  const hooksList =
    Array.isArray(node.hooks) && node.hooks.length > 0
      ? node.hooks
      : Array.isArray(node.state)
        ? node.state.map((value, index) => ({ index, kind: 'State', value }))
        : [];

  if (hooksList.length === 0) {
    return div({ class: 'rdt-empty-inline' }, 'None');
  }

  return hooksList.map((hk) => {
    const labelNode = span(
      { class: 'rdt-hook-label' },
      span({ class: 'rdt-hook-kind' }, hk.kind || 'Hook'),
      hk.name ? span({ class: 'rdt-hook-fn' }, `(${hk.name})`) : null,
    );
    return h(InspectorEntry, {
      key: String(hk.index),
      labelNode,
      value: hk.value,
    });
  });
}

function Details(ctx) {
  const [showRaw, setShowRaw] = useState(false);
  const roots = Array.isArray(ctx.data) ? ctx.data : [];
  const found = ctx.selectedId ? findNodeWithAncestors(roots, ctx.selectedId) : null;

  if (!found || !found.node) {
    return div({ class: 'details-empty' }, 'Select a component to inspect');
  }

  const { node, ancestors } = found;
  const jumpTarget = node.domUniqueId || node.domTargetId;

  return div(
    { class: 'rdt-details-pane' },
    // Top Component Header Bar (matching React DevTools)
    div(
      { class: 'rdt-header-bar' },
      div(
        { class: 'rdt-header-title' },
        node.key ? span({ class: 'rdt-key-pill', title: `key="${node.key}"` }, node.key) : null,
        span({ class: 'rdt-header-comp-name' }, node.name || 'Component'),
        node.domId ? span({ class: 'badge badge-id' }, `#${node.domId}`) : null,
      ),
      div(
        { class: 'rdt-header-actions' },
        node.declFile
          ? span(
              {
                class: 'rdt-header-loc',
                title: node.declFile,
              },
              `${getFileBasename(node.declFile)}:${node.declLine}`,
            )
          : null,
        jumpTarget && ctx.jumpToDOM
          ? button(
              {
                type: 'button',
                class: 'kitex-action',
                onClick: () => ctx.jumpToDOM(jumpTarget),
                title: 'Inspect matching DOM element',
              },
              'Inspect DOM',
            )
          : null,
        button(
          {
            type: 'button',
            class: 'kitex-action',
            'aria-pressed': showRaw,
            onClick: () => setShowRaw(!showRaw),
            title: 'Toggle raw component JSON',
          },
          'Raw JSON',
        ),
      ),
    ),

    showRaw
      ? div(
          { class: 'rdt-section' },
          PrettyJSON
            ? h(PrettyJSON, { value: node, title: `Raw Component (<${node.name}>)` })
            : div({ class: 'raw-data' }, JSON.stringify(node, null, 2)),
        )
      : div(
          { class: 'rdt-sections-scroll' },
          // 1. props section
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'props'),
              h(CopyButton, { data: node.props || {}, title: 'Copy props to clipboard' }),
            ),
            div({ class: 'rdt-section-body' }, renderPropsEntries(node.props)),
          ),

          // 2. hooks section
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'hooks'),
              h(CopyButton, { data: node.hooks || node.state || [], title: 'Copy hooks to clipboard' }),
            ),
            div({ class: 'rdt-section-body' }, renderHooksEntries(node)),
          ),

          // 3. rendered by section (with clickable ancestor links + source)
          div(
            { class: 'rdt-section' },
            div(
              { class: 'rdt-section-header' },
              span({ class: 'rdt-section-title' }, 'rendered by'),
            ),
            div(
              { class: 'rdt-section-body rdt-rendered-by-list' },
              ancestors.map((anc) => {
                const locFile = anc.instFile || anc.declFile;
                const locLine = anc.instFile ? anc.instLine : anc.declLine;
                return div(
                  { key: anc.uniqueId, class: 'rdt-rendered-by-row' },
                  button(
                    {
                      class: 'rdt-ancestor-link',
                      onClick: () => ctx.setSelectedId(anc.uniqueId),
                      title: anc.declFile
                        ? `${getFileBasename(anc.declFile)}:${anc.declLine}`
                        : `Select <${anc.name}>`,
                    },
                    anc.name,
                    anc.key ? span({ class: 'rdt-ancestor-key' }, ` key="${anc.key}"`) : null,
                  ),
                  locFile
                    ? span(
                        { class: 'rdt-rendered-by-loc', title: locFile },
                        `${getFileBasename(locFile)}:${locLine}`,
                      )
                    : null,
                );
              }),
              ancestors.length === 0 && node.instFile
                ? div(
                    { class: 'rdt-rendered-by-row' },
                    span({ class: 'rdt-runtime-tag' }, 'kitex.Render'),
                    span(
                      { class: 'rdt-rendered-by-loc', title: node.instFile },
                      `${getFileBasename(node.instFile)}:${node.instLine}`,
                    ),
                  )
                : div(
                    { class: 'rdt-rendered-by-row' },
                    span({ class: 'rdt-runtime-tag' }, 'kitex'),
                  ),
            ),
          ),
        ),
  );
}

registerPlugin({
  id: 'kitex',
  Sidebar,
  Details,
});
