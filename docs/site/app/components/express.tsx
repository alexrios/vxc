import { useId } from 'react';

function Cab() {
  const id = useId();
  return (
    <g transform="translate(192 0)">
      <defs>
        <clipPath id={`${id}-window`}>
          <rect x="-24" y="8" width="48" height="42" rx="5" />
        </clipPath>
        <linearGradient id={`${id}-interior`} x2="0.25" y2="1">
          <stop stopColor="#271c27" />
          <stop offset=".54" stopColor="#7e4933" />
          <stop offset="1" stopColor="#e59c51" />
        </linearGradient>
        <linearGradient id={`${id}-shade`} x2="0" y2="1">
          <stop stopColor="#120e25" stopOpacity=".8" />
          <stop offset="1" stopColor="#120e25" stopOpacity="0" />
        </linearGradient>
      </defs>
      <path d="M-31 4H30V56H-31Z" fill="#09604d" />
      <g clipPath={`url(#${id}-window)`}>
        <rect x="-24" y="8" width="48" height="42" fill={`url(#${id}-interior)`} stroke="none" />
        <path d="M-24 8H-19V50H-24M24 8H21V50H24" fill="#422527" stroke="none" />
        <path d="M-18 52Q-17 39 0 39T18 52" fill="#b52336" />
        <path d="M-10 43Q0 50 11 43" stroke="#ffbe4d" strokeWidth="3" />
        <g transform="translate(1 30)">
          <image className="express-driver" href="/pet/vx-platypus-glyph1-156.webp" x="-22" y="-35" width="51" height="58" />
        </g>
        <rect x="-24" y="8" width="48" height="15" fill={`url(#${id}-shade)`} stroke="none" />
        <path d="M-24 8H24V50H-24Z" stroke="#231720" strokeWidth="5" />
      </g>
      <rect x="-25" y="7" width="50" height="44" rx="6" stroke="#efaf54" strokeWidth="2.5" />
      <path d="M-36 8V2Q0-7 36 2V8Z" fill="#c8263c" />
      <path d="M-36 2Q-16-5 0-2T35 2" stroke="#fff8ea" strokeWidth="5" />
      <path d="M-32 10H30" stroke="#291d25" strokeWidth="3" />
      <path d="M-29 48H28V55H-29Z" fill="#bd7037" />
      <path d="M-29 49H28" stroke="#ffdb81" strokeWidth="3" />
      {[-13, 14].map((x) => (
        <g key={x} transform={`translate(${x} 48)`}>
          <path d="M-6 1C-6-7 6-7 6 1Q6 5 0 4Q-6 5-6 1Z" fill="#484448" stroke="#181923" />
          <path d="M-2 4V2M2 4V2" stroke="#181923" strokeWidth="1.3" />
        </g>
      ))}
    </g>
  );
}

function Wheel({ x, large = false }: { x: number; large?: boolean }) {
  return (
    <g transform={`translate(${x} ${large ? 67 : 73}) scale(${large ? 1 : 0.625})`}>
      <circle r="16" fill="#132c32" stroke="#091d23" />
      <circle r="13" fill="#a82131" stroke="#ffcf6e" strokeWidth="2.5" />
      <g className={large ? 'express-wheel large' : 'express-wheel'}>
        <path d="M0-12V12M-12 0H12M-8-8 8 8M-8 8 8-8" stroke="#ffaf52" strokeWidth="2.5" />
        <path d="M-11 4Q0 18 11 4" stroke="#fe5863" strokeWidth="3" />
      </g>
      <circle r="4" fill="#ffebae" />
    </g>
  );
}

