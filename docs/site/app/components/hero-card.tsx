import { useId, useState, type CSSProperties } from 'react';
import { RotateCcw } from 'lucide-react';
import type { HeroCard as HeroCardData, HeroTab } from '@/lib/hero-card';
import type { Lang } from '@/lib/i18n';
import { repoUrl } from '@/lib/shared';
import { button } from '@/lib/skin';
import { times } from './hero-race';
import { HeroBackdrop } from './hero-backdrop';
import type { Layer } from '@/lib/tower';
import { PetGlyph, PetPeek, peekStyle, usePoke } from './pet';
import { Segmented } from './segmented';

type Copy = {
  label: string;
  verb: Record<string, string>;
  sub: Record<HeroTab['scenario'], string>;
  vs: string;
  time: string;
  ram: string;
  tabs: string;
  median: string;
  range: string;
  faster: string;
  scenario: Record<HeroTab['scenario'], string>;
  replay: string;
  reproduce: string;
  vcpu: string;
  runs: string;
  oneRun: string;
  run: string;
  poke: string;
  preview: string;
};

const copy: Record<Lang, Omit<Copy, 'median' | 'range' | 'faster' | 'scenario' | 'vs' | 'preview'>> = {
  en: {
    label: 'Benchmark: seconds on a real repository, ours against the tool it replaces',
    verb: { vxlint: 'Linting', vxfmt: 'Formatting', vxtest: 'Testing', vtc: 'Testing a' },
    sub: { cold: 'empty caches · seconds (lower is better)', edit: 'after a one-file edit · seconds (lower is better)', runs: 'recorded runs · seconds (lower is better)' },
    time: 'Time',
    ram: 'Peak RAM',
    tabs: 'Benchmark scenario',
    replay: 'Replay in real time',
    reproduce: 'Reproduce',
    vcpu: 'vCPU runner',
    runs: 'median of',
    oneRun: 'one run, preliminary',
    run: 'run',
    poke: 'Poke the platypus',
  },
  'pt-br': {
    label: 'Benchmark: segundos num repositório real, a nossa ferramenta contra a que ela substitui',
    verb: { vxlint: 'Lint em', vxfmt: 'Formatação de', vxtest: 'Testes de', vtc: 'Testes num' },
    sub: { cold: 'caches vazios · segundos (menos é melhor)', edit: 'depois de editar um arquivo · segundos (menos é melhor)', runs: 'execuções registradas · segundos (menos é melhor)' },
    time: 'Tempo',
    ram: 'Pico de RAM',
    tabs: 'Cenário do benchmark',
    replay: 'Repetir em tempo real',
    reproduce: 'Reproduzir',
    vcpu: 'runner de vCPU',
    runs: 'mediana de',
    oneRun: 'uma execução, preliminar',
    run: 'execução',
    poke: 'Cutucar o ornitorrinco',
  },
};

const fill = (text: string, values: Record<string, string>) => text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? '');

const seconds = (lang: Lang, s: number) => `${new Intl.NumberFormat(lang === 'en' ? 'en-US' : 'pt-BR', { maximumFractionDigits: s >= 100 ? 0 : s >= 10 ? 1 : 2, minimumFractionDigits: s >= 100 ? 0 : s >= 10 ? 1 : 2 }).format(s)} s`;

const tick = (lang: Lang, s: number) => `${new Intl.NumberFormat(lang === 'en' ? 'en-US' : 'pt-BR').format(s)}s`;

const memory = (lang: Lang, mib: number) => {
  const number = new Intl.NumberFormat(lang === 'en' ? 'en-US' : 'pt-BR', { maximumFractionDigits: 1, minimumFractionDigits: mib >= 1024 ? 1 : 0 });
  return mib >= 1024 ? `${number.format(mib / 1024)} GiB` : `${number.format(mib)} MiB`;
};

type StripCopy = Pick<Copy, 'median' | 'range' | 'faster' | 'scenario' | 'vs'>;

