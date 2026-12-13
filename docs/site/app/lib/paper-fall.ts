const FALL_MS = 1700;
const BACK_MS = 2600;
const STAGGER_MS = 110;

/** Split the visible page at the brim heights, starting with the piece nearest the ground. */
export function paperBands(lines: readonly number[], height: number) {
  const tops = [...new Set(lines.map((y) => Math.max(0, y)))].filter((y) => y < height).sort((a, b) => b - a);
  return tops.map((top, index) => ({ top, bottom: tops[index - 1] ?? height }));
}

function snapshot(hero: Element | null) {
  const page = document.createElement('div');
  page.className = 'paper-page';
  if (hero) {
    const rect = hero.getBoundingClientRect();
    page.style.top = `${rect.top}px`;
    page.style.left = `${rect.left}px`;
    page.style.width = `${rect.width}px`;
    page.append(hero.cloneNode(true));
  } else {
    page.style.translate = `0 ${-window.scrollY}px`;
    for (const child of document.body.children) {
      if (child.matches('script, .paper-sheet, .paper-void')) continue;
      page.append(child.cloneNode(true));
    }
  }
  return page;
}

/** Drop the page and the narrow strips between successive blades, then fade the page back in. */
export function paperFall(lines: readonly number[]): void {
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  const bands = paperBands(lines, window.innerHeight);
  if (!bands.length) return;
  const hero = document.querySelector('.hero');
  const blank = document.createElement('div');
  blank.className = 'paper-void';
  blank.style.top = `${bands.at(-1)!.top}px`;
  document.body.append(blank);
  bands.forEach(({ top, bottom }, index) => {
    const sheet = document.createElement('div');
    sheet.className = 'paper-sheet';
    sheet.setAttribute('aria-hidden', 'true');
    sheet.inert = true;
    sheet.append(snapshot(index ? hero : null));
    sheet.style.clipPath = `inset(${top}px 0 ${window.innerHeight - bottom}px 0)`;
    const direction = index % 2 ? -1 : 1;
    sheet.style.transformOrigin = `${index % 2 ? 100 : 0}% ${top}px`;
    document.body.append(sheet);
    sheet.animate(
      [
        { transform: 'translate(0, 0) rotate(0deg)' },
        { transform: `translate(0, 0.5vh) rotate(${1.8 * direction}deg)`, offset: 0.18 },
        { transform: `translate(1vw, 12vh) rotate(${-2.5 * direction}deg)`, offset: 0.45 },
        { transform: `translate(3vw, 115vh) rotate(${8 * direction}deg)` },
      ],
      { delay: index * STAGGER_MS, duration: FALL_MS, easing: 'cubic-bezier(0.55, 0, 0.9, 0.45)', fill: 'both' },
    ).finished.then(() => sheet.remove());
  });
  const duration = BACK_MS + FALL_MS + STAGGER_MS * (bands.length - 1);
  blank.animate([{ opacity: 1 }, { opacity: 1, offset: 0.7 }, { opacity: 0 }], { duration, fill: 'forwards' }).finished.then(() => blank.remove());
}
