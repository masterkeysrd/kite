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
    if (rawKey === 'Pseudo' || rawKey === 'pseudo') {
      continue;
    }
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
    if (rawKey === 'Pseudo' || rawKey === 'pseudo') {
      continue;
    }
    if (rawVal === null || rawVal === undefined || isUnsetOptional(rawVal)) {
      continue;
    }
    keys.add(toKebabCase(rawKey));
  }
  return keys;
}

const FORCEABLE_PSEUDO_STATES = [
  'hover',
  'focus',
  'focus-visible',
  'focus-within',
  'active',
  'disabled',
  'checked',
  'indeterminate',
] as const;

const PSEUDO_SELECTOR_ORDER: Record<string, number> = {
  ':hover': 0,
  ':focus-within': 1,
  ':focus': 2,
  ':focus-visible': 3,
  ':active': 4,
  ':checked': 5,
  ':indeterminate': 6,
  ':disabled': 7,
  '::selection': 8,
};

interface PseudoRuleBlockEntry {
  selector: string;
  decls: DeclEntry[];
  active: boolean | null;
}

function isPseudoSelectorActive(selector: string, activeStates: Set<string>): boolean | null {
  if (selector.startsWith('::')) {
    return null;
  }
  const parts = selector
    .split(':')
    .map((p) => p.trim().toLowerCase())
    .filter(Boolean);
  if (parts.length === 0) {
    return null;
  }
  return parts.every((part) => activeStates.has(part));
}

