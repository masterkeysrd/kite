import { useState } from 'preact/hooks';
import { Tabs } from './Tabs';
import { PropertyTable } from './PropertyTable';
import { ComputedPanel, StylesPanel } from './StylePanels';
import {
  formatColorRgba,
  formatStyleEnum,
  isColorObject,
  isUnsetOptional,
  unwrapOptional,
} from '../utils';

interface DetailsProps {
  node: any;
  viewport?: { width: number; height: number };
}

function cleanAndFormatPrimitive(val: any, label?: string): string {
  if (val === null || val === undefined) return '—';

  const opt = unwrapOptional(val);
  if (!opt.set) return '—';
  const unwrapped = opt.value;
  if (unwrapped === null || unwrapped === undefined) return '—';

  if (isColorObject(unwrapped)) {
    return formatColorRgba(unwrapped);
  }

  const enumLabel = formatStyleEnum(label, unwrapped);
  if (enumLabel !== null) {
    return enumLabel;
  }

  if (
    typeof unwrapped === 'object' &&
    unwrapped.Top !== undefined &&
    unwrapped.Right !== undefined &&
    unwrapped.Bottom !== undefined &&
    unwrapped.Left !== undefined
  ) {
    return `${unwrapped.Top} ${unwrapped.Right} ${unwrapped.Bottom} ${unwrapped.Left}`;
  }
  if (
    typeof unwrapped === 'object' &&
    unwrapped.top !== undefined &&
    unwrapped.right !== undefined &&
    unwrapped.bottom !== undefined &&
    unwrapped.left !== undefined
  ) {
    return `${unwrapped.top} ${unwrapped.right} ${unwrapped.bottom} ${unwrapped.left}`;
  }

  return String(unwrapped);
}

interface CollapsibleValueProps {
  value: any;
  label?: string;
  depth?: number;
}

export function CollapsibleValue({ value, label, depth = 0 }: CollapsibleValueProps) {
  const opt = unwrapOptional(value);
  const unwrappedValue = opt.set ? opt.value : null;

  const [expanded, setExpanded] = useState(depth < 1);

  const isObject = unwrappedValue !== null && typeof unwrappedValue === 'object';
  const isColor = isColorObject(unwrappedValue);
  const isEdges =
    isObject &&
    ((unwrappedValue.Top !== undefined && unwrappedValue.Right !== undefined) ||
      (unwrappedValue.top !== undefined && unwrappedValue.right !== undefined));

  const isArray = Array.isArray(unwrappedValue);
  const isEmpty =
    isObject &&
    !isColor &&
    !isEdges &&
    (isArray ? unwrappedValue.length === 0 : Object.keys(unwrappedValue).length === 0);

  if (unwrappedValue === null || unwrappedValue === undefined) {
    return (
      <div class="json-row" style={{ paddingLeft: `${depth * 12}px` }}>
        {label && <span class="json-key">{label}: </span>}
        <span class="json-val json-val-null">—</span>
      </div>
    );
  }

  if (!isObject || isColor || isEdges) {
    const formatted = cleanAndFormatPrimitive(unwrappedValue, label);
    let valClass = `json-val json-val-${typeof unwrappedValue}`;
    if (isColor) valClass = 'json-val json-val-color';
    return (
      <div class="json-row" style={{ paddingLeft: `${depth * 12}px` }}>
        {label && <span class="json-key">{label}: </span>}
        {isColor && (
          <span
            class="color-swatch"
            style={{ backgroundColor: formatted }}
            title={formatted}
          />
        )}
        <span class={valClass}>
          {typeof unwrappedValue === 'string' && !isColor && !isEdges ? `"${formatted}"` : formatted}
        </span>
      </div>
    );
  }

  if (isEmpty) {
    return (
      <div class="json-row" style={{ paddingLeft: `${depth * 12}px` }}>
        {label && <span class="json-key">{label}: </span>}
        <span class="json-bracket">{isArray ? '[]' : '{}'}</span>
      </div>
    );
  }

  const entries: [string, any][] = isArray
    ? unwrappedValue.map((v: any, i: number) => [String(i), v])
    : Object.entries(unwrappedValue);
  const filteredEntries = entries.filter(([_, v]: [string, any]) => !isUnsetOptional(v));

  const summaryText = isArray
    ? `Array(${unwrappedValue.length})`
    : `Object {${filteredEntries
        .slice(0, 3)
        .map(([k]: [string, any]) => k)
        .join(', ')}${filteredEntries.length > 3 ? '...' : ''}}`;

  return (
    <div class="json-node" style={{ paddingLeft: `${depth * 12}px` }}>
      <div
        class="json-summary"
        onClick={() => setExpanded(!expanded)}
        style={{ cursor: 'pointer', display: 'flex', alignItems: 'center' }}
      >
        <span
          class="toggle"
          style={{
            fontSize: '8px',
            marginRight: '4px',
            transform: expanded ? 'rotate(90deg)' : 'none',
            display: 'inline-block',
            transition: 'transform 0.1s',
            color: 'var(--text-muted)',
          }}
        >
          ▶
        </span>
        {label && (
          <span class="json-key" style={{ marginRight: '4px' }}>
            {label}:{' '}
          </span>
        )}
        <span class="json-type-summary" style={{ color: 'var(--text-muted)', fontSize: '10px' }}>
          {summaryText}
        </span>
      </div>
      {expanded && (
        <div
          class="json-children"
          style={{ borderLeft: '1px dashed var(--border-color)', marginLeft: '4px', marginTop: '2px' }}
        >
          {filteredEntries.map(([key, val]: [string, any]) => (
            <CollapsibleValue key={key} label={key} value={val} depth={1} />
          ))}
        </div>
      )}
    </div>
  );
}

