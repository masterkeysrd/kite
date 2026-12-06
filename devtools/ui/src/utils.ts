export interface ExtensionSnapshot {
  id: string;
  title: string;
  payload?: any;
}

export function nodeUniqueId(node: any): string {
  if (!node) return '';
  const kind = node.kind || 'unknown';
  const name = node.name || 'unnamed';
  const id = node.id || '';
  const x = node.rect?.Origin?.X ?? 0;
  const y = node.rect?.Origin?.Y ?? 0;
  return `${kind}:${name}:${id}:${x},${y}`;
}

export function findNodeByIdInPayload(payload: any, id: string): any {
  if (!payload) return null;
  let found = findNodeById(payload.dom, id);
  if (found) return found;
  if (payload.overlays) {
    for (const overlay of payload.overlays) {
      found = findNodeById(overlay, id);
      if (found) return found;
    }
  }
  return null;
}

function findNodeById(node: any, id: string): any {
  if (!node) return null;
  if (nodeUniqueId(node) === id) return node;
  if (node.children) {
    for (const child of node.children) {
      const found = findNodeById(child, id);
      if (found) return found;
    }
  }
  return null;
}

export function findNodeByKeyInPayload(payload: any, key: string): any {
  if (!payload || !key) return null;
  let found = findNodeByKey(payload.dom, key);
  if (found) return found;
  if (payload.overlays) {
    for (const overlay of payload.overlays) {
      found = findNodeByKey(overlay, key);
      if (found) return found;
    }
  }
  return null;
}

function findNodeByKey(node: any, key: string): any {
  if (!node) return null;
  if (node.key === key) return node;
  if (node.children) {
    for (const child of node.children) {
      const found = findNodeByKey(child, key);
      if (found) return found;
    }
  }
  return null;
}

export function subtreeContainsId(node: any, id: string | null): boolean {
  if (!node || !id || !Array.isArray(node.children)) return false;
  for (const child of node.children) {
    if (nodeUniqueId(child) === id || subtreeContainsId(child, id)) {
      return true;
    }
  }
  return false;
}

export interface FoundFragment {
  fragment: any;
  absOrigin: { X: number; Y: number };
  isOverlay: boolean;
}

export function findFragmentByIdInPayload(payload: any, id: string | null): FoundFragment | null {
  if (!payload || !id) return null;
  if (payload.fragments) {
    const found = findFragmentById(payload.fragments, 'frag-0', { X: 0, Y: 0 }, id, false);
    if (found) return found;
  }
  if (Array.isArray(payload.overlayFragments)) {
    for (let i = 0; i < payload.overlayFragments.length; i++) {
      const found = findFragmentById(
        payload.overlayFragments[i],
        `overlay-frag-${i}`,
        { X: 0, Y: 0 },
        id,
        true,
      );
      if (found) return found;
    }
  }
  return null;
}

function findFragmentById(
  frag: any,
  curId: string,
  parentOrigin: { X: number; Y: number },
  targetId: string,
  isOverlay: boolean,
): FoundFragment | null {
  if (!frag) return null;
  const ox = frag.offset?.X ?? frag.Offset?.X ?? frag.offset?.x ?? 0;
  const oy = frag.offset?.Y ?? frag.Offset?.Y ?? frag.offset?.y ?? 0;
  const absOrigin = { X: parentOrigin.X + ox, Y: parentOrigin.Y + oy };

  if (curId === targetId) {
    return { fragment: frag, absOrigin, isOverlay };
  }

  if (Array.isArray(frag.children)) {
    for (let i = 0; i < frag.children.length; i++) {
      const found = findFragmentById(
        frag.children[i],
        `${curId}-${i}`,
        absOrigin,
        targetId,
        isOverlay,
      );
      if (found) return found;
    }
  }
  return null;
}

export function isUnsetOptional(val: any): boolean {
  return typeof val === 'object' && val !== null && 'Val' in val && 'Set' in val && !val.Set;
}

export function unwrapOptional(val: any): { set: boolean; value: any } {
  if (typeof val === 'object' && val !== null && 'Val' in val && 'Set' in val) {
    return { set: Boolean(val.Set), value: val.Set ? val.Val : null };
  }
  return { set: true, value: val };
}

export function toKebabCase(name: string): string {
  return name
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2')
    .replace(/([A-Z])([A-Z][a-z])/g, '$1-$2')
    .toLowerCase();
}

export function isColorObject(val: any): boolean {
  if (typeof val !== 'object' || val === null || Array.isArray(val)) return false;
  if (('R' in val && 'G' in val && 'B' in val) || ('r' in val && 'g' in val && 'b' in val)) {
    return true;
  }
  // Handle Go's color.Transparent / color.Alpha { A: 0 }
  const keys = Object.keys(val);
  if (keys.length === 1 && (keys[0] === 'A' || keys[0] === 'a')) {
    return true;
  }
  return false;
}

