import type { ComponentChildren } from 'preact';
import {
  formatBorderCss,
  formatColorCss,
  formatColorRgba,
  formatEdgeValuesShorthand,
  formatStyleEnum,
  isColorObject,
  isEdgeValuesObject,
  isUnsetOptional,
  toKebabCase,
  unwrapOptional,
} from '../utils';

interface PropertyTableProps {
  data: Record<string, any>;
  title?: string;
  highlightValues?: boolean;
  hideUnset?: boolean;
}

function getEdgesSides(val: any): [string, any][] | null {
  if (typeof val !== 'object' || val === null) return null;
  if (
    val.Top !== undefined &&
    val.Right !== undefined &&
    val.Bottom !== undefined &&
    val.Left !== undefined
  ) {
    return [
      ['Top', val.Top],
      ['Right', val.Right],
      ['Bottom', val.Bottom],
      ['Left', val.Left],
    ];
  }
  if (
    val.top !== undefined &&
    val.right !== undefined &&
    val.bottom !== undefined &&
    val.left !== undefined
  ) {
    return [
      ['top', val.top],
      ['right', val.right],
      ['bottom', val.bottom],
      ['left', val.left],
    ];
  }
  return null;
}

export function PropertyTable({ data, title, highlightValues, hideUnset }: PropertyTableProps) {
  const rawEntries = data ? Object.entries(data) : [];
  const entries = (
    hideUnset
      ? rawEntries.filter(([_, v]) => v !== null && v !== undefined && !isUnsetOptional(v))
      : rawEntries
  ).sort(([a], [b]) => a.localeCompare(b));

  if (!data || entries.length === 0) {
    return (
      <div class="property-table-section">
        {title && <div class="section-header">{title}</div>}
        <div class="empty-msg">{hideUnset ? 'No properties set' : 'No properties to display'}</div>
      </div>
    );
  }

  const formatPlainText = (val: any, key?: string, parentKey?: string): string => {
    if (val === null || val === undefined) return '—';

    const opt = unwrapOptional(val);
    if (!opt.set) return '—';
    const unwrapped = opt.value;
    if (unwrapped === null || unwrapped === undefined) return '—';

    if (toKebabCase(key || '') === 'border') {
      return formatBorderCss(unwrapped).text;
    }

    if (isColorObject(unwrapped)) {
      return formatColorRgba(unwrapped);
    }

    const enumLabel = formatStyleEnum(key, unwrapped, parentKey);
    if (enumLabel !== null) {
      return enumLabel;
    }

    if (isEdgeValuesObject(unwrapped)) {
      return formatEdgeValuesShorthand(unwrapped);
    }

    const edges = getEdgesSides(unwrapped);
    if (edges) {
      return edges
        .map(([sideKey, sideVal]) => {
          const sEnum = formatStyleEnum(sideKey, sideVal, key);
          if (sEnum !== null) return sEnum;
          if (isColorObject(sideVal)) return formatColorRgba(sideVal);
          return formatPlainText(sideVal, sideKey, key);
        })
        .join(' ');
    }

    if (typeof unwrapped === 'object') {
      if (Array.isArray(unwrapped)) {
        if (unwrapped.length === 0) return '[]';
        return unwrapped.map((item) => formatPlainText(item, undefined, key)).join(' | ');
      }
      const subEntries = Object.entries(unwrapped)
        .map(([k, v]) => {
          const formatted = formatPlainText(v, k, key);
          if (formatted === '—') return null;
          return `${k}: ${formatted}`;
        })
        .filter((x) => x !== null);
      if (subEntries.length === 0) return '—';
      return subEntries.join(', ');
    }

    return String(unwrapped);
  };

  const renderValue = (val: any, key?: string, parentKey?: string): ComponentChildren => {
    if (val === null || val === undefined) return '—';

    const opt = unwrapOptional(val);
    if (!opt.set) return '—';
    const unwrapped = opt.value;
    if (unwrapped === null || unwrapped === undefined) return '—';

    if (toKebabCase(key || '') === 'border') {
      const b = formatBorderCss(unwrapped);
      return (
        <span class="prop-color-wrap">
          {b.swatch && <span class="color-swatch" style={{ backgroundColor: b.swatch }} title={b.swatch} />}
          <span>{b.text}</span>
        </span>
      );
    }

    if (isColorObject(unwrapped)) {
      const c = formatColorCss(unwrapped);
      return (
        <span class="prop-color-wrap">
          {c.swatch && <span class="color-swatch" style={{ backgroundColor: c.swatch }} title={c.text} />}
          <span>{c.text}</span>
        </span>
      );
    }

    const enumLabel = formatStyleEnum(key, unwrapped, parentKey);
    if (enumLabel !== null) {
      return enumLabel;
    }

    const edges = getEdgesSides(unwrapped);
    if (edges) {
      const hasColor = edges.some(([_, sv]) => isColorObject(unwrapOptional(sv).value));
      if (!hasColor) {
        return edges
          .map(([sideKey, sideVal]) => formatPlainText(sideVal, sideKey, key))
          .join(' ');
      }
      const activeSides = edges.filter(([_, sv]) => {
        const u = unwrapOptional(sv);
        return u.set && u.value !== null && u.value !== undefined;
      });
      if (activeSides.length === 0) return '—';
      return (
        <span class="prop-inline-list">
          {activeSides.map(([sideKey, sideVal], idx) => (
            <span key={sideKey} class="prop-inline-item">
              {idx > 0 && ', '}
              <span class="prop-subkey">{sideKey}: </span>
              {renderValue(sideVal, sideKey, key)}
            </span>
          ))}
        </span>
      );
    }

    if (typeof unwrapped === 'object') {
      if (Array.isArray(unwrapped)) {
        if (unwrapped.length === 0) return '[]';
        return (
          <span class="prop-inline-list">
            {unwrapped.map((item, idx) => (
              <span key={idx}>
                {idx > 0 && ' | '}
                {renderValue(item, undefined, key)}
              </span>
            ))}
          </span>
        );
      }

      const subEntries = Object.entries(unwrapped).filter(([k, v]) => {
        if (v === null || v === undefined || isUnsetOptional(v)) return false;
        return formatPlainText(v, k, key) !== '—';
      });
      if (subEntries.length === 0) return '—';

      return (
        <span class="prop-inline-list">
          {subEntries.map(([k, v], idx) => (
            <span key={k} class="prop-inline-item">
              {idx > 0 && ', '}
              <span class="prop-subkey">{k}: </span>
              {renderValue(v, k, key)}
            </span>
          ))}
        </span>
      );
    }

    return String(unwrapped);
  };

  const isDefaultValue = (val: string) => {
    const defaults = [
      '0',
      'none',
      'auto',
      'inherit',
      'initial',
      'transparent',
      'false',
      '0 0 0 0',
      '—',
      '[]',
    ];
    return defaults.includes(val.toLowerCase());
  };

  return (
    <div class="property-table-section">
      {title && <div class="section-header">{title}</div>}
      <table class="props-table">
        <tbody>
          {entries.map(([key, value]) => {
            const plain = formatPlainText(value, key);
            const isMuted = highlightValues && isDefaultValue(plain);
            return (
              <tr key={key} class={isMuted ? 'prop-row-muted' : ''}>
                <td class="prop-name">{key}</td>
                <td class={`prop-value ${highlightValues && !isMuted ? 'highlight' : ''}`}>
                  {renderValue(value, key)}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