interface PrettyJSONNodeProps {
  keyName?: string;
  value: any;
  depth: number;
  isLast: boolean;
  expandAllGen: number;
  collapseAllGen: number;
}

function PrettyJSONNode({
  keyName,
  value,
  depth,
  isLast,
  expandAllGen,
  collapseAllGen,
}: PrettyJSONNodeProps) {
  const [expanded, setExpanded] = useState(depth < 2);
  const [lastExpandGen, setLastExpandGen] = useState(expandAllGen);
  const [lastCollapseGen, setLastCollapseGen] = useState(collapseAllGen);

  if (expandAllGen !== lastExpandGen) {
    setLastExpandGen(expandAllGen);
    setExpanded(true);
  }
  if (collapseAllGen !== lastCollapseGen) {
    setLastCollapseGen(collapseAllGen);
    setExpanded(depth === 0);
  }

  const comma = isLast ? '' : ',';
  const keyPrefix =
    keyName !== undefined ? (
      <>
        <span class="pjson-key">"{keyName}"</span>
        <span class="pjson-punct">: </span>
      </>
    ) : null;

  if (value === null || value === undefined) {
    return (
      <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
        {keyPrefix}
        <span class="pjson-null">null</span>
        <span class="pjson-punct">{comma}</span>
      </div>
    );
  }

  if (typeof value === 'boolean') {
    return (
      <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
        {keyPrefix}
        <span class="pjson-bool">{String(value)}</span>
        <span class="pjson-punct">{comma}</span>
      </div>
    );
  }

  if (typeof value === 'number') {
    return (
      <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
        {keyPrefix}
        <span class="pjson-number">{String(value)}</span>
        <span class="pjson-punct">{comma}</span>
      </div>
    );
  }

  if (typeof value === 'string') {
    return (
      <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
        {keyPrefix}
        <span class="pjson-string">"{value}"</span>
        <span class="pjson-punct">{comma}</span>
      </div>
    );
  }

  if (typeof value === 'object') {
    if (isColorObject(value)) {
      const rgba = formatColorRgba(value);
      return (
        <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
          {keyPrefix}
          <span class="color-swatch" style={{ backgroundColor: rgba }} title={rgba} />
          <span class="pjson-punct">{'{ '}</span>
          <span class="pjson-key">"R"</span>
          <span class="pjson-punct">: </span>
          <span class="pjson-number">{value.R}</span>
          <span class="pjson-punct">, </span>
          <span class="pjson-key">"G"</span>
          <span class="pjson-punct">: </span>
          <span class="pjson-number">{value.G}</span>
          <span class="pjson-punct">, </span>
          <span class="pjson-key">"B"</span>
          <span class="pjson-punct">: </span>
          <span class="pjson-number">{value.B}</span>
          {value.A !== undefined && (
            <>
              <span class="pjson-punct">, </span>
              <span class="pjson-key">"A"</span>
              <span class="pjson-punct">: </span>
              <span class="pjson-number">{value.A}</span>
            </>
          )}
          <span class="pjson-punct">{' }'}</span>
          <span class="pjson-punct">{comma}</span>
        </div>
      );
    }

    const isArr = Array.isArray(value);
    const openBr = isArr ? '[' : '{';
    const closeBr = isArr ? ']' : '}';
    const entries: [string | undefined, any][] = isArr
      ? value.map((item: any) => [undefined, item])
      : Object.entries(value);

    if (entries.length === 0) {
      return (
        <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
          {keyPrefix}
          <span class="pjson-punct">
            {openBr}
            {closeBr}
            {comma}
          </span>
        </div>
      );
    }

    if (!expanded) {
      const preview = isArr
        ? `${entries.length} ${entries.length === 1 ? 'item' : 'items'}`
        : entries
            .slice(0, 3)
            .map(([k]) => k)
            .join(', ') + (entries.length > 3 ? ', …' : '');
      return (
        <div
          class="pjson-line pjson-collapsible"
          style={{ paddingLeft: `${depth * 16}px` }}
          onClick={() => setExpanded(true)}
        >
          <span class="pjson-caret">▶</span>
          {keyPrefix}
          <span class="pjson-punct">{openBr} </span>
          <span class="pjson-summary">{preview}</span>
          <span class="pjson-punct"> {closeBr}{comma}</span>
        </div>
      );
    }

    return (
      <div class="pjson-block">
        <div
          class="pjson-line pjson-collapsible"
          style={{ paddingLeft: `${depth * 16}px` }}
          onClick={() => setExpanded(false)}
        >
          <span class="pjson-caret">▼</span>
          {keyPrefix}
          <span class="pjson-punct">{openBr}</span>
        </div>
        <div class="pjson-children">
          {entries.map(([k, v], idx) => (
            <PrettyJSONNode
              key={k ?? idx}
              keyName={k}
              value={v}
              depth={depth + 1}
              isLast={idx === entries.length - 1}
              expandAllGen={expandAllGen}
              collapseAllGen={collapseAllGen}
            />
          ))}
        </div>
        <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
          <span class="pjson-punct">
            {closeBr}
            {comma}
          </span>
        </div>
      </div>
    );
  }

  return (
    <div class="pjson-line" style={{ paddingLeft: `${depth * 16}px` }}>
      {keyPrefix}
      <span class="pjson-string">{String(value)}</span>
      <span class="pjson-punct">{comma}</span>
    </div>
  );
}