export function isTransparentColor(val: any): boolean {
  if (!isColorObject(val)) return false;
  const a = val.A ?? val.a;
  return a === 0;
}

export function isColorKey(key?: string): boolean {
  if (!key) return false;
  const k = key.toLowerCase().replace(/-/g, '');
  return (
    k === 'foreground' ||
    k === 'background' ||
    k === 'selectionforeground' ||
    k === 'selectionbackground' ||
    k === 'color' ||
    k === 'trackcolor' ||
    k === 'thumbcolor'
  );
}

export function isTerminalDefaultColor(val: any, key?: string): boolean {
  return (
    isColorKey(key) &&
    typeof val === 'object' &&
    val !== null &&
    !Array.isArray(val) &&
    Object.keys(val).length === 0
  );
}

function toHexByte(n: number): string {
  const clamped = Math.max(0, Math.min(255, Math.round(n)));
  return clamped.toString(16).padStart(2, '0');
}

export function formatColorCss(val: any): { text: string; swatch?: string } {
  if (isTransparentColor(val)) {
    return { text: 'transparent' };
  }
  const r = val.R ?? val.r ?? 0;
  const g = val.G ?? val.g ?? 0;
  const b = val.B ?? val.b ?? 0;
  const aRaw = val.A ?? val.a;
  if (aRaw === undefined || aRaw === 255) {
    const hex = `#${toHexByte(r)}${toHexByte(g)}${toHexByte(b)}`;
    return { text: hex, swatch: hex };
  }
  const alpha = parseFloat((aRaw / 255).toFixed(2));
  const rgba = `rgba(${r}, ${g}, ${b}, ${alpha})`;
  return { text: rgba, swatch: rgba };
}

export function formatColorRgba(val: any): string {
  return formatColorCss(val).text;
}

const ALIGN_ENUM: Record<number, string> = {
  0: 'auto',
  1: 'flex-start',
  2: 'flex-end',
  3: 'center',
  4: 'stretch',
  5: 'baseline',
};

const OVERFLOW_ENUM: Record<number, string> = {
  0: 'visible',
  1: 'hidden',
  2: 'scroll',
  3: 'clip',
  4: 'auto',
};

const BORDER_STYLE_ENUM: Record<number, string> = {
  0: 'none',
  1: 'single',
  2: 'double',
  3: 'rounded',
  4: 'thick',
  5: 'ascii',
  6: 'custom',
};

const STYLE_ENUM_MAP: Record<string, Record<number, string>> = {
  display: {
    0: 'block',
    1: 'flex',
    2: 'inline',
    3: 'inline-block',
    4: 'inline-flex',
    5: 'none',
    6: 'list-item',
    7: 'table',
    8: 'grid',
    9: 'table-header-group',
    10: 'table-row-group',
    11: 'table-footer-group',
    12: 'table-row',
    13: 'table-cell',
  },
  flexdirection: {
    0: 'row',
    1: 'column',
    2: 'row-reverse',
    3: 'column-reverse',
  },
  flexwrap: {
    0: 'nowrap',
    1: 'wrap',
  },
  justifycontent: {
    0: 'flex-start',
    1: 'flex-end',
    2: 'center',
    3: 'space-between',
    4: 'space-around',
    5: 'space-evenly',
  },
  alignitems: ALIGN_ENUM,
  aligncontent: ALIGN_ENUM,
  alignself: ALIGN_ENUM,
  textalign: {
    0: 'left',
    1: 'center',
    2: 'right',
  },
  textwrap: {
    0: 'word',
    1: 'char',
    2: 'none',
  },
  textoverflow: {
    0: 'clip',
    1: 'ellipsis',
  },
  whitespace: {
    0: 'normal',
    1: 'pre',
    2: 'pre-wrap',
    3: 'nowrap',
  },
  wordbreak: {
    0: 'normal',
    1: 'break-all',
    2: 'keep-all',
  },
  overflowwrap: {
    0: 'normal',
    1: 'anywhere',
    2: 'break-word',
  },
  overflowx: OVERFLOW_ENUM,
  overflowy: OVERFLOW_ENUM,
  liststyletype: {
    0: 'inherit',
    1: 'none',
    2: 'disc',
    3: 'circle',
    4: 'square',
    5: 'decimal',
  },
  shape: {
    0: 'block',
    1: 'bar',
    2: 'underline',
  },
  borderstyle: BORDER_STYLE_ENUM,
};

