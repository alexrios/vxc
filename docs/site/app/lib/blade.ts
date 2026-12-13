/** Each tip's horizontal position from the start of the first line and its height relative to the centre. */
export type Cut = { x: number; y: number };

/** The strip above a blade moves up by a fraction of the space between the two brims. */
export function stripBounds(cuts: readonly Cut[], hat: number) {
  const current = cuts[hat]!;
  const above = cuts[hat + 1];
  const gap = 0.62;
  return {
    from: hat ? current.x : undefined,
    until: above?.x,
    ceiling: above?.y,
    floor: hat ? current.y + (current.y - cuts[hat - 1]!.y) * gap : undefined,
    lift: current.y * gap,
  };
}

type Projection = Pick<DOMMatrix, 'a' | 'b' | 'e' | 'f'>;
type Band = { left: number; right: number; center: number; radius: number };
type Stroke = { length: number; path: string };

/** Strongest swing mark per blade and row, retained until the layout changes. */
export type SwingCuts = Map<string, Stroke>;

/** Intersect the actual tip-to-crown segment with a band of lettering in title coordinates. */
export function bladeStroke(edge: Projection, tip: number, crown: number, band: Band, thickness: number): Stroke | null {
  const { a, b, e, f } = edge;
  if (a <= 0 || !b) return null;
  const slope = b / a;
  const middle = e + (band.center - f) / slope;
  const half = band.radius / Math.abs(slope);
  const left = Math.max(band.left, e + tip * a, middle - half);
  const right = Math.min(band.right, e + crown * a, middle + half);
  if (right <= left) return null;
  const y = f + (left - e) * slope - thickness / 2;
  const length = right - left;
  const drop = length * slope;
  return { length, path: `M${left} ${y}l${length} ${drop}v${thickness}l${-length} ${-drop}Z` };
}

function lettering(title: HTMLElement, box: DOMRect, size: number, cuts: readonly Cut[]) {
  const targets = title.querySelectorAll('.slice-top, .slice-bottom, .answer .drawn-line');
  const bands: (Band & { row: string })[] = [];
  let answer = 0;
  for (const node of targets) {
    const rect = node.getBoundingClientRect();
    const strip = node.closest<HTMLElement>('.slice-strip');
    const side = strip ? -1 : node.classList.contains('slice-bottom') ? 1 : 0;
    const center = rect.top - box.top + rect.height / 2 + side * size * 0.21;
    const radius = size * (side ? 0.14 : 0.32);
    const left = rect.left - box.left;
    const right = rect.right - box.left;
    if (!strip) {
      bands.push({ row: side ? 'bottom' : `line-${answer++}`, left, right, center, radius });
      continue;
    }
    const hat = Number(strip.dataset.cut);
    const { from, until, ceiling, floor } = stripBounds(cuts, hat);
    const bounds = strip.getBoundingClientRect();
    const mid = bounds.top - box.top + bounds.height / 2;
    const start = Math.max(left, bounds.left - box.left + (from ?? -Infinity));
    const end = Math.min(right, bounds.left - box.left + (until ?? Infinity));
    const bottom = Math.min(center + radius, mid + (floor ?? Infinity));
    const add = (x: number, stop: number, top: number) => {
      if (stop > x && bottom > top) bands.push({ row: `top-${hat}`, left: x, right: stop, center: (top + bottom) / 2, radius: (bottom - top) / 2 });
    };
    const top = rect.top - box.top + size * 0.12;
    add(start, end, top);
    add(Math.max(start, end), right, Math.max(top, mid + (ceiling ?? -Infinity)));
  }
  return bands;
}

/** Trace each moving blade independently, retaining earlier contacts on the return swing. */
export function cutOnSwing(fig: HTMLElement, name: string, crown: number, tips: readonly Cut[], swings: { current: SwingCuts }) {
  const title = fig.closest('.hero')?.querySelector<HTMLElement>('h1.display');
  const blades = [...fig.querySelectorAll<SVGPathElement>('.pet-brim[data-blade] .pet-brim-line')];
  const mask = fig.querySelector<SVGMaskElement>('.pet-swings');
  const path = mask?.querySelector('path');
  if (!title || !blades.length || !mask || !path) return;
  const cuts = swings.current;
  const animation = fig.getAnimations().find((item) => (item as CSSAnimation).animationName === name);
  if (!animation) return;
  const size = parseFloat(getComputedStyle(title).fontSize);
  const box = title.getBoundingClientRect();
  const bands = lettering(title, box, size, tips);
  const edges = blades.map((blade) => ({ blade, tip: blade.getPointAtLength(0).x }));

  path.setAttribute('transform', `scale(${1 / box.width} ${1 / box.height})`);
  const follow = () => {
    if (cuts !== swings.current || !fig.isConnected || animation.playState !== 'running') return;
    requestAnimationFrame(follow);
    const bounds = title.getBoundingClientRect();
    let changed = false;
    for (const [hat, { blade, tip }] of edges.entries()) {
      const matrix = blade.getScreenCTM();
      if (!matrix) continue;
      const { a, b, e, f } = matrix;
      const edge = { a, b, e: e - bounds.left, f: f - bounds.top };
      for (const band of bands) {
        const key = `${hat}:${band.row}`;
        const stroke = bladeStroke(edge, tip, crown, band, size * 0.058);
        if (!stroke || stroke.length <= (cuts.get(key)?.length ?? 0)) continue;
        cuts.set(key, stroke);
        changed = true;
      }
    }
    if (changed) {
      const gaps = [...cuts.values()].map((stroke) => stroke.path).join('');
      path.setAttribute('d', gaps);
      title.style.maskImage = `url("#${mask.id}")`;
    }
  };
  follow();
}
