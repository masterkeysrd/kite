import { useState, useEffect, useRef } from 'preact/hooks';

interface FragmentTreeProps {
  fragment: any;
  overlayFragments?: any[];
  selectedId?: string | null;
  onSelect?: (id: string) => void;
  searchQuery?: string;
  expandAllVersion?: number;
  collapseAllVersion?: number;
}

function fragmentSelfMatches(node: any, q: string): boolean {
  if (!q) return true;
  if (!node) return false;
  const name = (node.name ?? '').toLowerCase();
  if (name.includes(q) || `fragment(${name})`.includes(q)) return true;
  if (Array.isArray(node.clusters)) {
    return node.clusters.some((c: any) => (c.text ?? '').toLowerCase().includes(q));
  }
  return false;
}

function fragmentSubtreeMatches(node: any, q: string): boolean {
  if (!q) return true;
  if (!node) return false;
  if (fragmentSelfMatches(node, q)) return true;
  if (Array.isArray(node.children)) {
    return node.children.some((c: any) => fragmentSubtreeMatches(c, q));
  }
  return false;
}

export function FragmentTree({
  fragment,
  overlayFragments,
  selectedId = null,
  onSelect,
  searchQuery = '',
  expandAllVersion = 0,
  collapseAllVersion = 0,
}: FragmentTreeProps) {
  if (!fragment) return <div class="empty-msg">No fragments available</div>;

  const q = searchQuery.trim().toLowerCase();
  const mainMatches = fragmentSubtreeMatches(fragment, q);
  const matchingOverlays = (overlayFragments || [])
    .map((f: any, idx: number) => ({ frag: f, idx }))
    .filter(({ frag }) => fragmentSubtreeMatches(frag, q));

  if (q && !mainMatches && matchingOverlays.length === 0) {
    return <div class="empty-msg">No fragments match "{searchQuery.trim()}"</div>;
  }

  return (
    <div class="tree-content">
      {mainMatches && (
        <>
          <div class="section-title">Main Viewport Fragments</div>
          <FragmentNode
            node={fragment}
            nodeId="frag-0"
            depth={0}
            selectedId={selectedId}
            onSelect={onSelect}
            query={q}
            expandAllVersion={expandAllVersion}
            collapseAllVersion={collapseAllVersion}
          />
        </>
      )}
      {matchingOverlays.length > 0 && (
        <div class="overlays-section">
          <div class="section-title">Overlay Fragments</div>
          {matchingOverlays.map(({ frag, idx }) => (
            <FragmentNode
              key={`overlay-frag-${idx}`}
              node={frag}
              nodeId={`overlay-frag-${idx}`}
              depth={0}
              selectedId={selectedId}
              onSelect={onSelect}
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

interface FragmentNodeProps {
  node: any;
  nodeId: string;
  depth: number;
  selectedId: string | null;
  onSelect?: (id: string) => void;
  query: string;
  expandAllVersion: number;
  collapseAllVersion: number;
}

function FragmentNode({
  node,
  nodeId,
  depth,
  selectedId,
  onSelect,
  query,
  expandAllVersion,
  collapseAllVersion,
}: FragmentNodeProps) {
  if (!node) return null;
  const [expanded, setExpanded] = useState(depth < 2);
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

  const allChildren: any[] = Array.isArray(node.children) ? node.children : [];
  const visibleChildren = allChildren
    .map((child, i) => ({ child, childId: `${nodeId}-${i}` }))
    .filter(({ child }) => !query || fragmentSubtreeMatches(child, query));
  const hasChildren = visibleChildren.length > 0;
  const hasClusters = Array.isArray(node.clusters) && node.clusters.length > 0;
  const isExpandable = hasChildren || hasClusters;

  const hasMatchingDescendant =
    Boolean(query) && allChildren.some((c) => fragmentSubtreeMatches(c, query));
  const isExpanded = hasMatchingDescendant ? true : expanded;

  const isSelected = selectedId === nodeId;
  const selfMatches = query ? fragmentSelfMatches(node, query) : false;

  const ox = Math.round(node.offset?.X ?? node.Offset?.X ?? 0);
  const oy = Math.round(node.offset?.Y ?? node.Offset?.Y ?? 0);
  const w = Math.round(node.size?.Width ?? node.Size?.Width ?? 0);
  const h = Math.round(node.size?.Height ?? node.Size?.Height ?? 0);

  return (
    <div class="node-wrapper">
      <div
        class={`node-header fragment-node ${isSelected ? 'selected' : ''} ${selfMatches ? 'search-match' : ''}`}
        onClick={() => onSelect?.(nodeId)}
      >
        <span
          class={`toggle ${isExpandable ? '' : 'hidden'}`}
          onClick={(e) => {
            e.stopPropagation();
            setExpanded(!isExpanded);
          }}
        >
          {isExpandable ? (isExpanded ? '▼' : '▶') : ''}
        </span>
        <span class="fragment-name">Fragment({node.name})</span>
        <span class="fragment-info">
          @{ox},{oy}
        </span>
        {(w > 0 || h > 0) && (
          <span class="badge badge-geom">
            {w}×{h}
          </span>
        )}
      </div>
      {isExpanded && hasChildren && (
        <div class="node-children">
          {visibleChildren.map(({ child, childId }) => (
            <FragmentNode
              key={childId}
              node={child}
              nodeId={childId}
              depth={depth + 1}
              selectedId={selectedId}
              onSelect={onSelect}
              query={query}
              expandAllVersion={expandAllVersion}
              collapseAllVersion={collapseAllVersion}
            />
          ))}
        </div>
      )}
      {isExpanded && hasClusters && (
        <div class="node-clusters">
          {node.clusters.map((c: any, i: number) => (
            <div key={i} class="cluster">
              <span class="cluster-text">"{c.text}"</span>
              <span class="cluster-info">
                width={c.width} break={c.breakClass}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
