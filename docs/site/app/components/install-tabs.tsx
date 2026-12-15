import { useId, useState } from 'react';
import { agentPrompt, agentPromptWords } from '@/lib/agent-prompt';
import type { Lang } from '@/lib/i18n';
import { installCommand } from '@/lib/shared';
import { button } from '@/lib/skin';
import { useCopy } from '@/lib/use-copy';
import { TypedCommand } from './copy';
import { Segmented } from './segmented';

type Method = 'go' | 'mise' | 'script' | 'brew' | 'agent';

type Kind = 'command' | 'agent' | 'coming';

const commands: Partial<Record<Method, string>> = {
  go: installCommand,
  mise: 'mise use -g go:vxc.versatile.sh/cmd/vxc@latest',
  script: 'curl -fsSL vxc.versatile.sh/install | sh',
};

const methods: Method[] = ['go', 'mise', 'script', 'brew', 'agent'];

/** The install methods as a segmented control over one panel that never changes: a single box whose text and copy action follow the chosen tab, so nothing mounts, unmounts or moves when the tab changes. A command is copyable, a method still coming is a plain note whose copy action keeps its place hidden, and the last choice is the prompt for a coding agent; a prompt the browser cannot copy is shown over the page, never in the flow, to select by hand. */
export function InstallTabs({ lang, label, tabs, coming, copy, copied }: { lang: Lang; label: string; tabs: Record<Method, string>; coming: string; copy: string; copied: string }) {
  const [method, setMethod] = useState<Method>('go');
  const [typed, setTyped] = useState(true);
  const ids = useId();
  const words = agentPromptWords(lang);
  const command = commands[method];
  const kind: Kind = method === 'agent' ? 'agent' : command ? 'command' : 'coming';
  const text = kind === 'agent' ? words.line : (command ?? coming);
  const value = kind === 'agent' ? agentPrompt(lang, 'both') : (command ?? '');
  const { state, copy: write } = useCopy(value, 1600);
  const done = state === 'copied';
  return (
    <div className="install" data-attached="">
      <Segmented
        label={label}
        value={method}
        options={methods}
        names={tabs}
        onChange={(next) => {
          setTyped(false);
          setMethod(next);
        }}
        tabs
        attached
        ids={ids}
        panel={`${ids}-panel`}
      />
      <div role="tabpanel" id={`${ids}-panel`} aria-labelledby={`${ids}-tab-${method}`} className="install-panel">
        <div className="command bubble" data-kind={kind}>
          <code>
            {kind === 'command' ? (
              <span className="prompt" aria-hidden="true">
                ${' '}
              </span>
            ) : null}
            {typed && method === 'go' ? <TypedCommand command={text} /> : text}
          </code>
          <button type="button" className={`${button({ variant: 'accent', size: 'sm' })} swap`} onClick={write} data-copied={done || undefined} data-off={kind === 'coming' || undefined} disabled={kind === 'coming'} aria-hidden={kind === 'coming' || undefined} tabIndex={kind === 'coming' ? -1 : undefined} aria-label={`${kind === 'agent' ? words.copy : copy}: ${kind === 'agent' ? words.line : text}`}>
            <span className="idle">{kind === 'agent' ? words.copy : copy}</span>
            <span className="done">{copied}</span>
            <span className="sizer" aria-hidden="true">
              {copied}
            </span>
          </button>
          <span className="sr-only" role="status">
            {done ? (kind === 'agent' ? words.copied : copied) : ''}
          </span>
          {state === 'failed' && kind === 'agent' ? <textarea className="agent-prompt-manual bubble" readOnly rows={8} aria-label={words.copy} value={value} onFocus={(event) => event.currentTarget.select()} /> : null}
        </div>
      </div>
    </div>
  );
}
