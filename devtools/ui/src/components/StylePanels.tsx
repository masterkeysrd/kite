import { useRef, useState } from 'preact/hooks';
import { BoxModel } from './BoxModel';
import {
  formatStyleDeclarationValue,
  isUnsetOptional,
  toKebabCase,
  type FormattedCssValue,
} from '../utils';

interface DeclEntry {
  rawKey: string;
  prop: string;
  formatted: FormattedCssValue;
  overridden: boolean;
}

function collectStyleDeclarations(
  styleObj: Record<string, any> | undefined,
  overriddenByKeys: Set<string>,
): DeclEntry[] {
  if (!styleObj || typeof styleObj !== 'object') return [];
  const out: DeclEntry[] = [];
  for (const [rawKey, rawVal] of Object.entries(styleObj)) {
    if (rawVal === null || rawVal === undefined || isUnsetOptional(rawVal)) {
      continue;
    }
    const prop = toKebabCase(rawKey);
    const formatted = formatStyleDeclarationValue(rawKey, rawVal);
    out.push({
      rawKey,
      prop,
      formatted,
      overridden: overriddenByKeys.has(prop),
    });
  }
  return out.sort((a, b) => a.prop.localeCompare(b.prop));
}

function extractSetKeySet(styleObj: Record<string, any> | undefined): Set<string> {
  const keys = new Set<string>();
  if (!styleObj || typeof styleObj !== 'object') return keys;
  for (const [rawKey, rawVal] of Object.entries(styleObj)) {
    if (rawVal === null || rawVal === undefined || isUnsetOptional(rawVal)) {
      continue;
    }
    keys.add(toKebabCase(rawKey));
  }
  return keys;
}

function declarationMatcher(query: string) {
  const colon = query.indexOf(':');
  const name = query.slice(0, colon).trim();
  const value = query.slice(colon + 1).replace(/;$/, '').trim();
  return ({ prop, formatted }: Pick<DeclEntry, 'prop' | 'formatted'>) => {
    const text = formatted.text.toLowerCase();
    return prop.includes(query) || text.includes(query) ||
      (colon >= 0 && prop.includes(name) && text.includes(value));
  };
}

function FilterBar({
  value,
  onInput,
  panel,
  rightSlot,
}: {
  value: string;
  onInput: (val: string) => void;
  panel: 'Styles' | 'Computed';
  rightSlot?: import('preact').ComponentChildren;
}) {
  const input = useRef<HTMLInputElement>(null);
  const clear = () => {
    onInput('');
    input.current?.focus();
  };
  return (
    <div class="styles-filter-bar">
      <div class="tree-search-wrap styles-filter-input-wrap" onKeyDown={(e) => {
        if (e.key === 'Escape' && value) {
          e.preventDefault();
          e.stopPropagation();
          clear();
        }
      }}>
        <svg class="styles-search-icon" width="14" height="14" viewBox="0 0 16 16"
          aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="1.5">
          <circle cx="6.5" cy="6.5" r="4.5" />
          <path d="m10 10 4 4" />
        </svg>
        <input
          ref={input}
          type="text"
          class="tree-search-input styles-filter-input"
          value={value}
          onInput={(e) => onInput(e.currentTarget.value)}
          aria-label={`Filter ${panel} properties`}
          placeholder="Property or value"
        />
        {value && (
          <button
            type="button"
            class="tree-search-clear styles-filter-clear"
            onClick={clear}
            title={`Clear ${panel} filter`}
            aria-label={`Clear ${panel} filter`}
          >
            ×
          </button>
        )}
      </div>
      {rightSlot}
    </div>
  );
}

