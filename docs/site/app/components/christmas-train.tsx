import { useEffect, useId, useRef, useState, type CSSProperties } from 'react';
import { Pause, Play } from 'lucide-react';
import { Express } from './express';
import '../train.css';
import type { Lang } from '@/lib/i18n';

const stages = [
  { stage: 'lint', Scene: Lint, x: 88, y: 119, scale: 0.48, glass: 'ruby' },
  { stage: 'test', Scene: Test, x: 162, y: 72, scale: 0.41, glass: 'honey' },
  { stage: 'build', Scene: Build, x: 389, y: 77, scale: 0.42, glass: 'pine' },
  { stage: 'deploy', Scene: Deploy, x: 465, y: 121, scale: 0.5, glass: 'ruby' },
];
const controls = {
  en: { pause: 'Pause the CI/CD train', play: 'Resume the CI/CD train' },
  'pt-br': { pause: 'Pausar o trem de CI/CD', play: 'Continuar o trem de CI/CD' },
};

/** A decorative pipeline with a single pause control for the entire trip. */
export function ChristmasTrain({ lang }: { lang: Lang }) {
  const rail = useRef<HTMLDivElement>(null);
  const [paused, setPaused] = useState(false);
  const [inView, setInView] = useState(true);
  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => setInView(entry!.isIntersecting), {
      rootMargin: '200px 0px 0px',
    });
    observer.observe(rail.current!);
    return () => observer.disconnect();
  }, []);
  const label = controls[lang][paused ? 'play' : 'pause'];
  return (
    <div ref={rail} className="christmas-rail" data-paused={paused || !inView || undefined}>
      <div className="train-route" aria-hidden="true">
        <div className="train-track" />
        {stages.map(({ stage }, index) => (
          <span key={stage} className="train-stop" style={{ '--index': index } as CSSProperties}>
            <span className="train-signal" />
            {stage}
          </span>
        ))}
        <div className="train-carrier">
          <Express />
        </div>
        <span className="deploy-stars" />
      </div>
      <button type="button" className="train-control" aria-label={label} title={label} onClick={() => setPaused(!paused)}>
        {paused ? <Play aria-hidden="true" /> : <Pause aria-hidden="true" />}
      </button>
    </div>
  );
}

function Lint() {
  return (
    <g stroke="#fff5cb" strokeWidth="8" strokeLinecap="round" strokeLinejoin="round">
      <path d="M-21-16-39 0-21 16M21-16 39 0 21 16M9-30-9 30" />
      <path className="lint-scan" d="M-42 0H42" stroke="#ffdf6a" strokeWidth="5" />
    </g>
  );
}

function Test() {
  return (
    <g stroke="#643311" strokeWidth="5.5" strokeLinejoin="round" strokeLinecap="round">
      <path d="M-10-32V-9L-30 24Q-34 33-25 33H25Q34 33 30 24L10-9V-32" fill="#fff1be" />
      <path d="M-17-33H17" />
      <path d="M-11 4Q-5 0 0 4T12 4L26 28H-26Z" stroke="none" fill="#0c9572" />
      <g fill="#fff6d3" stroke="none">
        <circle cx="-9" cy="20" r="4" />
        <circle cx="7" cy="12" r="3" />
      </g>
      <g className="test-bubbles" fill="#46dbae" strokeWidth="2">
        <circle cy="10" r="5" />
        <circle cy="-6" r="3.5" />
        <circle cy="-20" r="2" />
      </g>
    </g>
  );
}

function Build() {
  return (
    <g className="build-gift" stroke="#ffe292" strokeWidth="5" strokeLinejoin="round">
      <path d="M-32-15 0-30 32-15V20L0 37-32 20Z" fill="#ca2437" />
      <path d="M0 1 32-15V20L0 37Z" fill="#8b1632" />
      <path d="M-32-15 0 1 32-15M0 1V37" />
      <path d="M-16 28V-7L16-23M16 28V-7L-16-23" strokeWidth="7" />
      <path d="M0-14C-42-25-16-52 0-14C16-52 42-25 0-14Z" fill="#ffba42" />
    </g>
  );
}

function Deploy() {
  return (
    <g className="deploy-rocket" strokeLinejoin="round">
      <g transform="rotate(42)">
        <path className="rocket-trail" d="M-10 19Q-12 31 0 46Q12 31 10 19" fill="#ffc43d" />
        <path d="M-14-6Q-31 3-26 26L0 15 26 26Q31 3 14-6" fill="#4ebda2" stroke="#ffebaa" strokeWidth="4" />
        <path d="M0-43Q-24-19-13 18H13Q24-19 0-43Z" fill="#fff3ce" />
        <path d="M-12-24Q-9-34 0-43Q9-34 12-24Z" fill="#fdbe48" />
        <circle cy="-8" r="8.5" fill="#07574e" stroke="#e99c36" strokeWidth="3" />
      </g>
    </g>
  );
}

