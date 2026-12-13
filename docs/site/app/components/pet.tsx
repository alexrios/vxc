import { useEffect, useId, useRef, useState, useSyncExternalStore, type CSSProperties, type RefObject } from 'react';
import { flushSync } from 'react-dom';
import { BRIM, BRIM_CUT } from '@/lib/brim';
import { cutOnSwing, type Cut, type SwingCuts } from '@/lib/blade';
import { paperFall } from '@/lib/paper-fall';
import { badge } from '@/lib/skin';
import type { Layer } from '@/lib/tower';

/** The mascot's head under one fedora, cut from the approved art: 2x and 3x WebP with a PNG fallback, at a fixed logical size so the page does not move when it loads; the face sits on the bar and the hat rises above it. Decoration only; the row it sits in names the tool. */
export function PetGlyph() {
  return (
    <picture>
      <source type="image/webp" srcSet="/pet/vx-platypus-glyph1-104.webp 2x, /pet/vx-platypus-glyph1-156.webp 3x" />
      <img className="pet-glyph" src="/pet/vx-platypus-glyph1-104.png" width={46} height={52} alt="" decoding="async" />
    </picture>
  );
}

/** The cut of the peek art: its size in pixels, where the centres of the four bands are from its top (the lime hat's dark band first), the tip of the bottom brim the preview tag hangs from, and the share of its height the paws hang below the top edge of the card. */
export const PEEK = {
  width: 963,
  height: 1222,
  bands: [191, 370, 537, 706],
  edge: 0.03,
  brim: { x: 790, y: 740 },
} as const;

const BRIM_GROWTH = 1.3;
const REACH_PER_BRIM = 130;
const NEXT_START = 0.2;
const START: readonly number[] = [2.1, 1.82, 1.56, 1.32];

/** How far above the bottom brim each hat's brim sits in the art, bottom hat first. */
const BRIM_RISE = [0, -167, -335, -512] as const;

/** How many art pixels each end of a brim may reach before its tip meets that edge of the window. */
export type Room = { left: number; right: number };

/** Where the bottom brim's tips are in the art when it has not grown. */
const BRIM_TIPS = { left: Math.min(...BRIM.outerLeft.map(([x]) => x!)), right: Math.max(...BRIM.outerRight.map(([x]) => x!)) };

const brimWidth = (reach: Room) => BRIM_TIPS.right - BRIM_TIPS.left + reach.left + reach.right;
const lift = (reach: number) => (24 * reach) / (reach + 300);

const OPEN: Room = { left: Infinity, right: Infinity };

const restingBox = (fig: Element) => (fig.closest('.pet-peek[data-poke]') ?? fig).getBoundingClientRect();

const capOf = (fig: Element | null): Room => {
  if (!fig) return OPEN;
  const box = restingBox(fig);
  if (!box.width) return OPEN;
  const scale = box.width / PEEK.width;
  const right = fig.closest('.hero')?.getBoundingClientRect().right ?? window.innerWidth;
  return { left: Math.max(0, BRIM_TIPS.left + box.left / scale), right: Math.max(0, (right - box.left) / scale - BRIM_TIPS.right) };
};

const grown = (brim: number) => (brim - 1) * REACH_PER_BRIM;

const reachOf = (brim: number, room: Room) => ({ left: Math.min(grown(brim), room.left), right: Math.min(grown(brim), room.right) });

const full = (brim: number, room: Room) => grown(brim) >= Math.max(room.left, room.right) - 0.5;

const memory: { brims: readonly number[]; fell: boolean } = { brims: START, fell: false };

const watchers = new Set<() => void>();

const watch = (watcher: () => void) => {
  watchers.add(watcher);
  return () => void watchers.delete(watcher);
};

const read = () => memory.brims;

const unread = () => START;

const grow = (next: readonly number[]) => {
  memory.brims = next;
  watchers.forEach((watcher) => watcher());
};

const brimY = (box: DOMRect, hat: number) => box.top + (PEEK.brim.y + BRIM_RISE[hat]!) * box.height / PEEK.height;
const tagReach = (reach: number, room: number) => Math.min(reach, Math.max(0, room - 270));

