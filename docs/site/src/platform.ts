/** Apply the operator's override before the first paint, even on preview URLs. */
export function platformScript(source: string, mode: string | undefined) {
  if (mode !== 'off' && mode !== 'on') return source;
  return `${source}\ndocument.documentElement.toggleAttribute('data-christmas', ${mode === 'on'});\n`;
}