function CssRuleBlock({
  selector,
  tag,
  decls,
  alwaysShow,
}: {
  selector: string;
  tag?: string;
  decls: DeclEntry[];
  alwaysShow?: boolean;
}) {
  if (!alwaysShow && decls.length === 0) return null;

  return (
    <div class="css-rule-block">
      <div class="css-rule-header">
        <span class="css-selector">{selector}</span>
        {tag && <span class="css-selector-tag"> [{tag}]</span>}
        <span class="css-brace"> {'{'}</span>
      </div>
      {decls.length > 0 && (
        <div class="css-rule-body">
          {decls.map((d) => (
            <div
              key={d.prop}
              class={`css-decl ${d.overridden ? 'css-decl-overridden' : ''}`}
            >
              <span class="css-prop">{d.prop}</span>
              <span class="css-colon">: </span>
              <span class="css-val-wrap">
                {d.formatted.swatch && (
                  <span
                    class="color-swatch"
                    style={{ backgroundColor: d.formatted.swatch }}
                    title={d.formatted.text}
                  />
                )}
                <span class="css-val">{d.formatted.text}</span>
              </span>
              <span class="css-semi">;</span>
            </div>
          ))}
        </div>
      )}
      <div class="css-rule-footer">
        <span class="css-brace">{'}'}</span>
      </div>
    </div>
  );
}

export function StylesPanel({ node }: { node: any }) {
  const [filter, setFilter] = useState('');
  const q = filter.trim().toLowerCase();
  const matches = declarationMatcher(q);

  const rawKeys = extractSetKeySet(node.raw);
  const intrinsicKeys = extractSetKeySet(node.intrinsic);
  const defaultOverriddenBy = new Set<string>([...rawKeys, ...intrinsicKeys]);

  const rawDeclsAll = collectStyleDeclarations(node.raw, intrinsicKeys);
  const intrinsicDeclsAll = collectStyleDeclarations(node.intrinsic, new Set());
  const defaultDeclsAll = collectStyleDeclarations(node.default, defaultOverriddenBy);

  const filterDecls = (list: DeclEntry[]) => q ? list.filter(matches) : list;

  const rawDecls = filterDecls(rawDeclsAll);
  const intrinsicDecls = filterDecls(intrinsicDeclsAll);
  const defaultDecls = filterDecls(defaultDeclsAll);

  const tagName = node.name || 'element';
  const hasAnyFiltered =
    rawDecls.length > 0 || intrinsicDecls.length > 0 || defaultDecls.length > 0;

  return (
    <div class="styles-tab-panel">
      <FilterBar value={filter} onInput={setFilter} panel="Styles" />
      <div class="css-rules-list">
        {q && !hasAnyFiltered ? (
          <div class="empty-msg">No styles match "{filter.trim()}"</div>
        ) : (
          <>
            <CssRuleBlock
              selector="element.style"
              decls={rawDecls}
              alwaysShow={!q}
            />
            <CssRuleBlock
              selector={tagName}
              tag="intrinsic"
              decls={intrinsicDecls}
            />
            <CssRuleBlock
              selector={tagName}
              tag="default"
              decls={defaultDecls}
            />
          </>
        )}
      </div>
    </div>
  );
}

const CORE_COMPUTED_PROPS = new Set([
  'display',
  'width',
  'height',
  'padding',
  'margin',
  'foreground',
]);

const DEFAULT_COMPUTED_VALUES: Record<string, string> = {
  'list-style-type': 'inherit',
  'flex-direction': 'row',
  'flex-wrap': 'nowrap',
  'justify-content': 'flex-start',
  'align-items': 'stretch',
  'align-content': 'stretch',
  'align-self': 'auto',
  gap: '0',
  flex: '0 1 auto',
  order: '0',
  'grid-template-columns': 'none',
  'grid-template-rows': 'none',
  'grid-column-gap': '0',
  'grid-row-gap': '0',
  'grid-column': 'auto',
  'grid-row': 'auto',
  'min-width': 'auto',
  'max-width': 'content',
  'min-height': 'auto',
  'max-height': 'content',
  padding: '0',
  margin: '0',
  border: 'none',
  background: 'transparent',
  bold: 'false',
  italic: 'false',
  underline: 'false',
  strikethrough: 'false',
  reverse: 'false',
  'selection-foreground': 'none',
  'selection-background': 'none',
  'text-align': 'left',
  'text-wrap': 'word',
  'text-overflow': 'clip',
  'white-space': 'normal',
  'word-break': 'normal',
  'overflow-wrap': 'normal',
  'overflow-x': 'visible',
  'overflow-y': 'visible',
  scrollbar: 'none',
  cursor: 'block blink',
};