function Panel({ tab, on, ids, lang, t, s, replay }: { tab: HeroTab; on: boolean; ids: string; lang: Lang; t: (typeof copy)['en']; s: StripCopy; replay: number }) {
  const { summary } = tab;
  return (
    <div role="tabpanel" id={`${ids}-panel-${tab.id}`} aria-labelledby={`${ids}-tab-${tab.id}`} className="bench-panel" data-on={on || undefined} data-ram={tab.ram ? 'on' : 'off'} aria-hidden={on ? undefined : true} inert={!on}>
      <h3 className="bench-title">
        {t.verb[tab.tool] ?? tab.tool} <span className="bench-subject">{tab.subject}</span>
      </h3>
      <p className="bench-sub">{tab.note?.[lang] ?? t.sub[tab.scenario]}</p>
      <div className="bench-cols" aria-hidden="true">
        <span className="bench-col bench-col-time">{t.time}</span>
        {tab.ram ? <span className="bench-col bench-col-ram">{t.ram}</span> : null}
      </div>
      <ul key={on ? replay : 0} className="bench-rows" data-mode={replay > 0 ? 'replay' : 'intro'}>
        {tab.bars.map((bar) => (
          <li key={bar.tool} className="bench-row" data-ours={bar.ours || undefined} style={{ '--share': bar.share, '--real': bar.real } as CSSProperties}>
            <span className="bench-name">
              <strong>{bar.tool}</strong>
              {bar.version ? <span className="bench-version">{bar.version}</span> : null}
            </span>
            <span className="bench-track" aria-hidden="true">
              <span className="bench-bar">
                {bar.ours ? (
                  <span className="pet-badge">
                    <PetGlyph />
                  </span>
                ) : null}
              </span>
            </span>
            <span className="bench-time">{seconds(lang, bar.seconds)}</span>
            {tab.ram && bar.rss !== null ? <span className="bench-ram">{memory(lang, bar.rss)}</span> : null}
          </li>
        ))}
      </ul>
      <div className="bench-axis" aria-hidden="true">
        <span className="bench-scale">
          {[0, tab.axis.max / 2, tab.axis.max].map((value) => (
            <span key={value} className="bench-tick" style={{ '--at': value / tab.axis.max } as CSSProperties}>
              {tick(lang, value)}
            </span>
          ))}
        </span>
      </div>
      <p className="bench-median">
        <strong>{times(lang, tab.ratio)}</strong> {s.faster}
        {summary.repos > 1 ? <> · {times(lang, summary.median)} {fill(s.median, { n: String(summary.repos) })} · {fill(s.range, { lo: times(lang, summary.lo), hi: times(lang, summary.hi) })}</> : null}
      </p>
      <Setup tab={tab} t={t} />
    </div>
  );
}

function Setup({ tab, t }: { tab: HeroTab; t: (typeof copy)['en'] }) {
  const { setup } = tab;
  const parts = [tab.subject, setup.vcpus ? `${setup.vcpus} ${t.vcpu}` : setup.machine, setup.runs === 1 ? t.oneRun : setup.runs ? `${t.runs} ${setup.runs}` : null].filter((part): part is string => Boolean(part));
  return (
    <p className="bench-setup">
      {parts.join(' · ')}
      {setup.run && (setup.data || setup.url) ? (
        <>
          {' · '}
          <a href={setup.url ?? `${repoUrl}/blob/main/${setup.data}`}>
            {t.run} {setup.run}
          </a>
        </>
      ) : null}
    </p>
  );
}

/** The home hero's right side: a benchmark card with a tab per headline scenario along its top, and one bar per tool whose length is its speed against the fastest (the winner's long, ours first in lime with the platypus at the end of its bar), the time and peak memory at the right, the setup and its run link under it. The platypus stands on the card's top edge under its hat stack and reacts when poked. Every number is the strip's own. */
export function HeroCard({ card, layers, lang, strip, method, preview }: { card: HeroCardData; layers: readonly Layer[]; lang: Lang; strip: StripCopy; method: string; preview: string }) {
  const t = copy[lang];
  const ids = useId();
  const [chosen, setChosen] = useState(card.tabs[0]?.id ?? '');
  const [replay, setReplay] = useState(0);
  const pet = usePoke();
  const active = card.tabs.find((tab) => tab.id === chosen) ?? card.tabs[0];
  if (!active) return null;
  const names = Object.fromEntries(card.tabs.map((tab) => [tab.id, tab.tool]));
  return (
    <div className="hero-bench" style={peekStyle}>
      <div className="bench-stage">
        <HeroBackdrop />
        <PetPeek layers={layers} label={t.poke} preview={preview} pokes={pet.pokes} onPoke={pet.poke} />
        <section className="bench-card bubble" aria-label={t.label}>
          <div className="bench-body">
            <div className="bench-tabs">
              <Segmented label={t.tabs} value={active.id} options={card.tabs.map((tab) => tab.id)} names={names} onChange={(next) => (setChosen(next), setReplay(0))} tabs attached ids={ids} />
            </div>
            <div className="bench-panels">
              {card.tabs.map((tab) => (
                <Panel key={tab.id} tab={tab} on={tab.id === active.id} ids={ids} lang={lang} t={t} s={strip} replay={replay} />
              ))}
            </div>
            <footer className="bench-foot">
              <div className="bench-links">
                <button type="button" className={`${button({ variant: 'quiet', size: 'xs' })} bench-replay`} onClick={() => setReplay((n) => n + 1)}>
                  <RotateCcw aria-hidden="true" />
                  {t.replay}
                </button>
                <a className={button({ variant: 'quiet', size: 'xs' })} href={method}>
                  {t.reproduce}
                </a>
              </div>
            </footer>
          </div>
        </section>
      </div>
    </div>
  );
}