function Wagon({ x, cargo }: { x: number; cargo: 'tree' | 'gifts' }) {
  return (
    <g transform={`translate(${x} 0)`}>
      <g className={`express-wagon ${cargo}`}>
        {cargo === 'tree' ? (
          <g className="express-tree">
            <path d="M35 5 16 27H23L10 40H18L3 53H67L52 40H60L47 27H54Z" fill="#0c7053" stroke="#073e39" />
            <path d="M16 27 26 25 18 32M54 27 45 25 51 32M10 40 22 38 16 44M60 40 48 38 54 44" stroke="#ddfff1" strokeWidth="3.5" />
            <path d="M24 22Q35 31 46 21M16 36Q35 47 53 33" stroke="#ffc75e" strokeWidth="2.5" />
            <g className="tree-lights" stroke="none">
              <circle cx="27" cy="24" r="3" fill="#ff6861" />
              <circle cx="41" cy="25" r="3" fill="#fffad1" />
              <circle cx="22" cy="39" r="3" fill="#fff5b2" />
              <circle cx="36" cy="40" r="3" fill="#ff484b" />
              <circle cx="49" cy="36" r="3" fill="#76fcff" />
            </g>
            <path d="M35 0 38 6 45 7 40 12 41 19 35 15 29 19 30 12 25 7 32 6Z" fill="#ffdb57" stroke="#ffad35" />
          </g>
        ) : (
          <>
            <g className="express-gift">
              <path d="M19 51V20H51V51Z" fill="#db3042" />
              <path d="M16 18H54V26H16Z" fill="#fe5660" />
              <path d="M35 19C11 14 23-3 35 19C48-3 60 14 35 19ZM35 20V50" stroke="#ffdc65" strokeWidth="5" />
            </g>
            <g transform="rotate(-9 14 51)">
              <path d="M4 51V31H27V51Z" fill="#0f9475" />
              <path d="M15 31V51M3 36H28" stroke="#ffedaf" strokeWidth="4" />
            </g>
            <g transform="rotate(9 56 51)">
              <path d="M44 51V26H65V51Z" fill="#ffbb47" />
              <path d="M54 26V51M43 32H66" stroke="#e93945" strokeWidth="4" />
            </g>
          </>
        )}
        <path d="M1 48H69L64 66H6Z" fill="#b32134" />
        <path d="M2 49H68M7 63H63" stroke="#ffbd52" strokeWidth="3" />
        <path d="M2 47Q9 44 19 47T37 47" stroke="#fffaf0" strokeWidth="4" />
        <path d="M23 53H47V59H23Z" fill="#ea4a41" stroke="none" />
      </g>
      <Wheel x={15} />
      <Wheel x={55} />
    </g>
  );
}

/** A three-car steam train with the platypus at the controls. */
export function Express() {
  const id = useId();
  return (
    <svg className="christmas-express" viewBox="0 0 300 84" fill="none" stroke="#39252a" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" focusable="false">
      <defs>
        <linearGradient id={`${id}-boiler`} x2="0" y2="1">
          <stop stopColor="#ff6861" />
          <stop offset=".42" stopColor="#de293e" />
          <stop offset="1" stopColor="#83182c" />
        </linearGradient>
        <linearGradient id={`${id}-beam`}>
          <stop stopColor="#ffec96" stopOpacity=".72" />
          <stop offset="1" stopColor="#ffce5d" stopOpacity="0" />
        </linearGradient>
        <radialGradient id={`${id}-lamp`}>
          <stop stopColor="#fff9dd" />
          <stop offset=".28" stopColor="#ffce55" stopOpacity=".65" />
          <stop offset="1" stopColor="#ffb125" stopOpacity="0" />
        </radialGradient>
      </defs>
      <path d="M14 62H182" stroke="#452e2a" strokeWidth="7" />
      <path d="M14 61H182" stroke="#ffca60" strokeWidth="3" />
      <Wagon x={2} cargo="gifts" />
      <Wagon x={81} cargo="tree" />
      <g className="express-engine">
        <Cab />
        <path d="M230 35V26A8 8 0 0 1 246 26V35" fill="#ffc350" />
        <path d="M255 35V21L250 12H275L270 21V35Z" fill="#173b3e" />
        <path d="M250 12H275M256 23H269" stroke="#f2ba50" strokeWidth="4" />
        <path d="M221 29H268Q280 29 280 43V59H221Z" fill={`url(#${id}-boiler)`} />
        <path d="M228 30V55M251 30V55M269 31V55" stroke="#ffd16d" strokeWidth="5" />
        <path d="M278 55H286L298 79H287L276 65H158V55Z" fill="#cd263d" />
        <path d="M158 57H285L294 74" stroke="#ffcd68" strokeWidth="3" />
        <path d="M282 37 357 15V69L282 47Z" fill={`url(#${id}-beam)`} stroke="none" />
        <circle cx="280" cy="42" r="25" fill={`url(#${id}-lamp)`} stroke="none" />
        <circle cx="280" cy="42" r="7" fill="#fffbd5" stroke="#ffbc46" strokeWidth="3" />
      </g>
      <Wheel x={183} large />
      <Wheel x={219} large />
      <Wheel x={250} />
      <Wheel x={273} />
      <g transform="translate(183 67)">
        <g className="express-wheel large">
          <g transform="translate(8 0)">
            <g className="express-rod">
              <path d="M0 0H36" stroke="#432628" strokeWidth="7" />
              <path d="M0 0H36" stroke="#ffe3a4" strokeWidth="4" />
              <circle r="3" fill="#ffbe46" />
              <circle cx="36" r="3" fill="#ffbe46" />
            </g>
          </g>
        </g>
      </g>
      <g transform="translate(263 8)" fill="#ebf7f5" stroke="none">
        {[0, 1, 2].map((i) => (
          <g key={i} className="express-smoke" style={{ animationDelay: `-${i * 0.5}s` }}>
            <circle cx="-5" r="4.5" />
            <circle cy="-3" r="6" />
            <circle cx="5" r="4" />
          </g>
        ))}
      </g>
    </svg>
  );
}
