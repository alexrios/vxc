import { Fragment, type CSSProperties } from 'react';
import { useBladeCuts } from '@/components/pet';
import { stripBounds, type Cut } from '@/lib/blade';
import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { Link } from '@/components/site-link';
import type { Route } from './+types/home';
import { baseOptions } from '@/lib/layout.shared';
import { SiteHeader } from '@/components/site-header';
import { langOf, prefix, type Lang } from '@/lib/i18n';
import { seo, softwareApplication } from '@/lib/seo';
import { installCommand, org, repoUrl, withGo } from '@/lib/shared';
import { ui } from '@/lib/ui';
import { ChristmasSlot } from '@/components/christmas-slot';
import { Gopher } from '@/components/gopher';
import { InlineProduct, isProduct } from '@/components/product-glyph';
import { markWord } from '@/components/mark';
import { button } from '@/lib/skin';
import { ArrowRight, ExternalLink } from 'lucide-react';
import { buildBench } from '@/lib/bench';
import { buildRace, buildSavings } from '@/lib/race';
import { SavingsCalculator } from '@/components/savings';
import { HeroRace } from '@/components/hero-race';
import { ToolCards } from '@/components/tool-cards';
import { BenchStrip } from '@/components/bench-strip';
import { Band } from '@/components/band';
import { HeroCard } from '@/components/hero-card';
import { towerLayers } from '@/lib/tower';
import { PageShell } from '@/components/page-shell';
import { Platypus } from '@/components/platypus';
import { SiteFooter } from '@/components/site-footer';
import { SponsorWall } from '@/components/sponsor-wall';
import { ParityTable } from '@/components/parity-table';
import { CopyCommand } from '@/components/copy';
import { corpusTitle, corpusUrl, opensInNewTab } from '@/lib/corpora';
import { BenchViews } from '@/components/bench-views';
import { viewsCopy } from '@/lib/bench-copy';
import { CorpusText } from '@/components/corpus-link';
import { SectionBoundary } from '@/components/boundary';
import { InstallTabs } from '@/components/install-tabs';
import { DiscordMark, GitHubMark } from '@/components/logo';
import { DrawnLine } from '@/components/drawn-line';
import { noOrphan } from '@/lib/headline';
import { HEADLINE_FIT } from '@/lib/headline-fit';
import { readAcceptance } from '@/lib/acceptance';
import { fill, provenAhead, runTokens } from '@/lib/acceptance-model';
import { AcceptanceBoard, AcceptanceParity } from '@/components/acceptance-board';
import { buildHeroCard } from '@/lib/hero-card';
import { buildStrip } from '@/lib/strip';
import { ToolStack } from '@/components/tool-stack';
import { toolStack, stackCopy } from '@/lib/tool-stack';
import { isToolListed, isToolShown } from '../../src/visibility';

export function loader({ params }: Route.LoaderArgs) {
  if (params.lang && params.lang !== 'pt-br') throw new Response('Not found', { status: 404 });
  const lang = langOf(params.lang);
  return { lang, bench: buildBench(undefined, lang), race: buildRace(undefined, lang), savings: buildSavings(undefined, lang), acceptance: readAcceptance() };
}

export function meta({ loaderData: data }: Route.MetaArgs) {
  const lang: Lang = data?.lang ?? 'en';
  const t = ui[lang];
  return seo({
    lang,
    path: '',
    title: t.meta.title,
    description: t.meta.description,
    extra: [
      softwareApplication(lang),
      {
        '@type': 'FAQPage',
        mainEntity: t.faq.items.map((item) => ({ '@type': 'Question', name: item.q, acceptedAnswer: { '@type': 'Answer', text: withGo(item.a) } })),
      },
    ],
  });
}

function Headline({ lines, mark }: { lines: [string, string]; mark?: string }) {
  return (
    <h2 className="headline">
      <span className="roman">{markWord(noOrphan(lines[0]), mark)}</span>
      <span className="answer">{markWord(noOrphan(lines[1]), mark)}</span>
    </h2>
  );
}

function ToolText({ text, tools, p }: { text: string; tools: { id: string; name: string; href: string }[]; p: string }) {
  return text.split(/\{(\w+)\}/).map((part, i) => {
    const tool = i % 2 === 1 ? tools.find((x) => x.id === part) : undefined;
    return tool && isProduct(tool.id) ? (
      <InlineProduct key={i} id={tool.id} to={`${p}${tool.href}`}>
        {tool.name}
      </InlineProduct>
    ) : (
      part
    );
  });
}