export function formatStyleEnum(key: string | undefined, val: any, parentKey?: string): string | null {
  if (typeof val !== 'number') return null;
  const k = (key ?? '').toLowerCase().replace(/-/g, '');
  const pk = (parentKey ?? '').toLowerCase().replace(/-/g, '');
  if (pk === 'styles') {
    return BORDER_STYLE_ENUM[val] ?? null;
  }
  if (k === 'style' && (pk === 'top' || pk === 'right' || pk === 'bottom' || pk === 'left' || pk === 'border')) {
    return BORDER_STYLE_ENUM[val] ?? null;
  }
  const map = STYLE_ENUM_MAP[k];
  return map ? (map[val] ?? null) : null;
}

export function isEdgeValuesObject(val: any): boolean {
  if (typeof val !== 'object' || val === null || Array.isArray(val)) return false;
  return (
    ('Top' in val && 'Right' in val && 'Bottom' in val && 'Left' in val) ||
    ('top' in val && 'right' in val && 'bottom' in val && 'left' in val)
  );
}

export function formatEdgeValuesShorthand(val: any): string {
  const top = val.Top ?? val.top ?? 0;
  const right = val.Right ?? val.right ?? 0;
  const bottom = val.Bottom ?? val.bottom ?? 0;
  const left = val.Left ?? val.left ?? 0;
  if (top === right && right === bottom && bottom === left) {
    return String(top);
  }
  if (top === bottom && left === right) {
    return `${top} ${right}`;
  }
  return `${top} ${right} ${bottom} ${left}`;
}

export interface FormattedBorder {
  text: string;
  swatch?: string;
}

export function formatBorderCss(val: any): FormattedBorder {
  if (typeof val !== 'object' || val === null) {
    return { text: 'none' };
  }
  const edges = val.edges ?? val.Edges ?? {};
  const styles = val.styles ?? val.Styles ?? {};
  const colors = val.colors ?? val.Colors ?? {};

  const sideDefs: { key: string; pascal: string }[] = [
    { key: 'top', pascal: 'Top' },
    { key: 'right', pascal: 'Right' },
    { key: 'bottom', pascal: 'Bottom' },
    { key: 'left', pascal: 'Left' },
  ];

  const activeSides: { side: string; styleName: string; colorObj: any }[] = [];
  for (const s of sideDefs) {
    const edgeOn = Boolean(edges[s.key] ?? edges[s.pascal]);
    const styleCode = styles[s.key] ?? styles[s.pascal] ?? 0;
    if (edgeOn && styleCode > 0) {
      const styleName = BORDER_STYLE_ENUM[styleCode] ?? String(styleCode);
      const colorVal = colors[s.key] ?? colors[s.pascal];
      activeSides.push({ side: s.key, styleName, colorObj: colorVal });
    }
  }

  if (activeSides.length === 0) {
    return { text: 'none' };
  }

  const uniqueStyles = Array.from(new Set(activeSides.map((a) => a.styleName)));
  const styleText = uniqueStyles.length === 1 ? uniqueStyles[0] : uniqueStyles.join('/');

  let colorText = '';
  let swatch: string | undefined;
  for (const a of activeSides) {
    if (a.colorObj && isColorObject(a.colorObj) && !isTransparentColor(a.colorObj)) {
      const c = formatColorCss(a.colorObj);
      colorText = ` ${c.text}`;
      swatch = c.swatch;
      break;
    }
  }

  const sideSuffix =
    activeSides.length < 4 ? ` (${activeSides.map((a) => a.side).join(' ')})` : '';

  return {
    text: `1px ${styleText}${colorText}${sideSuffix}`,
    swatch,
  };
}

export function formatFlexValue(val: any): string {
  const grow = val.Grow ?? val.grow ?? 0;
  const shrink = val.Shrink ?? val.shrink ?? 1;
  const basis = val.Basis ?? val.basis ?? 'auto';
  return `${grow} ${shrink} ${basis}`;
}

export function formatGapValue(val: any): string {
  const row = val.Row ?? val.row ?? 0;
  const col = val.Column ?? val.column ?? 0;
  return row === col ? String(row) : `${row} ${col}`;
}

export function formatGridPlacement(val: any): string {
  const span = val.Span ?? val.span ?? 0;
  const start = val.Start ?? val.start ?? 0;
  const end = val.End ?? val.end ?? 0;
  if (span === 0 && start === 0 && end === 0) {
    return 'auto';
  }
  if (start > 0 && end > 0) {
    return `${start} / ${end}`;
  }
  if (start > 0 && span > 0) {
    return `${start} / span ${span}`;
  }
  if (span > 0) {
    return `span ${span}`;
  }
  if (start > 0) {
    return String(start);
  }
  return `auto / ${end}`;
}