export function ComputedPanel({
  node,
  viewport,
}: {
  node: any;
  viewport?: { width: number; height: number };
}) {
  const [filter, setFilter] = useState('');
  const [showAll, setShowAll] = useState(false);

  const computed = Object.fromEntries(Object.entries(node.computed ?? {}).map(([key, value]) => {
    if (typeof value !== 'string') return [key, value];
    try {
      return [key, JSON.parse(value)];
    } catch {
      return [key, value];
    }
  }));
  const q = filter.trim().toLowerCase();
  const matches = declarationMatcher(q);

  const rawDisplay = computed.display ?? computed.Display;
  const displayStr =
    rawDisplay !== undefined ? formatStyleDeclarationValue('display', rawDisplay).text : '';

  const allEntries = Object.entries(computed)
    .map(([rawKey, rawVal]) => {
      const prop = toKebabCase(rawKey);
      const formatted = formatStyleDeclarationValue(rawKey, rawVal);
      return { rawKey, prop, formatted };
    })
    .sort((a, b) => a.prop.localeCompare(b.prop));

  const visibleEntries = allEntries.filter(({ prop, formatted }) => {
    if (!showAll) {
      if (CORE_COMPUTED_PROPS.has(prop)) {
        // always include core layout props
      } else if (prop === 'border') {
        if (formatted.text === 'none') return false;
      } else if (prop === 'background') {
        if (formatted.text === 'transparent') return false;
      } else if (prop === 'overflow-x' || prop === 'overflow-y') {
        if (formatted.text === 'visible') return false;
      } else if (prop === 'flex-direction') {
        const isFlex = displayStr === 'flex' || displayStr === 'inline-flex';
        if (!isFlex && formatted.text === 'row') return false;
      } else if (prop === 'list-style-type') {
        if (formatted.text === 'inherit' || formatted.text === 'none') {
          if (!(displayStr === 'list-item' && formatted.text === 'none')) {
            return false;
          }
        }
      } else if (prop === 'cursor') {
        if (formatted.text === 'block blink' || formatted.text === 'auto') return false;
      } else {
        const defVal = DEFAULT_COMPUTED_VALUES[prop];
        if (defVal !== undefined && formatted.text === defVal) {
          return false;
        }
      }
    }

    return !q || matches({ prop, formatted });
  });

  return (
    <div class="computed-tab-panel">
      <BoxModel computed={computed} layout={node.rect} viewport={viewport} />
      <FilterBar
        value={filter}
        onInput={setFilter}
        panel="Computed"
        rightSlot={
          <label class="show-all-toggle" title="Show all inherited and default computed properties">
            <input
              type="checkbox"
              checked={showAll}
              onChange={(e) => setShowAll((e.target as HTMLInputElement).checked)}
            />
            <span>Show all</span>
          </label>
        }
      />
      <div class="computed-props-list">
        {allEntries.length === 0 ? (
          <div class="empty-msg">No computed properties available</div>
        ) : visibleEntries.length === 0 ? (
          <div class="empty-msg">
            {q
              ? `No computed styles match "${filter.trim()}"`
              : 'No active computed properties'}
          </div>
        ) : (
          visibleEntries.map(({ prop, formatted }) => (
            <div key={prop} class="computed-prop-row">
              <span class="computed-prop-name">{prop}</span>
              <span class="css-colon">: </span>
              <span class="css-val-wrap">
                {formatted.swatch && (
                  <span
                    class="color-swatch"
                    style={{ backgroundColor: formatted.swatch }}
                    title={formatted.text}
                  />
                )}
                <span class="computed-prop-val">{formatted.text}</span>
              </span>
              <span class="css-semi">;</span>
            </div>
          ))
        )}
      </div>
    </div>
  );
}
