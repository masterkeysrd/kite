const { preact, tags, hooks, ui, registerPlugin } = window.KiteDevTools;
const { h } = preact;
const { div, span, button, pre } = tags;
const { useState } = hooks;
const { CollapsibleValue, Tabs } = ui;

function findNodeById(nodes, id) {
  if (!Array.isArray(nodes)) return null;
  for (const node of nodes) {
    if (!node) continue;
    if (node.uniqueId === id) return node;
    if (node.children) {
      const found = findNodeById(node.children, id);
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

function TreeNode({ node, selectedId, onSelect, depth }) {
  const [expanded, setExpanded] = useState(depth < 3);
  const id = node.uniqueId;
  const isSelected = selectedId === id;
  const hasChildren = Array.isArray(node.children) && node.children.length > 0;

  return div(
    { class: 'node-wrapper', style: { marginLeft: depth > 0 ? '16px' : '0' } },
    div(
      {
        class: `node-header ${isSelected ? 'selected' : ''}`,
        onClick: () => onSelect(id),
      },
      span(
        {
          class: `toggle ${hasChildren ? '' : 'hidden'}`,
          onClick: (e) => {
            e.stopPropagation();
            setExpanded(!expanded);
          },
        },
        hasChildren ? (expanded ? '▼' : '▶') : '',
      ),
      span({ class: 'component-tag-name' }, `<${node.name || 'Node'}>`),
      node.key ? span({ class: 'badge badge-key' }, `key=${node.key}`) : null,
      node.domId ? span({ class: 'badge badge-id' }, `#${node.domId}`) : null,
    ),
    expanded && hasChildren
      ? div(
          { class: 'node-children' },
          node.children.map((child) =>
            h(TreeNode, {
              key: child.uniqueId,
              node: child,
              selectedId,
              onSelect,
              depth: depth + 1,
            }),
          ),
        )
      : null,
  );
}

function Sidebar(ctx) {
  const roots = Array.isArray(ctx.data) ? ctx.data : [];
  if (roots.length === 0) {
    return div({ class: 'empty-msg' }, 'No components found');
  }

  return div(
    { class: 'tree-content' },
    roots.map((node) =>
      h(TreeNode, {
        key: node.uniqueId,
        node,
        selectedId: ctx.selectedId,
        onSelect: ctx.setSelectedId,
        depth: 0,
      }),
    ),
  );
}

function renderPropsTab(propsData) {
  if (propsData === null || propsData === undefined) {
    return div(
      { class: 'tab-panel' },
      div({ class: 'empty-msg' }, 'No props available'),
    );
  }

  if (Array.isArray(propsData)) {
    return div(
      { class: 'tab-panel' },
      div(
        { class: 'props-list', style: { display: 'flex', flexDirection: 'column', gap: '4px', padding: '4px 0' } },
        propsData.length > 0
          ? propsData.map((item, idx) =>
              h(CollapsibleValue, { key: String(idx), label: String(idx), value: item }),
            )
          : div({ class: 'empty-msg' }, 'No props available'),
      ),
    );
  }

  if (typeof propsData === 'object') {
    const entries = Object.entries(propsData);
    return div(
      { class: 'tab-panel' },
      div(
        { class: 'props-list', style: { display: 'flex', flexDirection: 'column', gap: '4px', padding: '4px 0' } },
        entries.length > 0
          ? entries.map(([key, val]) =>
              h(CollapsibleValue, { key, label: key, value: val }),
            )
          : div({ class: 'empty-msg' }, 'No props available'),
      ),
    );
  }

  return div({ class: 'tab-panel' }, h(CollapsibleValue, { value: propsData }));
}

function renderHooksTab(node) {
  const hooksList =
    Array.isArray(node.hooks) && node.hooks.length > 0
      ? node.hooks
      : Array.isArray(node.state)
        ? node.state.map((value, index) => ({ index, kind: 'State', value }))
        : [];

  return div(
    { class: 'tab-panel' },
    div(
      { class: 'props-list', style: { display: 'flex', flexDirection: 'column', gap: '4px', padding: '4px 0' } },
      hooksList.length > 0
        ? hooksList.map((hk) =>
            h(CollapsibleValue, {
              key: String(hk.index),
              label: `${hk.index}: ${hk.kind}`,
              value: hk.value,
            }),
          )
        : div({ class: 'empty-msg' }, 'No hooks state available'),
    ),
  );
}

function renderSourceTab(node) {
  return div(
    { class: 'tab-panel' },
    div(
      { class: 'source-group' },
      div({ class: 'source-title' }, 'Declaration Site'),
      node.declFile
        ? div(
            { class: 'source-value', title: node.declFile },
            span({ class: 'file-icon' }, '📄'),
            ` ${getFileBasename(node.declFile)}:${node.declLine}`,
            div({ class: 'full-path' }, node.declFile),
          )
        : div({ class: 'empty-msg' }, 'No declaration site found'),
    ),
    div(
      { class: 'source-group', style: { marginTop: '16px' } },
      div({ class: 'source-title' }, 'Instantiation Site'),
      node.instFile
        ? div(
            { class: 'source-value', title: node.instFile },
            span({ class: 'file-icon' }, '⚡'),
            ` ${getFileBasename(node.instFile)}:${node.instLine}`,
            div({ class: 'full-path' }, node.instFile),
          )
        : div({ class: 'empty-msg' }, 'No instantiation site found (EnableDevMode must be true)'),
    ),
  );
}

function Details(ctx) {
  const [activeTab, setActiveTab] = useState('props');
  const roots = Array.isArray(ctx.data) ? ctx.data : [];
  const node = ctx.selectedId ? findNodeById(roots, ctx.selectedId) : null;

  if (!node) {
    return div({ class: 'details-empty' }, 'Select a node to see details');
  }

  const jumpTarget = node.domUniqueId || node.domTargetId;

  const tabs = [
    { id: 'props', label: 'Props', content: renderPropsTab(node.props) },
    { id: 'hooks', label: 'Hooks', content: renderHooksTab(node) },
    { id: 'source', label: 'Source', content: renderSourceTab(node) },
    {
      id: 'raw',
      label: 'Raw',
      content: div(
        { class: 'tab-panel' },
        pre({ class: 'raw-data' }, JSON.stringify(node, null, 2)),
      ),
    },
  ];

  return div(
    { class: 'details-container' },
    div(
      {
        class: 'details-header',
        style: { display: 'flex', justifyContent: 'space-between', alignItems: 'center' },
      },
      div(
        { style: { display: 'flex', alignItems: 'center', gap: '8px' } },
        span({ class: 'component-name' }, `<${node.name}>`),
        node.key ? span({ class: 'badge badge-key' }, `key=${node.key}`) : null,
        node.domId ? span({ class: 'badge badge-id' }, `#${node.domId}`) : null,
      ),
      div(
        { class: 'details-actions' },
        jumpTarget && ctx.jumpToDOM
          ? button(
              {
                class: 'btn-jump',
                onClick: () => ctx.jumpToDOM(jumpTarget),
                title: 'Jump to associated physical DOM Element',
              },
              '🔍 Jump to Element',
            )
          : null,
      ),
    ),
    h(Tabs, { tabs, activeTab, onChange: setActiveTab }),
  );
}

registerPlugin({
  id: 'kitex',
  Sidebar,
  Details,
});