const WRITE_SECONDS = 0.9;

function hingeStyle(cuts: readonly Cut[], hat: number): Record<string, string> {
  const { from, lift } = stripBounds(cuts, hat);
  if (from === undefined) return {};
  const rise = stripBounds(cuts, hat - 1).lift - lift;
  return {
    '--from': `calc(${from}px + var(--brim-travel-${hat}))`,
    '--rise': `${rise}px`,
  };
}

function stripStyle(cuts: readonly Cut[], hat: number): CSSProperties {
  const { until, ceiling, floor, lift } = stripBounds(cuts, hat);
  return {
    ...hingeStyle(cuts, hat),
    '--until': until === undefined ? 'calc(100% + 1em)' : `calc(${until}px + var(--brim-travel-${hat + 1}))`,
    '--ceiling': ceiling === undefined ? '-4em' : `${ceiling}px`,
    '--floor': floor === undefined ? '1em' : `${floor}px`,
    '--lift': `${lift}px`,
  } as CSSProperties;
}

function perchStyle(cuts: readonly Cut[]): CSSProperties {
  const hat = cuts.length - 1;
  return {
    ...hingeStyle(cuts, hat),
    '--brim-tip': `${cuts[0]!.x}px`,
    '--lift': `${stripBounds(cuts, hat).lift}px`,
  } as CSSProperties;
}

function HeroTitle({ lang }: { lang: Lang }) {
  const { lines, wide, narrow, answer } = HEADLINE_FIT[lang];
  const cuts = useBladeCuts();
  const cut = cuts[0];
  const text = noOrphan(lines[0]);
  const mark = ui[lang].hero.mark;
  const letters = answer.reduce((sum, outline) => sum + outline.letters.length, 0);
  const starts = answer.map((_, index) => answer.slice(0, index).reduce((sum, outline) => sum + outline.letters.length, 0));
  const step = `${Math.min(0.09, WRITE_SECONDS / Math.max(1, letters - 1))}s`;
  return (
    <>
      <h1 className="display" style={{ '--fit-wide': wide, '--fit-narrow': narrow, '--step': step } as CSSProperties}>
        <span className={cut ? 'roman sliced' : 'roman'} style={cut ? { '--brim-tip': `${cut.x}px` } as CSSProperties : undefined}>
          {cuts.length ? cuts.map((_, hat) => (
            <span className="slice-strip" data-cut={hat} key={hat} aria-hidden={hat > 0 || undefined} style={stripStyle(cuts, hat)}>
              <span className="slice-top">{markWord(text, mark)}</span>
            </span>
          )) : <span>{markWord(text, mark, <Gopher />)}</span>}
          {cut && (
            <>
              <span className="slice-intact" aria-hidden="true">{markWord(text, mark)}</span>
              <span className="slice-bottom" aria-hidden="true">{markWord(text, mark)}</span>
            </>
          )}
        </span>
        <span className="answer">
          {answer.map((outline, index) => (
            <Fragment key={outline.text}>
              {index > 0 ? ' ' : null}
              <span className="sentence">
                <DrawnLine outline={outline} start={starts[index]} cursor={index === answer.length - 1} />
              </span>
            </Fragment>
          ))}
        </span>
      </h1>
      {cut && <span className="mark slice-perch" data-cut={cuts.length - 1} aria-hidden="true" style={perchStyle(cuts)}><Gopher /></span>}
    </>
  );
}