function settleBrim(fig: HTMLElement, hat: number, before: number, after: number, room: Room) {
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  const brim = fig.querySelector(`.pet-brim[data-hat="${hat}"]`);
  if (!brim) return;
  const from = reachOf(before, room);
  const to = reachOf(after, room);
  const steel = brim.hasAttribute('data-blade');
  const timing = { duration: 420, easing: steel ? 'cubic-bezier(.2,.7,.25,1)' : 'cubic-bezier(.2,.85,.3,1.22)' };
  const scale = brimWidth(from) / brimWidth(to);
  const shift = BRIM_TIPS.left - from.left - scale * (BRIM_TIPS.left - to.left);
  const start = `translateX(${shift}px) scale(${scale},${steel ? 1 : 1.12})`;
  const disc = brim.querySelector('.pet-brim-disc');
  disc?.animate([{ transform: start }, { transform: 'none' }], timing);
  const unit = restingBox(fig).width / PEEK.width;
  const title = document.querySelector('.hero-copy');
  if (title && from.left !== to.left) {
    const property = `--brim-travel-${hat}`;
    const travel = (to.left - from.left) * unit;
    title.animate([{ [property]: `${travel}px` }, { [property]: '0px' }], timing);
  }
  if (hat === 0) {
    const dx = tagReach(from.right, room.right) - tagReach(to.right, room.right);
    const dy = steel ? 0 : lift(to.right) - lift(from.right);
    fig.querySelector('.pet-tag')?.animate([{ transform: `translate(${dx * unit}px,${dy * unit}px)` }, { transform: 'none' }], timing);
  }
}

/** The widths of the four brims, bottom hat first: each time the visitor leaves the tab the lowest brim that has not yet met the edges of the window grows 1.3 times (a hat above starts at a fifth of the window at once), so it is already wider when they come back; once all four meet the edges the page is cut along all four brims and falls, once. Kept in memory only, so a reload starts over. */
export function useBrims(fig: RefObject<HTMLDivElement | null>) {
  const brims = useSyncExternalStore(watch, read, unread);
  const [room, setRoom] = useState<Room>(OPEN);
  useEffect(() => {
    const measure = () => setRoom(capOf(fig.current));
    measure();
    let fall: number | undefined;
    let pending: { hat: number; before: number } | undefined;
    const visibility = () => {
      const space = capOf(fig.current);
      const now = memory.brims;
      if (document.visibilityState === 'hidden') {
        window.clearTimeout(fall);
        fall = undefined;
        if (space === OPEN) return;
        const at = now.findIndex((brim) => !full(brim, space));
        if (at < 0) return;
        const most = 1 + Math.max(space.left, space.right) / REACH_PER_BRIM;
        const start = at > 0 && now[at]! - 1 < (most - 1) * NEXT_START ? 1 + (most - 1) * NEXT_START : now[at]! * BRIM_GROWTH;
        pending = { hat: at, before: now[at]! };
        flushSync(() => grow(now.map((brim, index) => (index === at ? Math.min(start, most) : brim))));
        return;
      }
      if (pending && fig.current) {
        settleBrim(fig.current, pending.hat, pending.before, now[pending.hat]!, space);
        pending = undefined;
      }
      if (memory.fell || !now.every((brim) => full(brim, space))) return;
      if (!fig.current) return;
      if (fall !== undefined) return;
      fall = window.setTimeout(() => {
        fall = undefined;
        if (!fig.current || memory.fell) return;
        const current = capOf(fig.current);
        if (!memory.brims.every((brim) => full(brim, current))) return;
        const box = restingBox(fig.current);
        memory.fell = true;
        paperFall(BRIM_RISE.map((_, hat) => brimY(box, hat)));
      }, 700);
    };
    window.addEventListener('resize', measure);
    document.addEventListener('visibilitychange', visibility);
    return () => {
      window.clearTimeout(fall);
      window.removeEventListener('resize', measure);
      document.removeEventListener('visibilitychange', visibility);
    };
  }, [fig]);
  return { brims, room };
}

/** The stack of hats the art draws; the labels come from the layers, so a layer more or less than the art has would put a label on no hat. */
export const PEEK_HATS = PEEK.bands.length;

/** The two proportions the stylesheet needs to place the peek: its height over its width, and the share of it that stands below the top edge of the card. */
export const peekStyle = { '--pet-ratio': PEEK.height / PEEK.width, '--pet-edge': PEEK.edge } as CSSProperties;

