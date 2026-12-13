/** A gopher peeking over the top edge of a mark, gripping it with two paws; the drawing is adapted from the Go gopher that Renée French designed (CC BY 4.0), and every colour is a token. */
export function Gopher() {
  return (
    <span className="peek" aria-hidden="true">
      <span className="peek-head">
        <svg viewBox="0 0 120 100" focusable="false">
          <g className="g-line" strokeWidth="3.2" strokeLinejoin="round">
            <ellipse className="g-body" cx="20" cy="26" rx="11" ry="10" />
            <ellipse className="g-body" cx="100" cy="26" rx="11" ry="10" />
            <path className="g-body" d="M60 10c26 0 44 16 44 44v46H16V54C16 26 34 10 60 10Z" />
            <g className="gopher-eyes">
              <circle className="g-eye" cx="40" cy="46" r="16" />
              <circle className="g-eye" cx="80" cy="46" r="16" />
              <circle className="g-ink" cx="44" cy="48" r="5.5" stroke="none" />
              <circle className="g-ink" cx="76" cy="48" r="5.5" stroke="none" />
              <circle className="g-eye" cx="45.8" cy="46" r="1.8" stroke="none" />
              <circle className="g-eye" cx="77.8" cy="46" r="1.8" stroke="none" />
            </g>
          </g>
          <path className="g-stroke" d="M20 24c3-2 6-1 7 2M100 24c-3-2-6-1-7 2" strokeWidth="2.2" strokeLinecap="round" />
          <ellipse className="g-snout g-line" cx="60" cy="69" rx="10" ry="7" strokeWidth="2.6" />
          <ellipse className="g-ink" cx="60" cy="64.5" rx="5" ry="3.4" />
          <path className="g-eye g-line" d="M55.6 74h8.8v8.4h-8.8Z" strokeWidth="2.2" strokeLinejoin="round" />
          <path className="g-stroke" d="M60 74v8.4" strokeWidth="1.6" />
          <g className="g-line christmas-hat" strokeWidth="3" strokeLinejoin="round">
            <path fill="var(--santa-red)" d="M28 14Q42-38 71-30Q94-27 107-6L95 0 79-9 89 17Z" />
            <path fill="var(--santa-shade)" stroke="none" d="M45 10Q66 4 72-14L78-8 85 14Z" />
            <path className="g-eye" d="M27 8Q55 1 90 10C98 12 96 27 88 25Q54 17 27 23C19 24 18 11 27 8Z" />
            <circle className="g-eye" cx="103" cy="-3" r="10" />
          </g>
        </svg>
      </span>
      <svg className="peek-paws" viewBox="0 0 120 24" focusable="false">
        <g className="paw">
          <ellipse className="g-body g-line" cx="24" cy="12" rx="12" ry="9" strokeWidth="3.2" />
          <path className="g-stroke" d="M20.6 15v-5M27.4 15v-5" strokeWidth="2.2" strokeLinecap="round" />
        </g>
        <g className="paw">
          <ellipse className="g-body g-line" cx="96" cy="12" rx="12" ry="9" strokeWidth="3.2" />
          <path className="g-stroke" d="M92.6 15v-5M99.4 15v-5" strokeWidth="2.2" strokeLinecap="round" />
        </g>
      </svg>
    </span>
  );
}