export function PrettyJSON({ value, title }: { value: any; title?: string }) {
  const [copied, setCopied] = useState(false);
  const [expandAllGen, setExpandAllGen] = useState(0);
  const [collapseAllGen, setCollapseAllGen] = useState(0);

  const handleCopy = () => {
    try {
      navigator.clipboard?.writeText(JSON.stringify(value, null, 2));
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // ignore clipboard errors
    }
  };

  return (
    <div class="pjson-container">
      <div class="pjson-toolbar">
        <span class="pjson-title">{title || 'JSON Payload'}</span>
        <div class="pjson-actions">
          <button
            class="tree-action-btn"
            onClick={() => setExpandAllGen((g) => g + 1)}
            title="Expand all JSON nodes"
          >
            ⊞ Expand All
          </button>
          <button
            class="tree-action-btn"
            onClick={() => setCollapseAllGen((g) => g + 1)}
            title="Collapse JSON nodes"
          >
            ⊟ Collapse All
          </button>
          <button class="tree-action-btn" onClick={handleCopy} title="Copy formatted JSON">
            {copied ? '✓ Copied' : '📋 Copy JSON'}
          </button>
        </div>
      </div>
      <div class="pjson-body">
        <PrettyJSONNode
          value={value}
          depth={0}
          isLast={true}
          expandAllGen={expandAllGen}
          collapseAllGen={collapseAllGen}
        />
      </div>
    </div>
  );
}