export default function Home({ loaderData }: Route.ComponentProps) {
  const { lang, bench, race, savings, acceptance } = loaderData;
  const t = ui[lang];
  const p = prefix(lang);
  const tools = t.tools.filter((tool) => isToolShown(tool.id));
  const ahead = provenAhead(acceptance);
  const measuredViews = bench.verdicts.some((v) => v.status === 'measured');
  const savingSteps = savings.steps.some((s) => s.options.length);
  const tokens = runTokens(acceptance, lang === 'pt-br' ? ',' : '.');
  const accLines = (ahead ? t.acceptance.lines : t.acceptance.fallback).map((line) => fill(line, tokens)) as [string, string];
  const strip = buildStrip({ acceptance, race, shown: isToolShown });
  const heroCard = buildHeroCard({ acceptance, strip, race });
  const stack = toolStack({ lang, tools: t.tools.filter((tool) => isToolListed(tool.id)), acceptance, tabs: heroCard.tabs, p });

  return (
    <HomeLayout {...baseOptions(lang)} slots={{ header: SiteHeader, container: PageShell }} className="landing landing-home">
      <ChristmasSlot part="train" lang={lang} />
      <main id="main">
        <Band className="hero">
          <ChristmasSlot part="ornaments" lang={lang} />
          <div className="hero-copy lit-by">
            <HeroTitle lang={lang} />
            <p className="lead">
              <ToolText text={t.hero.lead} tools={tools} p={p} />
            </p>
            <InstallTabs lang={lang} label={t.hero.install} tabs={t.hero.tabs} coming={t.hero.coming} copy={t.hero.copy} copied={t.hero.copied} />
            <div className="actions hero-actions">
              <Link className={button({ variant: 'accent' })} to={`${p}/docs/guide/getting-started`}>
                {t.hero.start}
                <ArrowRight aria-hidden="true" />
              </Link>
              <Link className={button({ variant: 'secondary' })} to={`${p}/docs/guide/benchmarks`}>
                {t.hero.numbers}
              </Link>
              <a className={button({ variant: 'quiet' })} href={repoUrl}>
                <GitHubMark />
                {t.hero.github}
              </a>
            </div>
            <p className="note">{withGo(t.hero.note)}</p>
          </div>
          <div className="hero-visual">
            <HeroCard card={heroCard} layers={towerLayers(t.tools.filter((tool) => isToolListed(tool.id)), p)} preview={t.status.preview} lang={lang} strip={t.strip} method={`${p}/docs/learn/benchmark-methodology#the-100-repository-run-what-it-covers`} />
          </div>
        </Band>

        <Band id="commands" labelledBy="commands-title">
          <div className="band-head suite-head">
            <div id="commands-title">
              <Headline lines={stackCopy[lang].lines} />
            </div>
            <p className="lead">{stackCopy[lang].lead}</p>
          </div>
          <ToolStack cards={stack} t={{ ...stackCopy[lang], guide: t.suite.guide, preview: t.status.preview }} />
        </Band>

        <Band id="tools" labelledBy="tools-title">
          <div className="band-head suite-head">
            <div id="tools-title">
              <Headline lines={t.suite.lines} />
            </div>
            <p className="lead">{t.suite.lead}</p>
          </div>
          <ToolCards tools={tools} family={t.family.items.filter((item) => item.id === 'versatile' || isToolListed(item.id))} verdicts={bench.verdicts} lang={lang} p={p} t={{ ...t.suite, more: t.family.more, preview: t.status.preview }} />
        </Band>

        <Band id="speed" labelledBy="speed-title">
          <div className="band-head suite-head">
            <div id="speed-title">
              <Headline lines={t.strip.lines} />
            </div>
            <p className="lead">{t.strip.lead}</p>
          </div>
          <BenchStrip strip={strip} lang={lang} t={t.strip} p={p} all={`${p}/docs/guide/benchmarks`} />
        </Band>

        <Band id="repositories" labelledBy="repositories-title">
          <div className="band-head suite-head">
            <div id="repositories-title">
              <Headline lines={accLines} />
            </div>
            <p className="lead">{fill(ahead ? (acceptance.run.waves === 1 ? t.acceptance.leadOneRun : t.acceptance.lead) : t.acceptance.leadFallback, tokens)}</p>
          </div>
          <SectionBoundary lang={lang}>
            <AcceptanceBoard data={acceptance} lang={lang} method={`${p}/docs/learn/benchmark-methodology#the-100-repository-run-what-it-covers`} />
          </SectionBoundary>
        </Band>

        {savingSteps ? (
          <Band id="savings" labelledBy="savings-title">
            <div className="band-head suite-head">
              <div id="savings-title">
                <Headline lines={t.savings.lines} mark={t.savings.mark} />
              </div>
              <p className="lead">{t.savings.lead}</p>
            </div>
            <SavingsCalculator data={savings} lang={lang} />
          </Band>
        ) : null}

        <Band labelledBy="how-title">
          <div className="split reverse">
            <div className="band-head">
              <div id="how-title">
                <Headline lines={t.how.lines} />
              </div>
              <ol className="steps">
                {t.how.steps.map((step) => (
                  <li key={step.title}>
                    <strong>{step.title}</strong>
                    <span>{step.text}</span>
                  </li>
                ))}
              </ol>
            </div>
            <div className="how-code">
              <div className="terminal bubble" role="figure" aria-label={t.how.output}>
                <p>
                  <CorpusText refs={bench.refs} lang={lang} text={t.how.output} />
                </p>
                <pre>
                  <code>
                    <span className="prompt">$ </span>
                    {'vxlint\n'}
                    {'args.go:22:6: exported PositionalArgs has no doc comment\n'}
                    {'…\n'}
                    <span className="stderr">files=36 excluded=1 bytes=511547 findings=576 errors=0 warnings=0</span>
                  </code>
                </pre>
              </div>
              <Platypus stage={1} className="band-platypus" />
            </div>
          </div>
        </Band>

        <Band id="parity" labelledBy="parity-title">
          <div className="band-head suite-head">
            <div id="parity-title">
              <Headline lines={t.parity.lines} />
            </div>
            <p className="lead">{t.parity.lead}</p>
          </div>
          <ParityTable verdicts={bench.verdicts} refs={bench.refs} lang={lang} t={t.parity} />
          <SectionBoundary lang={lang}>
            <AcceptanceParity data={acceptance} lang={lang} />
          </SectionBoundary>
        </Band>

        {measuredViews ? (
          <Band id="numbers" labelledBy="numbers-title">
            <div className="band-head suite-head">
              <div id="numbers-title">
                <Headline lines={t.race.lines} mark={t.race.mark} />
              </div>
              <p className="lead">{t.race.lead}</p>
            </div>
            <HeroRace tabs={race} refs={bench.refs} lang={lang} method={`${p}/docs/guide/benchmarks`} grid={`${p}/docs/guide/benchmark-grid`} />
            <SectionBoundary lang={lang}>
              <BenchViews bench={bench} lang={lang} t={viewsCopy[lang]} />
            </SectionBoundary>
            <ul className="corpora" aria-label={viewsCopy[lang].corpus}>
              {bench.corpora.map((c) => (
                <li key={c.id}>
                  <a className="bubble" href={corpusUrl(bench.refs[c.id]!)} title={corpusTitle(bench.refs[c.id]!, lang)} target="_blank" rel="noopener noreferrer">
                    <span className="corpus-name">
                      {c.name}
                      <ExternalLink className="corpus-link-icon" aria-hidden="true" />
                      <span className="sr-only"> ({opensInNewTab[lang]})</span>
                    </span>
                    <span className="corpus-what">{viewsCopy[lang].corpora[c.id]}</span>
                    <span className="corpus-facts">
                      {[c.size, c.files ? `${new Intl.NumberFormat(lang === 'en' ? 'en-US' : 'pt-BR').format(c.files)} ${viewsCopy[lang].goFiles}` : null, c.pin ? `${viewsCopy[lang].commit} ${c.pin}` : null].filter(Boolean).join(' · ')}
                    </span>
                  </a>
                </li>
              ))}
            </ul>
            <div className="actions">
              <Link className={button({ variant: 'secondary' })} to={`${p}/docs/guide/linter/benchmarks`}>
                {t.race.report}
              </Link>
              <Link className="quiet" to={`${p}/docs/guide/benchmark-grid`}>
                {t.race.gridLink}
              </Link>
              <Link className="quiet" to={`${p}/docs/guide/benchmarks`}>
                {t.race.method}
              </Link>
            </div>
          </Band>
        ) : null}

        <Band labelledBy="faq-title">
          <div className="faq">
            <div className="band-head">
              <div id="faq-title">
                <Headline lines={t.faq.lines} />
              </div>
              <Platypus stage={2} className="band-platypus" />
            </div>
            <div className="faq-list">
              {t.faq.items.map((item) => (
                <details key={item.q}>
                  <summary>{item.q}</summary>
                  <p>
                    <CorpusText refs={bench.refs} lang={lang} text={withGo(item.a)} />
                  </p>
                </details>
              ))}
            </div>
          </div>
        </Band>

        <Band className="closing" before={<div className="light-beam" aria-hidden="true" />}>
          <div className="closing-copy lit-by">
            <Platypus stage={3} className="closing-platypus" />
            <Headline lines={t.close.lines} mark={t.close.mark} />
            <p className="lead">{t.close.lead}</p>
            <CopyCommand command={installCommand} label={t.hero.copy} done={t.hero.copied} />
            <div className="actions">
              <Link className={button({ variant: 'primary' })} to={`${p}/docs/guide/linter/quickstart`}>
                {t.close.start}
              </Link>
              <a className={button({ variant: 'secondary' })} href={org.discord}>
                <DiscordMark />
                {t.close.discord}
              </a>
            </div>
          </div>
        </Band>
        <SponsorWall lang={lang} />
      </main>

      <SiteFooter lang={lang} wordmark />
    </HomeLayout>
  );
}