export function formatCursorCss(val: any): { text: string; swatch?: string } {
  const shapeOpt = unwrapOptional(val.Shape ?? val.shape);
  const blinkOpt = unwrapOptional(val.Blink ?? val.blink);
  const colorOpt = unwrapOptional(val.Color ?? val.color);

  const parts: string[] = [];
  if (shapeOpt.set && shapeOpt.value !== null && shapeOpt.value !== undefined) {
    parts.push(STYLE_ENUM_MAP.shape[shapeOpt.value] ?? String(shapeOpt.value));
  }
  if (blinkOpt.set && blinkOpt.value !== null && blinkOpt.value !== undefined) {
    parts.push(blinkOpt.value ? 'blink' : 'steady');
  }
  let swatch: string | undefined;
  if (
    colorOpt.set &&
    colorOpt.value &&
    isColorObject(colorOpt.value) &&
    !isTransparentColor(colorOpt.value)
  ) {
    const c = formatColorCss(colorOpt.value);
    parts.push(c.text);
    swatch = c.swatch;
  }

  return {
    text: parts.length > 0 ? parts.join(' ') : 'auto',
    swatch,
  };
}

export function formatScrollbarCss(val: any): string {
  const xOpt = unwrapOptional(val.X ?? val.x);
  const yOpt = unwrapOptional(val.Y ?? val.y);
  const parts: string[] = [];
  if (xOpt.set && xOpt.value) parts.push('x');
  if (yOpt.set && yOpt.value) parts.push('y');
  return parts.length > 0 ? parts.join(' ') : 'none';
}

export interface FormattedCssValue {
  text: string;
  swatch?: string;
}

export function formatStyleDeclarationValue(key: string, rawVal: any): FormattedCssValue {
  const opt = unwrapOptional(rawVal);
  if (!opt.set || opt.value === null || opt.value === undefined) {
    return { text: isColorKey(key) ? 'none' : 'none' };
  }
  const val = opt.value;
  const kebab = toKebabCase(key);

  if (kebab === 'border') {
    return formatBorderCss(val);
  }
  if (kebab === 'padding' || kebab === 'margin' || isEdgeValuesObject(val)) {
    return { text: formatEdgeValuesShorthand(val) };
  }
  if (kebab === 'flex' && typeof val === 'object') {
    return { text: formatFlexValue(val) };
  }
  if (kebab === 'gap' && typeof val === 'object') {
    return { text: formatGapValue(val) };
  }
  if ((kebab === 'grid-column' || kebab === 'grid-row') && typeof val === 'object') {
    return { text: formatGridPlacement(val) };
  }
  if (kebab === 'grid-template-columns' || kebab === 'grid-template-rows') {
    if (!Array.isArray(val) || val.length === 0) {
      return { text: 'none' };
    }
    return { text: val.join(' ') };
  }
  if (kebab === 'cursor' && typeof val === 'object') {
    return formatCursorCss(val);
  }
  if (kebab === 'scrollbar' && typeof val === 'object') {
    return { text: formatScrollbarCss(val) };
  }
  if (isTerminalDefaultColor(val, kebab)) {
    return { text: 'default' };
  }
  if (isColorObject(val)) {
    return formatColorCss(val);
  }
  if (typeof val === 'number') {
    const enumLabel = formatStyleEnum(key, val);
    if (enumLabel !== null) {
      return { text: enumLabel };
    }
    return { text: String(val) };
  }
  if (typeof val === 'boolean' || typeof val === 'string') {
    return { text: String(val) };
  }
  if (Array.isArray(val)) {
    return { text: val.length === 0 ? 'none' : val.map((v) => String(v)).join(' ') };
  }
  if (typeof val === 'object') {
    const parts = Object.entries(val)
      .filter(([_, v]) => !isUnsetOptional(v) && v !== null && v !== undefined)
      .map(([k, v]) => `${toKebabCase(k)}: ${formatStyleDeclarationValue(k, v).text}`);
    return { text: parts.length > 0 ? parts.join(', ') : 'none' };
  }
  return { text: String(val) };
}

export function getRectSize(rect: any): { width: number; height: number } {
  if (!rect) return { width: 0, height: 0 };
  const width = Math.round(rect.Size?.Width ?? rect.size?.Width ?? rect.Size?.width ?? rect.size?.width ?? rect.width ?? 0);
  const height = Math.round(rect.Size?.Height ?? rect.size?.Height ?? rect.Size?.height ?? rect.size?.height ?? rect.height ?? 0);
  return { width, height };
}