/** The train and the ornaments share the stage order and the same CSS timeline. */
export function ChristmasOrnaments() {
  const id = useId();
  return (
    <svg className="pipeline-ornaments" viewBox="0 0 540 180" fill="none" aria-hidden="true" focusable="false">
      <defs>
        <linearGradient id={`${id}-brass`}>
          <stop stopColor="#83501d" />
          <stop offset=".16" stopColor="#edb95d" />
          <stop offset=".32" stopColor="#fff3bf" />
          <stop offset=".54" stopColor="#d59840" />
          <stop offset=".78" stopColor="#986028" />
          <stop offset="1" stopColor="#f7cf80" />
        </linearGradient>
        <radialGradient id={`${id}-ruby`} cx=".5" cy=".5" r=".5" fx=".28" fy=".2">
          <stop stopColor="#ff9882" />
          <stop offset=".25" stopColor="#e84842" />
          <stop offset=".59" stopColor="#ae1427" />
          <stop offset=".9" stopColor="#530d1a" />
          <stop offset="1" stopColor="#a4322f" />
        </radialGradient>
        <radialGradient id={`${id}-pine`} fx=".28" fy=".2">
          <stop stopColor="#8be2ba" />
          <stop offset=".25" stopColor="#2f9c78" />
          <stop offset=".59" stopColor="#08604f" />
          <stop offset=".9" stopColor="#042c2b" />
          <stop offset="1" stopColor="#247059" />
        </radialGradient>
        <radialGradient id={`${id}-honey`} fx=".28" fy=".2">
          <stop stopColor="#fff9db" />
          <stop offset=".3" stopColor="#ffda89" />
          <stop offset=".63" stopColor="#ca862f" />
          <stop offset=".9" stopColor="#85471a" />
          <stop offset="1" stopColor="#e1a855" />
        </radialGradient>
        <radialGradient id={`${id}-gleam`}>
          <stop stopColor="white" stopOpacity=".75" />
          <stop offset="1" stopColor="white" stopOpacity="0" />
        </radialGradient>
        <radialGradient id={`${id}-halo`}>
          <stop stopColor="#ffd58b" stopOpacity=".26" />
          <stop offset="1" stopColor="#ffaf42" stopOpacity="0" />
        </radialGradient>
        <g id={`${id}-cap`}>
          <circle cy="-85" r="6" stroke={`url(#${id}-brass)`} strokeWidth="2.5" />
          <path d="M-12-69v-9q0-3 3-3H9q3 0 3 3v9l-4-2-4 2-4-2-4 2-4-2Z" fill={`url(#${id}-brass)`} />
          <path d="M-12-78h24M-10-74h20" stroke="#613211" opacity=".55" />
        </g>
        <clipPath id={`${id}-inside`}><circle r="54" /></clipPath>
        <g id={`${id}-glass`}>
          <ellipse transform="translate(-27 -43) rotate(-34)" rx="27" ry="11" fill={`url(#${id}-gleam)`} />
          <path d="M-55 32Q-29 72 17 61Q-30 77-55 32Z" fill="#ffd998" opacity=".4" />
          <circle r="69.5" stroke="#ffe9ae" strokeOpacity=".35" />
        </g>
        <path id={`${id}-spark`} d="M0-11Q1-1 8 0Q1 1 0 11Q-1 1-8 0Q-1-1 0-11" fill="#fff1c6" />
        <g id={`${id}-point`}>
          <path d="M0 0V-42L9-12Z" fill="#ffdf8a" />
          <path d="M0 0V-42L-9-12Z" fill="#ae6720" />
        </g>
        <g id={`${id}-star`}>
          <circle r="84" fill={`url(#${id}-halo)`} />
          <use href={`#${id}-point`} />
          <use href={`#${id}-point`} transform="rotate(72)" />
          <use href={`#${id}-point`} transform="rotate(144)" />
          <use href={`#${id}-point`} transform="rotate(216)" />
          <use href={`#${id}-point`} transform="rotate(288)" />
          <path d="M0-42 9-12 40-13 15 5 25 34 0 15-25 34-15 5-40-13-9-12Z" stroke="#ffe9a3" />
          <use href={`#${id}-spark`} x="-9" y="-12" />
        </g>
      </defs>
      <path d="M27 0V47M516 0V48" stroke="#c59748" strokeOpacity=".78" />
      <use href={`#${id}-star`} transform="translate(27 64) scale(.44)" />
      <use href={`#${id}-star`} transform="translate(516 63) scale(.39)" />
      {stages.map(({ stage, Scene, x, y, scale, glass }, index) => (
        <g key={stage} transform={`translate(${x} 0)`}>
          <g className="pipeline-globe" style={{ '--index': index } as CSSProperties}>
            <path d={`M0 0V${y - 89 * scale}`} stroke="#c59748" strokeOpacity=".8" />
            <g transform={`translate(0 ${y}) scale(${scale})`}>
              <circle className="globe-halo" r="145" fill={`url(#${id}-halo)`} />
              <g className="globe-flare">
                <circle r="132" fill={`url(#${id}-halo)`} />
                <use href={`#${id}-spark`} x="-81" y="-31" />
                <use href={`#${id}-spark`} x="76" y="-47" />
                <use href={`#${id}-spark`} x="58" y="63" />
              </g>
              <use href={`#${id}-cap`} />
              <circle className="globe-glass" r="70" fill={`url(#${id}-${glass})`} />
              <circle r="57" stroke="#ffe695" strokeWidth="2" strokeDasharray="2 5" />
              <g clipPath={`url(#${id}-inside)`}><Scene /></g>
              <use href={`#${id}-glass`} />
              <use className="globe-glint" href={`#${id}-spark`} x="-41" y="-43" />
            </g>
          </g>
        </g>
      ))}
    </svg>
  );
}