function collectPseudoRuleBlocks(
  styleObj: Record<string, any> | undefined,
  overriddenByKeys: Set<string>,
  activeStates: Set<string>,
): PseudoRuleBlockEntry[] {
  const pseudoMap = styleObj?.Pseudo ?? styleObj?.pseudo;
  if (!pseudoMap || typeof pseudoMap !== 'object') return [];

  const entries: PseudoRuleBlockEntry[] = [];
  for (const [selector, ruleStyle] of Object.entries(pseudoMap)) {
    if (!ruleStyle || typeof ruleStyle !== 'object') continue;
    const decls = collectStyleDeclarations(ruleStyle as Record<string, any>, overriddenByKeys);
    if (decls.length === 0) continue;
    entries.push({
      selector,
      decls,
      active: isPseudoSelectorActive(selector, activeStates),
    });
  }

  return entries.sort((a, b) => {
    const oa = PSEUDO_SELECTOR_ORDER[a.selector] ?? 100;
    const ob = PSEUDO_SELECTOR_ORDER[b.selector] ?? 100;
    if (oa !== ob) return oa - ob;
    return a.selector.localeCompare(b.selector);
  });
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
  pseudoState,
}: {
  selector: string;
  tag?: string;
  decls: DeclEntry[];
  alwaysShow?: boolean;
  pseudoState?: 'active' | 'inactive';
}) {
  if (!alwaysShow && decls.length === 0) return null;

  const blockClass = [
    'css-rule-block',
    pseudoState === 'active' ? 'css-rule-pseudo-active' : '',
    pseudoState === 'inactive' ? 'css-rule-pseudo-inactive' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <div class={blockClass}>
      <div class="css-rule-header">
        <span class="css-selector">{selector}</span>
        {tag && <span class="css-selector-tag"> [{tag}]</span>}
        {pseudoState === 'active' && <span class="css-pseudo-active-tag">active</span>}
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

export function StylesPanel({
  node,
  hasPseudo,
  onTogglePseudo,
}: {
  node: any;
  hasPseudo?: boolean;
  onTogglePseudo?: (nodeKey: string, state: string, enabled: boolean) => void;
}) {
  const [filter, setFilter] = useState('');
  const [hovOpen, setHovOpen] = useState(false);
  const q = filter.trim().toLowerCase();
  const matches = declarationMatcher(q);

  const activeStates = new Set<string>(Array.isArray(node.states) ? node.states : []);
  const forcedStates: string[] = Array.isArray(node.forcedStates) ? node.forcedStates : [];
  const forcedStateSet = new Set<string>(forcedStates);
  const canForcePseudo = Boolean(hasPseudo && node.key && onTogglePseudo);
  const showForcePanel = canForcePseudo && (hovOpen || forcedStates.length > 0);

  const rawKeys = extractSetKeySet(node.raw);
  const intrinsicKeys = extractSetKeySet(node.intrinsic);
  const defaultOverriddenBy = new Set<string>([...rawKeys, ...intrinsicKeys]);

  const rawDeclsAll = collectStyleDeclarations(node.raw, intrinsicKeys);
  const intrinsicDeclsAll = collectStyleDeclarations(node.intrinsic, new Set());
  const defaultDeclsAll = collectStyleDeclarations(node.default, defaultOverriddenBy);

  const rawPseudoAll = collectPseudoRuleBlocks(node.raw, intrinsicKeys, activeStates);
  const defaultPseudoAll = collectPseudoRuleBlocks(node.default, defaultOverriddenBy, activeStates);

  const filterDecls = (list: DeclEntry[]) => (q ? list.filter(matches) : list);
  const filterPseudoBlocks = (blocks: PseudoRuleBlockEntry[], prefix: string) =>
    blocks
      .map((block) => {
        const fullSelector = `${prefix}${block.selector}`;
        if (!q || fullSelector.toLowerCase().includes(q)) {
          return { ...block, fullSelector };
        }
        return { ...block, fullSelector, decls: block.decls.filter(matches) };
      })
      .filter((block) => block.decls.length > 0);

  const rawDecls = filterDecls(rawDeclsAll);
  const intrinsicDecls = filterDecls(intrinsicDeclsAll);
  const defaultDecls = filterDecls(defaultDeclsAll);
  const rawPseudoBlocks = filterPseudoBlocks(rawPseudoAll, 'element');
  const defaultPseudoBlocks = filterPseudoBlocks(defaultPseudoAll, 'default');

  const tagName = node.name || 'element';
  const hasAnyFiltered =
    rawDecls.length > 0 ||
    intrinsicDecls.length > 0 ||
    defaultDecls.length > 0 ||
    rawPseudoBlocks.length > 0 ||
    defaultPseudoBlocks.length > 0;

  return (
    <div class="styles-tab-panel">
      <FilterBar
        value={filter}
        onInput={setFilter}
        panel="Styles"
        rightSlot={
          canForcePseudo ? (
            <button
              type="button"
              class={`hov-toggle-btn ${showForcePanel ? 'active' : ''} ${forcedStates.length > 0 ? 'has-forced' : ''}`}
              onClick={() => setHovOpen((open) => !open)}
              title="Toggle element state (:hov)"
              aria-pressed={showForcePanel}
            >
              :hov
            </button>
          ) : undefined
        }
      />
      {showForcePanel && (
        <div class="force-state-panel">
          <div class="force-state-title">Force element state</div>
          <div class="force-state-grid">
            {FORCEABLE_PSEUDO_STATES.map((st) => {
              const checked = forcedStateSet.has(st);
              return (
                <label key={st} class={`force-state-option ${checked ? 'forced' : ''}`}>
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={(e) => {
                      onTogglePseudo!(node.key, st, (e.target as HTMLInputElement).checked);
                    }}
                  />
                  <span>:{st}</span>
                </label>
              );
            })}
          </div>
        </div>
      )}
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
            {rawPseudoBlocks.map((block) => (
              <CssRuleBlock
                key={`raw-${block.selector}`}
                selector={block.fullSelector}
                decls={block.decls}
                pseudoState={
                  block.active === true ? 'active' : block.active === false ? 'inactive' : undefined
                }
              />
            ))}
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
            {defaultPseudoBlocks.map((block) => (
              <CssRuleBlock
                key={`default-${block.selector}`}
                selector={block.fullSelector}
                tag={tagName}
                decls={block.decls}
                pseudoState={
                  block.active === true ? 'active' : block.active === false ? 'inactive' : undefined
                }
              />
            ))}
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
