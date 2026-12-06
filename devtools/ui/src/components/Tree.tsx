import { useState, useEffect, useRef } from 'preact/hooks';
import { getRectSize, nodeUniqueId, subtreeContainsId } from '../utils';

import type { ComponentChildren } from 'preact';
import './tree.css';

interface TreeRowProps {
  depth: number;
  name: string;
  selected: boolean;
  selectionSeq?: number;
  matched: boolean;
  expanded?: boolean;
  onToggle: () => void;
  onSelect?: () => void;
  onMouseEnter?: () => void;
  fragment?: boolean;
  children: ComponentChildren;
}

export function TreeRow({ depth, name, selected, selectionSeq, matched, expanded, onToggle, onSelect, onMouseEnter, fragment, children }: TreeRowProps) {
  const rowRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!selected) return;
    const raf = requestAnimationFrame(() => {
      const el = rowRef.current;
      if (el && typeof el.scrollIntoView === 'function') {
        el.scrollIntoView({ block: 'center', inline: 'nearest' });
      }
    });
    return () => cancelAnimationFrame(raf);
  }, [selected, selectionSeq]);

  return (
    <div ref={rowRef} class="inspector-tree-row" style={{ '--tree-indent': `${depth * 16}px` }} onMouseEnter={onMouseEnter}>
      <button type="button" class={`node-header ${fragment ? 'fragment-node' : ''} ${selected ? 'selected' : ''} ${matched ? 'search-match' : ''}`}
        aria-pressed={selected} disabled={!onSelect} onClick={onSelect}>
        {children}
      </button>
      {expanded !== undefined && (
        <button type="button" class="tree-disclosure" aria-expanded={expanded}
          aria-label={`${expanded ? 'Collapse' : 'Expand'} ${name}`} onClick={onToggle}>
          {expanded ? '▼' : '▶'}
        </button>
      )}
    </div>
  );
}

interface TreeProps {
  node: any;
  overlays?: any[];
  selectedId: string | null;
  selectionSeq?: number;
  onSelect: (id: string) => void;
  onHover?: (nodeKey: string | null) => void;
  searchQuery?: string;
  expandAllVersion?: number;
  collapseAllVersion?: number;
}

function nodeSelfMatches(node: any, q: string): boolean {
  if (!q) return true;
  if (!node) return false;
  if (q.startsWith('#')) {
    return (node.id ?? '').toLowerCase().includes(q.slice(1));
  }
  if (q.startsWith('.')) {
    return (node.class ?? '').toLowerCase().includes(q.slice(1));
  }
  const name = (node.name ?? '').toLowerCase();
  const id = (node.id ?? '').toLowerCase();
  const cls = (node.class ?? '').toLowerCase();
  const text = (node.text ?? '').toLowerCase();
  return (
    name.includes(q) ||
    id.includes(q) ||
    `#${id}`.includes(q) ||
    cls.includes(q) ||
    `.${cls}`.includes(q) ||
    text.includes(q)
  );
}

function nodeSubtreeMatches(node: any, q: string): boolean {
  if (!q) return true;
  if (!node) return false;
  if (nodeSelfMatches(node, q)) return true;
  if (Array.isArray(node.children)) {
    return node.children.some((c: any) => nodeSubtreeMatches(c, q));
  }
  return false;
}

export function Tree({
  node,
  overlays,
  selectedId,
  selectionSeq = 0,
  onSelect,
  onHover,
  searchQuery = '',
  expandAllVersion = 0,
  collapseAllVersion = 0,
}: TreeProps) {
  const q = searchQuery.trim().toLowerCase();
  const domMatches = nodeSubtreeMatches(node, q);
  const matchingOverlays = (overlays || []).filter((o: any) => nodeSubtreeMatches(o, q));

  if (q && !domMatches && matchingOverlays.length === 0) {
    return <div class="empty-msg">No nodes match "{searchQuery.trim()}"</div>;
  }

  return (
    <div class="tree-content" onMouseLeave={() => onHover?.(null)}>
      {domMatches && (
        <TreeNode
          node={node}
          selectedId={selectedId}
          selectionSeq={selectionSeq}
          onSelect={onSelect}
          onHover={onHover}
          depth={0}
          query={q}
          expandAllVersion={expandAllVersion}
          collapseAllVersion={collapseAllVersion}
        />
      )}
      {matchingOverlays.length > 0 && (
        <div class="overlays-section">
          <div class="section-title">Overlays</div>
          {matchingOverlays.map((overlay: any) => (
            <TreeNode
              key={nodeUniqueId(overlay)}
              node={overlay}
              selectedId={selectedId}
              selectionSeq={selectionSeq}
              onSelect={onSelect}
              onHover={onHover}
              depth={0}
              query={q}
              expandAllVersion={expandAllVersion}
              collapseAllVersion={collapseAllVersion}
            />
          ))}
        </div>
      )}
    </div>
  );
}