function profile(reach: Room, height: number, inset: number, steel: boolean) {
  const left = BRIM_TIPS.left - reach.left + inset;
  const right = BRIM_TIPS.right + reach.right - inset;
  const mid = (BRIM_CUT.left + BRIM_CUT.right) / 2;
  const end = (x: number, rise: number) => {
    const shoulder = x + Math.sign(mid - x) * Math.min(Math.abs(mid - x) * 0.52, 180);
    return { x, shoulder, top: -height + 10 - rise, tip: -rise };
  };
  const l = end(left, steel ? 0 : lift(reach.left));
  const r = end(right, steel ? 0 : lift(reach.right));
  return `M${l.x} ${l.tip}
    Q${l.x} ${l.top} ${l.shoulder} ${l.top}
    C${mid} ${-height} ${mid} ${-height} ${r.shoulder} ${r.top}
    Q${r.x} ${r.top} ${r.x} ${r.tip}
    C${r.x} ${height} ${r.shoulder} ${height + 4} ${mid} ${height + 4}
    C${l.shoulder} ${height + 4} ${l.x} ${height} ${l.x} ${l.tip}Z`;
}

function Steel({ reach, id }: { reach: Room; id: string }) {
  const x = BRIM_TIPS.left - reach.left;
  const width = brimWidth(reach);
  return (
    <>
      <clipPath id={`${id}-edge`}><path d={profile(reach, 58, 0, true)} /></clipPath>
      <g clipPath={`url(#${id}-edge)`}>
        <g transform="scale(-1 -0.78)">
          <rect className="pet-brim-teeth" x={-x - width - 96} width={width + 192} height="64" fill={`url(#${id}-tooth)`} />
        </g>
        <rect className="pet-brim-teeth" x={x - 96} width={width + 192} height="64" fill={`url(#${id}-tooth)`} />
      </g>
      <path className="pet-brim-line" d={profile(reach, 35, 0, true)} fill={`url(#${id}-steel)`} />
      <clipPath id={`${id}-face`}><path d={profile(reach, 30, 0, true)} /></clipPath>
      <g clipPath={`url(#${id}-face)`}>
        <g transform={`translate(${x} 0)`}>
          <path className="pet-brim-glint" fill={`url(#${id}-light)`} style={{ '--travel': `${width + 420}px` } as CSSProperties} d="M-380 36l70-72h185l-70 72zm220 0 70-72h42l-70 72z" />
        </g>
      </g>
    </>
  );
}