export function Details({ node, viewport }: DetailsProps) {
  const [activeTab, setActiveTab] = useState('styles');

  if (!node) return <div class="details-empty">Select a node to see details</div>;

  const tabs = [
    {
      id: 'styles',
      label: 'Styles',
      content: <StylesPanel node={node} />,
    },
    {
      id: 'computed',
      label: 'Computed',
      content: <ComputedPanel node={node} viewport={viewport} />,
    },
    {
      id: 'fragments',
      label: 'Fragments',
      content: (
        <div class="tab-panel">
          {node.fragment ? (
            <PrettyJSON value={node.fragment} title={`Fragment (${node.fragment.name || node.name})`} />
          ) : (
            <div class="empty-msg">No fragment data available for this node</div>
          )}
        </div>
      ),
    },
    {
      id: 'raw',
      label: 'Raw',
      content: (
        <div class="tab-panel">
          <PrettyJSON value={node} title={`Raw Node (${node.name})`} />
        </div>
      ),
    },
  ];

  return (
    <div class="details-container">
      <div class="details-header">
        <span class="tag-name">{node.name}</span>
        {node.id && <span class="badge badge-id">#{node.id}</span>}
        {node.isUA && <span class="badge badge-muted">UA</span>}
      </div>
      <Tabs tabs={tabs} activeTab={activeTab} onChange={setActiveTab} />
    </div>
  );
}

export interface FragmentDetailsProps {
  fragment: any;
  absOrigin?: { X: number; Y: number };
  isOverlay?: boolean;
  viewport?: { width: number; height: number };
}

export function FragmentDetails({ fragment, absOrigin, isOverlay }: FragmentDetailsProps) {
  const [activeTab, setActiveTab] = useState('geometry');

  if (!fragment) {
    return <div class="details-empty">Select a fragment to see details</div>;
  }

  const ox = Math.round(fragment.offset?.X ?? fragment.Offset?.X ?? fragment.offset?.x ?? 0);
  const oy = Math.round(fragment.offset?.Y ?? fragment.Offset?.Y ?? fragment.offset?.y ?? 0);
  const w = Math.round(fragment.size?.Width ?? fragment.Size?.Width ?? fragment.size?.width ?? 0);
  const h = Math.round(fragment.size?.Height ?? fragment.Size?.Height ?? fragment.size?.height ?? 0);
  const absX = Math.round(absOrigin?.X ?? ox);
  const absY = Math.round(absOrigin?.Y ?? oy);
  const childCount = Array.isArray(fragment.children) ? fragment.children.length : 0;
  const clusters = Array.isArray(fragment.clusters) ? fragment.clusters : [];

  const bt = fragment.breakToken ?? fragment.BreakToken;

  const tabs = [
    {
      id: 'geometry',
      label: 'Geometry & Break Token',
      content: (
        <div class="tab-panel">
          <PropertyTable
            title="Geometry"
            data={{
              Name: fragment.name,
              Offset: `(${ox}, ${oy})`,
              ViewportOrigin: `(${absX}, ${absY})`,
              Size: `${w} × ${h}`,
              ChildCount: childCount,
            }}
          />
          <PropertyTable
            title="Break Token"
            data={bt ? { ChildIndex: bt.childIndex ?? bt.ChildIndex ?? 0 } : {}}
          />
        </div>
      ),
    },
    {
      id: 'clusters',
      label: `Text Clusters${clusters.length > 0 ? ` (${clusters.length})` : ''}`,
      content: (
        <div class="tab-panel">
          {clusters.length > 0 ? (
            <div class="property-table-section">
              <div class="section-header">Grapheme Clusters ({clusters.length})</div>
              <table class="props-table clusters-table">
                <thead>
                  <tr>
                    <th>Index</th>
                    <th>Text</th>
                    <th>Cell Width</th>
                    <th>Break Class</th>
                  </tr>
                </thead>
                <tbody>
                  {clusters.map((c: any, i: number) => (
                    <tr key={i}>
                      <td class="prop-name">{i}</td>
                      <td class="prop-value cluster-text">"{c.text}"</td>
                      <td class="prop-value">{c.width}</td>
                      <td class="prop-value">{c.breakClass}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <div class="empty-msg">No text clusters on this fragment</div>
          )}
        </div>
      ),
    },
    {
      id: 'raw',
      label: 'Raw',
      content: (
        <div class="tab-panel">
          <PrettyJSON value={fragment} title={`Raw Fragment (${fragment.name})`} />
        </div>
      ),
    },
  ];

  return (
    <div class="details-container">
      <div class="details-header">
        <span class="fragment-name">Fragment({fragment.name})</span>
        <span class="badge badge-geom">
          Offset: ({ox}, {oy})
        </span>
        <span class="badge badge-status">
          Size: {w} × {h}
        </span>
        {isOverlay && <span class="badge badge-muted">Overlay</span>}
      </div>
      <Tabs tabs={tabs} activeTab={activeTab} onChange={setActiveTab} />
    </div>
  );
}