interface TreeNodeProps {
  node: any;
  selectedId: string | null;
  selectionSeq: number;
  onSelect: (id: string) => void;
  onHover?: (nodeKey: string | null) => void;
  depth: number;
  query: string;
  expandAllVersion: number;
  collapseAllVersion: number;
}

function TreeNode({
  node,
  selectedId,
  selectionSeq,
  onSelect,
  onHover,
  depth,
  query,
  expandAllVersion,
  collapseAllVersion,
}: TreeNodeProps) {
  const [expanded, setExpanded] = useState(
    () =>
      (expandAllVersion === 0 ? depth < 2 : expandAllVersion > collapseAllVersion) ||
      subtreeContainsId(node, selectedId),
  );
  const prevExpandRef = useRef(expandAllVersion);
  const prevCollapseRef = useRef(collapseAllVersion);

  useEffect(() => {
    if (expandAllVersion !== prevExpandRef.current) {
      prevExpandRef.current = expandAllVersion;
      setExpanded(true);
    }
  }, [expandAllVersion]);

  useEffect(() => {
    if (collapseAllVersion !== prevCollapseRef.current) {
      prevCollapseRef.current = collapseAllVersion;
      setExpanded(false);
    }
  }, [collapseAllVersion]);

  useEffect(() => {
    if (selectedId && subtreeContainsId(node, selectedId)) {
      setExpanded(true);
    }
  }, [selectedId, selectionSeq, node]);

  const id = nodeUniqueId(node);
  const isSelected = selectedId === id;
  const selfMatches = query ? nodeSelfMatches(node, query) : false;

  const allChildren: any[] = Array.isArray(node.children) ? node.children : [];
  const visibleChildren = query
    ? allChildren.filter((c) => nodeSubtreeMatches(c, query))
    : allChildren;
  const hasChildren = visibleChildren.length > 0;
  const hasMatchingDescendant =
    Boolean(query) && allChildren.some((c) => nodeSubtreeMatches(c, query));
  const isExpanded = hasMatchingDescendant ? true : expanded;

  const { width, height } = getRectSize(node.rect);

  return (
    <div class="node-wrapper">
      <TreeRow depth={depth} name={node.name} selected={isSelected} selectionSeq={selectionSeq} matched={selfMatches}
        expanded={hasChildren ? isExpanded : undefined} onToggle={() => setExpanded(!isExpanded)}
        onSelect={() => onSelect(id)}
        onMouseEnter={onHover ? () => onHover(node.key || null) : undefined}>
        <span class="tag-name">{node.name}</span>
        {node.id && <span class="badge badge-id">#{node.id}</span>}
        {node.class && <span class="badge badge-class">.{node.class}</span>}
        {node.isUA && <span class="badge badge-muted">UA</span>}
        {width > 0 && height > 0 && (
          <span class="badge badge-geom">
            {width}×{height}
          </span>
        )}
        {node.text && <span class="text-preview">"{node.text}"</span>}
      </TreeRow>
      {isExpanded && hasChildren && (
        <div class="node-children">
          {visibleChildren.map((child: any) => (
            <TreeNode
              key={nodeUniqueId(child)}
              node={child}
              selectedId={selectedId}
              selectionSeq={selectionSeq}
              onSelect={onSelect}
              onHover={onHover}
              depth={depth + 1}
              query={query}
              expandAllVersion={expandAllVersion}
              collapseAllVersion={collapseAllVersion}
            />
          ))}
        </div>
      )}
    </div>
  );
}