/** A continuous brim extends from the two tips traced on the bottom hat, raised to the band of each hat and pushed out by reach art pixels on each side. Its rounded ends keep their shape as the centre stretches. The crown clips the back edge so the front passes in one piece over the original brim and the cut in the bottom hat. When it spins, the brim turns to steel, its toothed edges move in opposite directions and a light sweeps along it. */
function Brim({ hat, reach, spin }: { hat: number; reach: Room; spin: boolean }) {
  const id = useId();
  const y = PEEK.brim.y + BRIM_RISE[hat]!;
  const left = BRIM_TIPS.left - reach.left - 16;
  const right = BRIM_TIPS.right + reach.right + 16;
  const band = 'M330 -68 Q318 -48 313 -12 Q512 7 710 -12 Q704 -48 692 -68';
  return (
    <svg className="pet-brim" data-hat={hat} data-top={hat === 3 || undefined} data-blade={spin || undefined} viewBox={`0 0 ${PEEK.width} ${PEEK.height}`} aria-hidden="true">
      <defs>
        {hat === 0 && spin && (
          <mask id={`${id}-swings`} className="pet-swings" x="-50%" y="-100%" width="200%" height="300%" maskContentUnits="objectBoundingBox">
            <rect x="-0.5" y="-1" width="2" height="3" fill="white" />
            <path fill="black" />
          </mask>
        )}
        <linearGradient id={`${id}-lip`} color={spin ? 'var(--pet-steel-hi)' : 'var(--pet-brim-lit)'}>
          <stop stopColor="currentColor" stopOpacity="0" />
          <stop stopColor="currentColor" offset=".15" />
          <stop stopColor="currentColor" offset=".85" />
          <stop stopColor="currentColor" offset="1" stopOpacity="0" />
        </linearGradient>
        <clipPath id={`${id}-crown`}>
          <path d={`${band} H${right} V72 H${left} V-68Z`} />
        </clipPath>
        {spin ? (
          <>
            <linearGradient id={`${id}-steel`} x2="0" y2="1">
              <stop stopColor="var(--pet-steel-hi)" />
              <stop offset=".18" stopColor="var(--pet-steel)" />
              <stop offset=".44" stopColor="var(--pet-steel-hi)" />
              <stop offset=".49" stopColor="var(--pet-steel-dark)" />
              <stop offset=".92" stopColor="var(--pet-steel)" />
              <stop offset="1" stopColor="var(--pet-steel-hi)" />
            </linearGradient>
            <linearGradient id={`${id}-light`} x2="1" y2=".25">
              <stop stopColor="var(--pet-steel-hi)" stopOpacity="0" />
              <stop offset=".5" stopColor="var(--pet-steel-hi)" stopOpacity=".85" />
              <stop offset="1" stopColor="var(--pet-steel-hi)" stopOpacity=".28" />
            </linearGradient>
            <pattern id={`${id}-tooth`} width="96" height="64" patternUnits="userSpaceOnUse">
              <path d="M0 0H96V31L76 32 89 59 67 57 0 29Z" fill="var(--pet-steel)" stroke="var(--pet-line)" strokeWidth="7" strokeLinejoin="round" />
              <path d="M29 34 73 34 82 53 69 51Z" fill="var(--pet-steel-hi)" />
            </pattern>
          </>
        ) : (
          <linearGradient id={`${id}-felt`} x2="0" y2="1">
            <stop stopColor="var(--pet-brim-lit)" />
            <stop offset=".4" stopColor="var(--pet-brim)" />
            <stop offset=".76" stopColor="var(--pet-brim)" />
            <stop offset="1" stopColor="var(--pet-brim-shade)" />
          </linearGradient>
        )}
      </defs>
      <g transform={`translate(0 ${y})`}>
        <path d={band} fill="none" stroke="var(--pet-line)" strokeWidth="14" />
        <g clipPath={`url(#${id}-crown)`}>
          <g className="pet-brim-disc">
            {spin ? <g transform="scale(1 .8)"><Steel reach={reach} id={id} /></g> : (
              <>
                <path className="pet-brim-line" fill="var(--pet-line)" d={profile(reach, 46, 0, false)} />
                <path fill={`url(#${id}-felt)`} d={profile(reach, 31, 17, false)} />
              </>
            )}
          </g>
        </g>
        <path className="pet-brim-lip" d="M265 -12 Q512 10 758 -12" fill="none" stroke={`url(#${id}-lip)`} strokeWidth="8" />
      </g>
    </svg>
  );
}

const BLADE = 'vx-blade';

type Cuts = readonly Cut[];

/** The cut the spinning brim makes in the hero headline, announced by the peek each time the brim grows or the window resizes. */
export function useBladeCuts(): Cuts {
  const [cut, setCut] = useState<Cuts>([]);
  useEffect(() => {
    const on = (event: Event) => setCut((event as CustomEvent<Cuts>).detail);
    window.addEventListener(BLADE, on);
    return () => window.removeEventListener(BLADE, on);
  }, []);
  return cut;
}

const cutsOf = (fig: Element | null, brims: readonly number[], room: Room): Cuts => {
  const line = document.querySelector<HTMLElement>('h1.display .roman');
  const copy = line?.closest<HTMLElement>('.hero-copy');
  if (!fig || !line || !copy) return [];
  const box = restingBox(fig);
  const text = line.getBoundingClientRect();
  const cuts = brims.map((brim, hat) => ({
    x: box.left - text.left + (BRIM_TIPS.left - reachOf(brim, room).left) * box.width / PEEK.width,
    y: brimY(box, hat) - brimY(box, 0),
  })).filter(({ x }) => x <= text.width);
  const previous = parseFloat(copy.style.getPropertyValue('--brim-align')) || 0;
  const shift = brimY(box, 0) - (text.top - previous + text.height / 2);
  if (!text.height || box.left < text.right || !cuts.length || Math.abs(shift) > text.height) {
    copy.style.removeProperty('--brim-align');
    copy.querySelector<HTMLElement>('h1.display')?.style.removeProperty('mask-image');
    return [];
  }
  const mark = line.querySelector('.slice-intact .mark') ?? line.querySelector('.mark');
  if (mark) {
    const anchor = mark.getBoundingClientRect();
    const origin = copy.getBoundingClientRect();
    copy.style.setProperty('--perch-left', `${anchor.left - origin.left}px`);
    copy.style.setProperty('--perch-top', `${anchor.top - origin.top}px`);
    copy.style.setProperty('--perch-width', `${anchor.width}px`);
    copy.style.setProperty('--perch-mid', `${anchor.left + anchor.width / 2 - text.left}px`);
    copy.style.setProperty('--perch-size', getComputedStyle(mark).fontSize);
  }
  copy.style.setProperty('--brim-align', `${shift}px`);
  return cuts;
};

