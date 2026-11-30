type Side = 'top' | 'right' | 'bottom' | 'left';

const PASCAL_SIDE: Record<Side, 'Top' | 'Right' | 'Bottom' | 'Left'> = {
  top: 'Top',
  right: 'Right',
  bottom: 'Bottom',
  left: 'Left',
};

interface Edges {
  top: number;
  right: number;
  bottom: number;
  left: number;
}

interface BoxMetrics {
  margin: Edges;
  padding: Edges;
  border: Edges;
  x: number;
  y: number;
  w: number | undefined;
  h: number | undefined;
}

function getBorderWidthFromComputed(computed: any, side: Side): number {
  const pSide = PASCAL_SIDE[side];
  const borderObj = computed?.Border ?? computed?.border;
  if (!borderObj) return 0;

  // Support { Border: { Top: { Style: 1 } } }
  const sideObj = borderObj[pSide] ?? borderObj[side];
  if (sideObj && typeof sideObj === 'object' && ('Style' in sideObj || 'style' in sideObj)) {
    return (sideObj.Style ?? sideObj.style ?? 0) > 0 ? 1 : 0;
  }

  // Support Go's style.Border { edges: { top: bool }, styles: { top: BorderStyle } }
  const edges = borderObj.Edges ?? borderObj.edges;
  if (edges && (edges[pSide] !== undefined || edges[side] !== undefined)) {
    return (edges[pSide] ?? edges[side]) ? 1 : 0;
  }

  const styles = borderObj.Styles ?? borderObj.styles;
  if (styles && (styles[pSide] !== undefined || styles[side] !== undefined)) {
    return (styles[pSide] ?? styles[side]) > 0 ? 1 : 0;
  }

  return 0;
}

export function extractBoxMetrics(computed: any, layout?: any): BoxMetrics {
  const m = computed?.Margin ?? computed?.margin ?? {};
  const margin: Edges = {
    top: m.Top ?? m.top ?? 0,
    right: m.Right ?? m.right ?? 0,
    bottom: m.Bottom ?? m.bottom ?? 0,
    left: m.Left ?? m.left ?? 0,
  };

  const p = computed?.Padding ?? computed?.padding ?? {};
  const padding: Edges = {
    top: p.Top ?? p.top ?? 0,
    right: p.Right ?? p.right ?? 0,
    bottom: p.Bottom ?? p.bottom ?? 0,
    left: p.Left ?? p.left ?? 0,
  };

  const border: Edges = {
    top: getBorderWidthFromComputed(computed, 'top'),
    right: getBorderWidthFromComputed(computed, 'right'),
    bottom: getBorderWidthFromComputed(computed, 'bottom'),
    left: getBorderWidthFromComputed(computed, 'left'),
  };

  const w =
    layout?.Size?.Width ??
    layout?.size?.Width ??
    layout?.Size?.width ??
    layout?.size?.width ??
    layout?.width;
  const h =
    layout?.Size?.Height ??
    layout?.size?.Height ??
    layout?.Size?.height ??
    layout?.size?.height ??
    layout?.height;
  const x =
    layout?.Origin?.X ??
    layout?.origin?.X ??
    layout?.Origin?.x ??
    layout?.origin?.x ??
    layout?.Offset?.X ??
    layout?.offset?.X ??
    layout?.Offset?.x ??
    layout?.offset?.x ??
    layout?.x ??
    0;
  const y =
    layout?.Origin?.Y ??
    layout?.origin?.Y ??
    layout?.Origin?.y ??
    layout?.origin?.y ??
    layout?.Offset?.Y ??
    layout?.offset?.Y ??
    layout?.Offset?.y ??
    layout?.offset?.y ??
    layout?.y ??
    0;

  return { margin, padding, border, x, y, w, h };
}

interface BoxModelProps {
  computed: any;
  layout?: any;
  viewport?: { width: number; height: number };
}

export function BoxModel({ computed, layout }: BoxModelProps) {
  if (!computed && !layout) return <div class="box-model-placeholder">No box model data</div>;

  const { margin, padding, border, x, y, w, h } = extractBoxMetrics(computed, layout);
  const hasDims = w !== undefined && h !== undefined;

  return (
    <div class="box-model-wrapper">
      <div class="box-model">
        <div class="bm-layer bm-margin">
          <span class="bm-label">margin</span>
          <div class="bm-values">
            <span class="bm-v-top">{margin.top}</span>
            <div class="bm-middle">
              <span class="bm-v-left">{margin.left}</span>
              <div class="bm-layer bm-border">
                <span class="bm-label">border</span>
                <div class="bm-values">
                  <span class="bm-v-top">{border.top}</span>
                  <div class="bm-middle">
                    <span class="bm-v-left">{border.left}</span>
                    <div class="bm-layer bm-padding">
                      <span class="bm-label">padding</span>
                      <div class="bm-values">
                        <span class="bm-v-top">{padding.top}</span>
                        <div class="bm-middle">
                          <span class="bm-v-left">{padding.left}</span>
                          <div class="bm-layer bm-content">
                            <span class="bm-dims">
                              {hasDims ? `${Math.round(w)} × ${Math.round(h)}` : 'content'}
                            </span>
                            {hasDims && (
                              <span class="bm-origin-badge">@ ({Math.round(x)}, {Math.round(y)})</span>
                            )}
                          </div>
                          <span class="bm-v-right">{padding.right}</span>
                        </div>
                        <span class="bm-v-bottom">{padding.bottom}</span>
                      </div>
                    </div>
                    <span class="bm-v-right">{border.right}</span>
                  </div>
                  <span class="bm-v-bottom">{border.bottom}</span>
                </div>
              </div>
              <span class="bm-v-right">{margin.right}</span>
            </div>
            <span class="bm-v-bottom">{margin.bottom}</span>
          </div>
        </div>
      </div>
    </div>
  );
}