/** Counts the pokes of the mascot; each one restarts its reaction. */
export function usePoke() {
  const [pokes, setPokes] = useState(0);
  return { pokes, poke: () => setPokes((n) => n + 1) };
}

/** The peek: the approved art, four fedoras and a face over two mitten paws, standing on the top edge of the card with a label on each hat's band, and one native button over it that pokes it. The layers run from the foundation up, so the last one is on the top hat. */
export function PetPeek({ layers, label, preview, pokes, onPoke }: { layers: readonly Layer[]; label: string; preview: string; pokes: number; onPoke: () => void }) {
  const hats = [...layers].reverse().slice(0, PEEK_HATS);
  const fig = useRef<HTMLDivElement>(null);
  const { brims, room } = useBrims(fig);
  const reaches = brims.map((brim) => reachOf(brim, room));
  const reach = reaches[0] ?? { left: 0, right: 0 };
  const brim = brims[0] ?? 1;
  const tipX = PEEK.brim.x + tagReach(reach.right, room.right);
  const swings = useRef<SwingCuts>(new Map());
  const [cuts, setCuts] = useState<Cuts>([]);
  const spinning = cuts.length > 0 || full(brim, room);
  const tipY = PEEK.brim.y - (spinning ? 0 : lift(reach.right));
  useEffect(() => {
    const check = () => {
      const cut = cutsOf(fig.current, brims, room);
      if (!cut.length) swings.current = new Map();
      setCuts(cut);
      window.dispatchEvent(new CustomEvent<Cuts>(BLADE, { detail: cut }));
    };
    const resize = () => {
      swings.current = new Map();
      document.querySelector<HTMLElement>('.hero h1.display')?.style.removeProperty('mask-image');
      check();
    };
    check();
    window.addEventListener('resize', resize);
    return () => window.removeEventListener('resize', resize);
  }, [brims, room]);
  return (
    <div className="pet-peek" data-poke={pokes === 0 ? undefined : pokes % 2 ? 'odd' : 'even'} style={{ '--brim': brim } as CSSProperties}>
      <div
        className="pet-fig"
        ref={fig}
        aria-hidden="true"
        onAnimationStart={(event) => {
          if (event.animationName.startsWith('pet-wobble-')) cutOnSwing(event.currentTarget, event.animationName, BRIM_CUT.left, cuts, swings);
        }}
      >
        <picture>
          <source type="image/webp" srcSet="/pet/vx-platypus-peek5-480.webp 2x, /pet/vx-platypus-peek5-720.webp 3x" />
          <img className="pet-art" src="/pet/vx-platypus-peek5-480.png" width={240} height={Math.round((PEEK.height / PEEK.width) * 240)} alt="" decoding="async" />
        </picture>
        {reaches.map((extent, hat) => (
          <Brim key={hat} hat={hat} reach={extent} spin={hat < cuts.length || full(brims[hat]!, room)} />
        ))}
        {hats.map((hat, index) => (
          <span key={hat.id} className="pet-label" data-top={hat.top || undefined} style={{ '--at': PEEK.bands[index]! / PEEK.height, '--i': index } as CSSProperties}>
            {hat.label}
          </span>
        ))}
        {hats.some((hat) => hat.preview) ? (
          <span className="pet-tag" style={{ '--tx': tipX / PEEK.width, '--ty': tipY / PEEK.height } as CSSProperties}>
            <span className={`${badge('planned')} pet-chip`}>{preview}</span>
          </span>
        ) : null}
      </div>
      <button
        type="button"
        className="pet-hit"
        aria-label={label}
        onClick={() => {
          onPoke();
        }}
      />
    </div>
  );
}
