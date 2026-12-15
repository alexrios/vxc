import type { Lang } from './i18n';
import { isToolListed, isToolShown } from '../../src/visibility';
import type { Status } from './source';
import { org, repoUrl } from './shared';

type Tool = { id: string; name: string; what: string; status: Status; href: string };

type Strings = {
  nav: { guide: string; tools: string; learn: string; contribute: string; benchmarks: string; resources: string; sponsor: string; playground: string };
  sidebar: { introduction: string; configure: string; features: string; migration: string; reference: string; resources: string; contribute: string; overview: string; rules: string; linters: string; results: string };
  status: Record<Status, string>;
  tools: Tool[];
  meta: { title: string; description: string };
  hero: { lines: [string, string]; mark: string; lead: string; note: string; start: string; numbers: string; github: string; copy: string; copied: string; install: string; tabs: Record<'go' | 'mise' | 'script' | 'brew' | 'agent', string>; coming: string };
  race: { lines: [string, string]; mark: string; lead: string; report: string; method: string; gridLink: string };
  savings: { lines: [string, string]; mark: string; lead: string };
  acceptance: { lines: [string, string]; fallback: [string, string]; lead: string; leadOneRun: string; leadFallback: string };
  suite: { lines: [string, string]; lead: string; same: string; guide: string; bench: string };
  strip: { lines: [string, string]; lead: string; scenario: Record<'cold' | 'edit' | 'runs', string>; median: string; range: string; faster: string; preview: string; record: string; vs: string; axis: string; all: string };
  parity: { lines: [string, string]; lead: string; tool: string; peer: string; on: string; proof: string; partial: string };
  grid: { lines: [string, string]; lead: string };
  how: { lines: [string, string]; steps: { title: string; text: string }[]; output: string };
  faq: { lines: [string, string]; items: { q: string; a: string; tool?: string }[] };
  close: { lines: [string, string]; mark: string; lead: string; start: string; discord: string };
  footer: { docs: string; tools: string; resources: string; project: string; by: string; gopher: string; changelog: string; license: string; security: string };
  notFound: { title: string; back: string };
  family: { more: string; items: { id: string; name: string; what: string; href: string; preview: boolean }[] };
  resources: { title: string; description: string; lines: [string, string]; lead: string; groups: { title: string; items: { name: string; what: string; href: string }[] }[]; repositories: { title: string; what: string }; external: string };
  sponsor: { title: string; description: string; lines: [string, string]; mark: string; lead: string; why: { title: string; text: string }[]; ask: string; wall: string; empty: string; slot: string };
  playground: PlaygroundStrings;
  preview: string;
};

type PlaygroundStrings = {
  title: string;
  description: string;
  lines: [string, string];
  lead: string;
  mode: string;
  examples: string;
  exampleNames: Record<string, string>;
  editor: string;
  loading: string;
  failed: string;
  retry: string;
  formatted: string;
  changed: (n: number) => string;
  views: string;
  diff: string;
  output: string;
  apply: string;
  copy: string;
  copied: string;
  share: string;
  shared: string;
  options: Record<'simplify' | 'fumpt' | 'imports', { name: string; hint: string }>;
  optionsLabel: string;
  findings: (n: number) => string;
  none: string;
  syntaxError: string;
  rulesTitle: string;
  rulesLead: string;
  rulesOnly: string;
  optIn: string;
  categories: Record<string, string>;
  unchanged: (n: number) => string;
  private: string;
  size: string;
};

const en: Strings = {
  nav: { guide: 'Guide', tools: 'Tools', learn: 'Learn', contribute: 'Contribute', benchmarks: 'Benchmarks', resources: 'Resources', sponsor: 'Sponsor', playground: 'Playground' },
  sidebar: { introduction: 'Introduction', configure: 'Configure and integrate', features: 'Features', migration: 'Migration', reference: 'Reference', resources: 'Resources', contribute: 'Contribute', overview: 'Overview', rules: 'Rules', linters: 'Linters', results: 'All benchmark results' },
  status: {
    available: 'Available',
    preview: 'Preview',
    developer: 'Developer tool',
    internal: 'Inside vxlint',
    planned: 'Planned',
    research: 'In research',
    'coming-soon': 'Coming soon',
  },
  tools: [
    { id: 'vxlint', name: 'vxlint', what: 'Linter: syntax rules per file, in parallel', status: 'available', href: '/docs/guide/linter' },
    { id: 'vxfmt', name: 'vxfmt', what: 'Formatter: gofmt, gofumpt, goimports, swaggo, gci and golines in one pass, byte-identical', status: 'available', href: '/docs/guide/formatter' },
    { id: 'vxtest', name: 'vxtest', what: 'Runs go test on only the packages a change can affect', status: 'preview', href: '/docs/guide/test-runner' },
  ],
  meta: {
    title: 'vxc: high-performance Go tools',
    description:
      'A suite of Go tools on one parser and one package loader: vxlint lints and vxfmt formats byte for byte like gofmt, gofumpt and goimports. Every number on the page is a recorded run.',
  },
  hero: {
    lines: ['High-performance Go tools.', 'Lint and format. Same output.'],
    mark: 'Go',
    lead: 'Lint and format Go on one parser and one package loader. Put {vxlint} or {vxfmt} beside the tools you run today.',
    note: 'Installing needs Go {go} or later (an older Go fetches the toolchain by itself); the code you check can target any Go version.',
    start: 'Get started',
    numbers: 'See the benchmarks',
    github: 'GitHub',
    copy: 'Copy',
    copied: 'Copied',
    install: 'Install',
    tabs: { go: 'go install', mise: 'mise', script: 'Install script', brew: 'Homebrew', agent: 'Set up with your agent' },
    coming: 'Coming. Until then, the install script puts the prebuilt binaries of a release on your machine, with no Go at all.',
  },
  race: {
    lines: ['Same work, same findings.', 'A fraction of the time.'],
    mark: 'fraction',
    lead: 'Every row is a measured run on a public Go project at a pinned commit, four physical cores, median of the runs. A speedup is claimed only where both tools reported the same findings; the other rows are context.',
    report: 'All vxlint benchmarks',
    method: 'How it is measured',
    gridLink: 'Benchmark grid',
  },
  acceptance: {
    lines: ['{total} public Go repositories, as they are.', '{coldMedian}× faster at the median. Slower on none.'],
    fallback: ['{total} public repositories, as they are.', 'Timed where the findings match.'],
    lead: 'golangci-lint {peer} and vxlint on pinned commits of {total} popular Go repositories, each as it is (its own config, or the golangci-lint defaults without one), on GitHub-hosted runners. A repository is timed only where both report the same findings: {comparable} are. With empty caches and after a one-file edit, vxlint used less wall and CPU time on all {comparable}, the lowest at {lowest}×; {faster} of them beyond the noise band, the other {unjudged} on a toolchain whose band was not measured. The rerun row and the memory column show where it is not ahead.',
    leadOneRun: 'golangci-lint {peer} and vxlint on pinned commits of {total} popular Go repositories, each as it is (its own config, or the golangci-lint defaults without one), on GitHub-hosted runners. A repository is timed only where both report the same findings and both have a record in this run: {comparable} are. This is one run per repository, the first of three planned: with empty caches and after a one-file edit, vxlint used less wall and CPU time on all {comparable}, the lowest at {lowest}×. One run has no noise band, so these ratios are indicative until the other two runs land. The rerun row and the memory column show where it is not ahead.',
    leadFallback: 'golangci-lint {peer} and vxlint on pinned commits of {total} popular Go repositories, each as it is (its own config, or the golangci-lint defaults without one), on GitHub-hosted runners. A repository is timed only where both report the same findings: {comparable} are. Each cell gives the median ratio and how the repositories split.',
  },
  savings: {
    lines: ['A month of waiting on CI,', 'given back.'],
    mark: 'month',
    lead: 'Put in your team. Every second below comes from a recorded run of the tool and its peer, named with its repository and its record ids or CI run; change the scenario of a step to see another recorded case.',
  },
  suite: {
    lines: ['Two tools, one install.', 'Use one, or both.'],
    lead: 'Each tool is its own binary and runs beside the tools you have, so you can start with the slowest step of your pipeline. The vxc command runs any of them.',
    same: 'Same output as',
    guide: 'Read the guide',
    bench: 'Benchmarks',
  },
  strip: {
    lines: ['Faster, measured.', 'Same findings, less time.'],
    lead: 'Median wall-time speedup of each tool over the tool you run today, from the published record behind each number.',
    scenario: { cold: 'empty caches', edit: 'after a one-file edit', runs: 'recorded runs' },
    median: 'median of {n} repositories',
    range: '{lo} to {hi}',
    faster: 'faster',
    preview: 'Preview',
    record: 'Record',
    vs: 'vs',
    axis: 'Speedup, log scale',
    all: 'All the numbers',
  },
  parity: {
    lines: ['Same output,', 'proven before any number.'],
    lead: 'A speed claim counts only where both tools gave the same result. Each pair below is checked by a parity test on public repositories, and the command runs it again.',
    tool: 'Tool',
    peer: 'Checked against',
    on: 'Same result on',
    proof: 'Run it again',
    partial: 'partial',
  },
  grid: {
    lines: ['One toolchain,', 'built one tool at a time.'],
    lead: 'Every part of vxc carries its status. vxlint and vxfmt run today; the rest of the plan stays marked as a plan.',
  },
  how: {
    lines: ['Parse once.', 'Run every rule.'],
    steps: [
      { title: 'Walk', text: 'Lists the files go list ./... would see, stops at nested modules and skips testdata, vendor and hidden folders.' },
      { title: 'Parse', text: 'One worker per core loads each file under the build constraints of the platform and parses it once.' },
      { title: 'Check', text: 'Every syntax rule runs on that tree. A syntax rule never sees types, so nothing is compiled; typed analyzers run with -typed or, with no config file, as the golangci-lint default set.' },
      { title: 'Report', text: 'Findings are sorted by file, line and column, so the output is the same on every run.' },
    ],
    output: 'On cobra, 576 findings and a summary on standard error:',
  },
  faq: {
    lines: ['Questions,', 'answered plainly.'],
    items: [
      {
        q: 'What is vxc?',
        a: 'A suite of Go developer tools built on one parser and one package loader. Each tool is its own binary, and the vxc command runs any of them: vxc lint, vxc fmt.',
      },
      {
        q: 'Which tools exist today?',
        a: 'vxlint, the linter; vxfmt, the formatter. The parser and the package loader ship inside them, not as tools of their own. Anything else stays off this site until it ships.',
      },
      {
        q: 'Does vxfmt match gofmt and gofumpt byte for byte?',
        a: 'Yes, at pinned versions. Its conformance run puts 150 scenarios through vxfmt and through gofmt, gofmt -s, gofumpt and goimports: 150 of 150 equal for each, no divergence. On cobra, etcd, prometheus, hugo and kubernetes no file differs.',
      },
      {
        tool: 'vxtest',
        q: 'How does vxtest pick the tests to run?',
        a: 'It lists the files changed since the merge base with --base (origin/main by default), loads the package graph, and runs go test on every package that owns a changed file and every package whose tests import one. When it cannot be sure (no git history, a go.mod or go.sum change beyond a version bump, a module that fails to load) it runs every package and says why.',
      },
      {
        q: 'Is it safe to switch?',
        a: 'Every speed claim is made only where both tools gave the same result. On the pinned commits of 100 public Go repositories, vxlint gives the same findings as golangci-lint 2.15.0 on 91; 8 differ only on a package that does not load at that commit, and on 1 both tools fail the same way. No finding of an enabled linter differs. Each run is published with its data, and the command runs it again.',
      },
      {
        q: 'How do I install it?',
        a: 'go install vxc.versatile.sh/cmd/vxc@latest installs the vxc command; each tool also installs on its own. Installing needs Go {go} or later; the code you check can target any Go version. curl -fsSL vxc.versatile.sh/install | sh installs the prebuilt binaries of the latest release instead, with no Go; Homebrew is coming.',
      },
      {
        q: 'Does vxlint replace golangci-lint?',
        a: 'For checking, yes. All 115 golangci-lint linters run natively, each under its golangci-lint name, and all six formatters are in vxfmt; vxlint reads your .golangci.yml as it is: among 62 public repositories that have one, 57 give the same findings, 4 differ only on a package that does not load and 1 fails the same way under both tools. Not in this release: a fixer (--fix), the severity gosec gives each finding and a language server for vxc lint, so keep golangci-lint for those.',
      },
      {
        q: 'Why is it so much faster?',
        a: "A syntax rule needs one parsed file, not loaded packages. A run of the syntax rules never type-checks, so it never compiles a dependency, and it skips function bodies no rule reads. The typed analyzers run with -typed, or as golangci-lint's default set when no config file exists, and check packages one at a time against a persistent cache.",
      },
      {
        q: 'How do I run it in CI?',
        a: 'Run vxlint, which reports a syntax error inside a function body with or without -full-parse, and pick -format github for annotations or -format sarif for code scanning. Exit 1 means error findings; exit 2 means a failure, and 3, 4, 5 and 7 follow golangci-lint.',
      },
    ],
  },
  close: {
    lines: ['Lint before you commit.', 'It is already done.'],
    mark: 'done',
    lead: 'Install vxc, run vxc lint and vxc fmt on a module, and read the result in the time it takes to look at the terminal.',
    start: 'Read the quickstart',
    discord: 'Join the Discord',
  },
  footer: {
    docs: 'Docs',
    tools: 'Tools',
    resources: 'Resources',
    project: 'Project',
    by: 'vxc is built by versatile.sh.',
    gopher: 'The gopher is adapted from the Go gopher by Renée French,',
    changelog: 'Releases',
    license: 'MIT licence',
    security: 'Security',
  },
  notFound: { title: 'Page not found', back: 'Back to the docs' },
  family: {
    more: 'More from versatile.sh',
    items: [
      { id: 'vxtest', name: 'vxtest', what: 'Runs go test on only the packages a change can affect', href: '/docs/guide/test-runner', preview: true },
      { id: 'vtc', name: 'vtc', what: 'Test orchestrator', href: 'https://github.com/versatile-sh/vtc', preview: true },
      { id: 'shinsoku', name: 'shinsoku', what: 'Task runner', href: 'https://github.com/versatile-sh/shinsoku', preview: true },
      { id: 'versatile', name: 'versatile.sh', what: 'The team and everything it builds', href: 'https://versatile.sh', preview: false },
    ],
  },
  resources: {
    title: 'Resources',
    description: 'The proof behind every number, the guides for your editor and CI, the changelog, the logos and the community of vxc.',
    lines: ['Everything around the tools.', 'In one place.'],
    lead: 'The proof behind each number, the setup guides for your editor and your CI, the releases, the artwork, and where to talk to us.',
    groups: [
      {
        title: 'Benchmarks',
        items: [
          { name: 'Benchmark methodology', what: 'How every run is set up, timed and compared.', href: '/docs/learn/benchmark-methodology' },
          { name: 'The 100-repository run', what: 'What the acceptance run over public repositories covers.', href: '/docs/learn/benchmark-methodology#the-100-repository-run-what-it-covers' },
          { name: 'Benchmark grid', what: 'Every recorded comparison in one table.', href: '/docs/guide/benchmark-grid' },
          { name: 'vxlint benchmarks', what: 'The linter against golangci-lint, with its records.', href: '/docs/guide/linter/benchmarks' },
        ],
      },
      {
        title: 'Editors, CI and agents',
        items: [
          { name: 'vxlint in your editor', what: 'Diagnostics and fixes as you type.', href: '/docs/guide/linter/editors' },
          { name: 'vxlint in CI', what: 'Run the linter in your pipeline and read its exit codes.', href: '/docs/guide/linter/ci' },
          { name: 'vxfmt in your editor', what: 'Format on save with the same output as the tools you use.', href: '/docs/guide/formatter/editors' },
          { name: 'vxfmt in CI', what: 'Check the formatting of every pull request.', href: '/docs/guide/formatter/ci' },
          { name: 'Coding agents', what: 'Let an agent run the linter and read its findings.', href: '/docs/guide/linter/coding-agents' },
          { name: 'Migrate from golangci-lint', what: 'Move your configuration over, step by step.', href: '/docs/guide/linter/migrate-from-golangci-lint' },
        ],
      },
      {
        title: 'Releases',
        items: [
          { name: 'Changelog', what: 'What changed in each release.', href: '/docs/guide/releases' },
          { name: 'Versioning', what: 'What counts as a breaking change and how to pin a version.', href: '/docs/guide/linter/versioning' },
        ],
      },
      {
        title: 'Logos and mascot',
        items: [{ name: 'Logo and mascot art', what: 'The wordmark, the banners and the platypus, as they are in the repository.', href: `${repoUrl}/tree/main/docs/assets` }],
      },
      {
        title: 'Community',
        items: [
          { name: 'GitHub', what: 'The source, the issues and the releases.', href: repoUrl },
          { name: 'Discord', what: 'Ask a question or share a result.', href: org.discord },
          { name: 'X', what: 'News from versatile.sh.', href: org.x },
          { name: 'Bluesky', what: 'News from versatile.sh.', href: org.bluesky },
          { name: 'Security reports', what: 'How to report a vulnerability privately.', href: '/docs/contribute/security' },
        ],
      },
    ],
    repositories: { title: 'Benchmark repositories', what: 'The public Go projects every run is measured on. Each link opens the project on GitHub.' },
    external: 'opens in a new tab',
  },
  sponsor: {
    title: 'Sponsor vxc',
    description: 'vxc is built in the open and stays MIT. Sponsoring pays for the maintenance and the benchmark hardware.',
    lines: ['Keep vxc fast.', 'Keep it open.'],
    mark: 'open',
    lead: 'vxc is built in the open and stays MIT. If your team runs Go in CI and wants faster lint, format and test runs, sponsoring pays for the maintenance and the benchmark hardware, and puts your logo here.',
    why: [
      { title: 'Why sponsor', text: 'Your pipeline runs a linter and a formatter on every pull request. A sponsor keeps both maintained and measured, and keeps them open under the MIT licence.' },
      { title: 'What it funds', text: 'The maintenance of the tools, and the hardware the benchmarks run on, so that every number on this site stays a recorded run.' },
      { title: 'How to sponsor today', text: 'Sponsor vxc on Ko-fi, once or monthly. For a logo on this page or anything your team needs, open an issue titled "Sponsor" on GitHub.' },
    ],
    ask: 'Sponsor on Ko-fi',
    wall: 'Sponsors',
    empty: 'vxc has no sponsors yet.',
    slot: 'your logo here',
  },
  playground: {
    title: 'Playground',
    description: 'Paste Go code and run vxfmt and the syntax rules of vxlint in your browser. Nothing is uploaded: both tools run as WebAssembly on your machine.',
    lines: ['Try vxfmt and vxlint', 'right here.'],
    lead: 'Paste Go code. vxfmt shows the diff it would apply and vxlint lists its findings with line and column. Both run as WebAssembly in this tab, so your code never leaves the page.',
    mode: 'Tool',
    examples: 'Examples',
    exampleNames: { format: 'Imports and spacing', fumpt: 'Blank lines and var', lint: 'Init and comments', hot: 'Hot-path rules' },
    editor: 'Go source',
    loading: 'Loading the WebAssembly build',
    failed: 'The WebAssembly build did not load.',
    retry: 'Try again',
    formatted: 'Already formatted. vxfmt changes nothing.',
    changed: (n) => `${n} ${n === 1 ? 'line' : 'lines'} changed`,
    views: 'Result view',
    diff: 'Diff',
    output: 'Output',
    apply: 'Apply to editor',
    copy: 'Copy',
    copied: 'Copied',
    share: 'Copy link',
    shared: 'Link copied',
    options: {
      simplify: { name: 'gofmt -s', hint: 'Simplify composite literals, slices and ranges' },
      fumpt: { name: 'gofumpt', hint: 'The stricter style of gofumpt' },
      imports: { name: 'goimports', hint: 'Group and sort imports; it adds and removes none here' },
    },
    optionsLabel: 'Passes',
    findings: (n) => `${n} ${n === 1 ? 'finding' : 'findings'}`,
    none: 'No findings from the rules switched on.',
    syntaxError: 'Syntax error',
    rulesTitle: 'Rules',
    rulesLead: 'The playground runs the syntax rules of vxlint: they read one file and need no packages. Rules that read a module, a layout or a configuration file, and every typed rule, run only in the command.',
    rulesOnly: 'Run only in the command: layout, deny-import, import-policy, file-header, adr-ref, nolint-unused and the typed rules.',
    optIn: 'off by default',
    categories: { correctness: 'Correctness', suspicious: 'Suspicious', style: 'Style', perf: 'Performance', restriction: 'Restriction', pedantic: 'Pedantic' },
    unchanged: (n) => `${n} unchanged ${n === 1 ? 'line' : 'lines'}`,
    private: 'Runs in your browser. Nothing is sent to a server.',
    size: 'WebAssembly build, downloaded once when this page opens.',
  },
  preview: 'Its flags, configuration and output can change between releases, and it has no published benchmark.',
};

const ptBr: Strings = {
  nav: { guide: 'Guia', tools: 'Ferramentas', learn: 'Aprender', contribute: 'Contribuir', benchmarks: 'Benchmarks', resources: 'Recursos', sponsor: 'Patrocínio', playground: 'Playground' },
  sidebar: { introduction: 'Introdução', configure: 'Configurar e integrar', features: 'Funcionalidades', migration: 'Migração', reference: 'Referência', resources: 'Recursos', contribute: 'Contribuir', overview: 'Visão geral', rules: 'Regras', linters: 'Linters', results: 'Todos os resultados' },
  status: {
    available: 'Disponível',
    preview: 'Prévia',
    developer: 'Ferramenta de desenvolvimento',
    internal: 'Dentro do vxlint',
    planned: 'Planejado',
    research: 'Em pesquisa',
    'coming-soon': 'Em breve',
  },
  tools: [
    { id: 'vxlint', name: 'vxlint', what: 'Linter: regras de sintaxe por arquivo, em paralelo', status: 'available', href: '/docs/guide/linter' },
    { id: 'vxfmt', name: 'vxfmt', what: 'Formatador: gofmt, gofumpt, goimports, swaggo, gci e golines em uma passada, idêntico byte a byte', status: 'available', href: '/docs/guide/formatter' },
    { id: 'vxtest', name: 'vxtest', what: 'Roda go test só nos pacotes que uma mudança pode afetar', status: 'preview', href: '/docs/guide/test-runner' },
  ],
  meta: {
    title: 'vxc: ferramentas Go de alto desempenho',
    description:
      'Uma suíte de ferramentas Go sobre um parser e um carregador de pacotes: o vxlint faz lint e o vxfmt formata byte a byte como gofmt, gofumpt e goimports. Todo número da página é uma execução registrada.',
  },
  hero: {
    lines: ['Ferramentas Go rápidas.', 'Lint e formatação. Mesma saída.'],
    mark: 'Go',
    lead: 'Lint e formatação de Go sobre um parser e um carregador de pacotes. Coloque o {vxlint} ou o {vxfmt} ao lado das ferramentas que você já roda.',
    note: 'Instalar pede Go {go} ou mais novo (um Go mais antigo baixa a toolchain sozinho); o código que você checa pode mirar qualquer versão do Go.',
    start: 'Começar',
    numbers: 'Ver os benchmarks',
    github: 'GitHub',
    copy: 'Copiar',
    copied: 'Copiado',
    install: 'Instalar',
    tabs: { go: 'go install', mise: 'mise', script: 'Script de instalação', brew: 'Homebrew', agent: 'Configurar com seu agente' },
    coming: 'Em breve. Até lá, o script de instalação coloca os binários prontos de uma versão na sua máquina, sem Go nenhum.',
  },
  race: {
    lines: ['Mesmo trabalho, mesmos achados.', 'Uma fração do tempo.'],
    mark: 'fração',
    lead: 'Cada linha é uma execução medida num projeto Go público num commit fixo, quatro núcleos físicos, mediana das execuções. Um ganho só é declarado onde as duas ferramentas deram os mesmos achados; as outras linhas são contexto.',
    report: 'Todos os benchmarks do vxlint',
    gridLink: 'Grade de benchmarks',
    method: 'Como é medido',
  },
  acceptance: {
    lines: ['{total} repositórios Go públicos, como estão.', '{coldMedian}× mais rápido na mediana. Mais lento em nenhum.'],
    fallback: ['{total} repositórios públicos, como estão.', 'Medidos onde os achados batem.'],
    lead: 'golangci-lint {peer} e vxlint em commits fixos de {total} repositórios Go populares, cada um como está (com a própria config, ou o padrão do golangci-lint sem uma), em runners hospedados do GitHub. Um repositório só é cronometrado quando os dois apontam os mesmos achados: são {comparable}. Com caches vazios e depois de editar um arquivo, o vxlint gastou menos tempo de parede e de CPU em todos os {comparable}, o menor ganho em {lowest}×; {faster} deles além da faixa de ruído, os outros {unjudged} num toolchain cuja faixa não foi medida. A linha da nova execução e a coluna de memória mostram onde ele não fica à frente.',
    leadOneRun: 'golangci-lint {peer} e vxlint em commits fixos de {total} repositórios Go populares, cada um como está (com a própria config, ou o padrão do golangci-lint sem uma), em runners hospedados do GitHub. Um repositório só é cronometrado quando os dois apontam os mesmos achados e os dois têm registro nesta rodada: são {comparable}. Esta é uma execução por repositório, a primeira de três planejadas: com caches vazios e depois de editar um arquivo, o vxlint gastou menos tempo de parede e de CPU em todos os {comparable}, o menor ganho em {lowest}×. Uma execução não tem faixa de ruído, então essas razões são indicativas até as outras duas chegarem. A linha da nova execução e a coluna de memória mostram onde ele não fica à frente.',
    leadFallback: 'golangci-lint {peer} e vxlint em commits fixos de {total} repositórios Go populares, cada um como está (com a própria config, ou o padrão do golangci-lint sem uma), em runners hospedados do GitHub. Um repositório só é cronometrado quando os dois apontam os mesmos achados: são {comparable}. Cada célula traz a razão mediana e como os repositórios se dividem.',
  },
  savings: {
    lines: ['Um mês esperando o CI,', 'de volta para o time.'],
    mark: 'mês',
    lead: 'Coloque o seu time. Cada segundo abaixo vem de uma execução registrada da ferramenta e do par, citada com o repositório e os ids dos registros ou a execução de CI; troque o cenário de uma etapa para ver outro caso registrado.',
  },
  suite: {
    lines: ['Duas ferramentas, uma instalação.', 'Use uma, ou as duas.'],
    lead: 'Cada ferramenta é um binário próprio e roda ao lado das ferramentas que você já tem, então você pode começar pelo passo mais lento do seu pipeline. O comando vxc roda qualquer uma.',
    same: 'Mesma saída que',
    guide: 'Ler o guia',
    bench: 'Benchmarks',
  },
  strip: {
    lines: ['Mais rápido, medido.', 'Mesmos achados, menos tempo.'],
    lead: 'Ganho mediano de tempo de parede de cada ferramenta sobre a que você roda hoje, com o registro publicado por trás de cada número.',
    scenario: { cold: 'caches vazios', edit: 'depois de editar um arquivo', runs: 'execuções registradas' },
    median: 'mediana de {n} repositórios',
    range: '{lo} a {hi}',
    faster: 'mais rápido',
    preview: 'Prévia',
    record: 'Registro',
    vs: 'contra',
    axis: 'Ganho, escala logarítmica',
    all: 'Todos os números',
  },
  parity: {
    lines: ['Mesma saída,', 'provada antes de qualquer número.'],
    lead: 'Um ganho de velocidade só conta onde as duas ferramentas deram o mesmo resultado. Cada par abaixo é checado por um teste de paridade em repositórios públicos, e o comando roda de novo.',
    tool: 'Ferramenta',
    peer: 'Checado contra',
    on: 'Mesmo resultado em',
    proof: 'Rodar de novo',
    partial: 'parcial',
  },
  grid: {
    lines: ['Uma toolchain,', 'construída uma ferramenta por vez.'],
    lead: 'Cada parte do vxc mostra seu estado. O vxlint e o vxfmt rodam hoje; o resto do plano continua marcado como plano.',
  },
  how: {
    lines: ['Um parse.', 'Todas as regras.'],
    steps: [
      { title: 'Percorrer', text: 'Lista os arquivos que go list ./... veria, para em módulos aninhados e pula testdata, vendor e pastas ocultas.' },
      { title: 'Ler', text: 'Um worker por núcleo carrega cada arquivo sob as restrições de build da plataforma e faz o parse uma vez.' },
      { title: 'Checar', text: 'Cada regra de sintaxe roda nessa árvore. Uma regra de sintaxe nunca vê tipos, então nada é compilado; os analisadores tipados rodam com -typed ou, sem arquivo de configuração, como o conjunto padrão do golangci-lint.' },
      { title: 'Relatar', text: 'Os achados são ordenados por arquivo, linha e coluna, então a saída é a mesma em toda execução.' },
    ],
    output: 'No cobra, 576 achados e um resumo na saída de erro:',
  },
  faq: {
    lines: ['Perguntas,', 'respostas diretas.'],
    items: [
      {
        q: 'O que é o vxc?',
        a: 'Uma suíte de ferramentas Go sobre um parser e um carregador de pacotes próprios. Cada ferramenta é um binário, e o comando vxc roda qualquer uma: vxc lint, vxc fmt.',
      },
      {
        q: 'Quais ferramentas existem hoje?',
        a: 'O vxlint, o linter; o vxfmt, o formatador. O parser e o carregador de pacotes vêm dentro delas, não como ferramentas à parte. O resto fica fora deste site até ser lançado.',
      },
      {
        q: 'O vxfmt bate byte a byte com gofmt e gofumpt?',
        a: 'Sim, em versões fixas. A rodada de conformidade passa 150 cenários pelo vxfmt e por gofmt, gofmt -s, gofumpt e goimports: 150 de 150 iguais em cada um, sem divergência. Em cobra, etcd, prometheus, hugo e kubernetes nenhum arquivo difere.',
      },
      {
        tool: 'vxtest',
        q: 'Como o vxtest escolhe os testes?',
        a: 'Ele lista os arquivos alterados desde a base de merge com --base (origin/main por padrão), carrega o grafo de pacotes e roda go test em cada pacote dono de um arquivo alterado e em cada pacote cujos testes importam um deles. Quando não tem certeza (sem histórico git, mudança no go.mod ou no go.sum além de uma troca de versão, módulo que não carrega), roda todos os pacotes e diz por quê.',
      },
      {
        q: 'É seguro trocar?',
        a: 'Todo ganho de velocidade só é declarado onde as duas ferramentas deram o mesmo resultado. Nos commits fixos de 100 repositórios Go públicos, o vxlint dá os mesmos achados do golangci-lint 2.15.0 em 91; 8 diferem só em um pacote que não carrega naquele commit, e em 1 as duas ferramentas falham do mesmo jeito. Nenhum achado de um linter ativado difere. Cada rodada é publicada com os dados, e o comando a roda de novo.',
      },
      {
        q: 'Como instalo?',
        a: 'go install vxc.versatile.sh/cmd/vxc@latest instala o comando vxc; cada ferramenta também se instala sozinha. Instalar pede Go {go} ou mais novo; o código que você checa pode mirar qualquer versão do Go. Em vez disso, curl -fsSL vxc.versatile.sh/install | sh instala os binários prontos da versão mais recente, sem Go; o Homebrew está chegando.',
      },
      {
        q: 'O vxlint substitui o golangci-lint?',
        a: 'Para checar, sim. Os 115 linters do golangci-lint rodam nativamente, cada um com o nome que tem no golangci-lint, e os seis formatadores estão no vxfmt; o vxlint lê o seu .golangci.yml como está: entre 62 repositórios públicos que têm um, 57 dão os mesmos achados, 4 diferem só em um pacote que não carrega e 1 falha do mesmo jeito nas duas ferramentas. Fora desta versão: correção automática (--fix), a severidade própria do gosec na saída e um servidor de linguagem para o vxc lint, então mantenha o golangci-lint para isso.',
      },
      {
        q: 'Por que é tão mais rápido?',
        a: 'Uma regra de sintaxe precisa de um arquivo lido, não de pacotes carregados. Uma execução das regras de sintaxe nunca checa tipos, então nunca compila uma dependência, e pula corpos de função que nenhuma regra lê. Os analisadores tipados rodam com -typed, ou como o conjunto padrão do golangci-lint quando não há arquivo de configuração, e checam os pacotes um por vez contra um cache persistente.',
      },
      {
        q: 'Como rodo no CI?',
        a: 'Rode vxlint, que relata um erro de sintaxe dentro de um corpo de função com ou sem -full-parse, e escolha -format github para anotações ou -format sarif para code scanning. Saída 1 quer dizer achados de erro; saída 2, uma falha, e 3, 4, 5 e 7 seguem o golangci-lint.',
      },
    ],
  },
  close: {
    lines: ['Lint antes do commit.', 'Já terminou.'],
    mark: 'terminou',
    lead: 'Instale o vxc, rode vxc lint e vxc fmt num módulo e leia o resultado no tempo de olhar para o terminal.',
    start: 'Ler o guia rápido',
    discord: 'Entrar no Discord',
  },
  footer: {
    docs: 'Docs',
    tools: 'Ferramentas',
    resources: 'Recursos',
    project: 'Projeto',
    by: 'O vxc é feito pela versatile.sh.',
    gopher: 'O gopher é adaptado do Go gopher de Renée French,',
    changelog: 'Versões',
    license: 'Licença MIT',
    security: 'Segurança',
  },
  notFound: { title: 'Página não encontrada', back: 'Voltar para a documentação' },
  family: {
    more: 'Mais da versatile.sh',
    items: [
      { id: 'vxtest', name: 'vxtest', what: 'Roda go test só nos pacotes que uma mudança pode afetar', href: '/docs/guide/test-runner', preview: true },
      { id: 'vtc', name: 'vtc', what: 'Orquestrador de testes', href: 'https://github.com/versatile-sh/vtc', preview: true },
      { id: 'shinsoku', name: 'shinsoku', what: 'Executor de tarefas', href: 'https://github.com/versatile-sh/shinsoku', preview: true },
      { id: 'versatile', name: 'versatile.sh', what: 'O time e tudo o que ele constrói', href: 'https://versatile.sh', preview: false },
    ],
  },
  resources: {
    title: 'Recursos',
    description: 'A prova por trás de cada número, os guias para o seu editor e o seu CI, o changelog, os logos e a comunidade do vxc.',
    lines: ['Tudo em volta das ferramentas.', 'Num só lugar.'],
    lead: 'A prova por trás de cada número, os guias de configuração do seu editor e do seu CI, as versões, a arte e onde falar com a gente.',
    groups: [
      {
        title: 'Benchmarks',
        items: [
          { name: 'Metodologia dos benchmarks', what: 'Como cada execução é montada, medida e comparada.', href: '/docs/learn/benchmark-methodology' },
          { name: 'A execução de 100 repositórios', what: 'O que a execução de aceitação sobre repositórios públicos cobre.', href: '/docs/learn/benchmark-methodology#the-100-repository-run-what-it-covers' },
          { name: 'Grade de benchmarks', what: 'Cada comparação registrada numa só tabela.', href: '/docs/guide/benchmark-grid' },
          { name: 'Benchmarks do vxlint', what: 'O linter contra o golangci-lint, com os seus registros.', href: '/docs/guide/linter/benchmarks' },
        ],
      },
      {
        title: 'Editores, CI e agentes',
        items: [
          { name: 'vxlint no seu editor', what: 'Diagnósticos e correções enquanto você digita.', href: '/docs/guide/linter/editors' },
          { name: 'vxlint no CI', what: 'Rode o linter no seu pipeline e leia os códigos de saída.', href: '/docs/guide/linter/ci' },
          { name: 'vxfmt no seu editor', what: 'Formate ao salvar, com a mesma saída das ferramentas que você usa.', href: '/docs/guide/formatter/editors' },
          { name: 'vxfmt no CI', what: 'Confira a formatação de cada pull request.', href: '/docs/guide/formatter/ci' },
          { name: 'Agentes de código', what: 'Deixe um agente rodar o linter e ler os achados.', href: '/docs/guide/linter/coding-agents' },
          { name: 'Migrar do golangci-lint', what: 'Leve a sua configuração, passo a passo.', href: '/docs/guide/linter/migrate-from-golangci-lint' },
        ],
      },
      {
        title: 'Versões',
        items: [
          { name: 'Changelog', what: 'O que mudou em cada versão.', href: '/docs/guide/releases' },
          { name: 'Versionamento', what: 'O que é uma mudança incompatível e como fixar uma versão.', href: '/docs/guide/linter/versioning' },
        ],
      },
      {
        title: 'Logos e mascote',
        items: [{ name: 'Arte do logo e do mascote', what: 'O wordmark, os banners e o ornitorrinco, como estão no repositório.', href: `${repoUrl}/tree/main/docs/assets` }],
      },
      {
        title: 'Comunidade',
        items: [
          { name: 'GitHub', what: 'O código, as issues e as versões.', href: repoUrl },
          { name: 'Discord', what: 'Tire uma dúvida ou compartilhe um resultado.', href: org.discord },
          { name: 'X', what: 'Novidades da versatile.sh.', href: org.x },
          { name: 'Bluesky', what: 'Novidades da versatile.sh.', href: org.bluesky },
          { name: 'Relatos de segurança', what: 'Como relatar uma vulnerabilidade em privado.', href: '/docs/contribute/security' },
        ],
      },
    ],
    repositories: { title: 'Repositórios dos benchmarks', what: 'Os projetos Go públicos em que toda execução é medida. Cada link abre o projeto no GitHub.' },
    external: 'abre em nova aba',
  },
  sponsor: {
    title: 'Patrocine o vxc',
    description: 'O vxc é feito em aberto e continua MIT. O patrocínio paga a manutenção e o hardware dos benchmarks.',
    lines: ['Mantenha o vxc rápido.', 'Mantenha aberto.'],
    mark: 'aberto',
    lead: 'O vxc é feito em aberto e continua MIT. Se o seu time roda Go no CI e quer lint, formatação e testes mais rápidos, patrocinar paga a manutenção e o hardware dos benchmarks, e coloca o seu logo aqui.',
    why: [
      { title: 'Por que patrocinar', text: 'O seu pipeline roda um linter e um formatador em cada pull request. Um patrocinador mantém os dois cuidados e medidos, e abertos sob a licença MIT.' },
      { title: 'O que o patrocínio paga', text: 'A manutenção das ferramentas e o hardware em que os benchmarks rodam, para que cada número deste site continue sendo uma execução registrada.' },
      { title: 'Como patrocinar hoje', text: 'Patrocine o vxc no Ko-fi, uma vez ou todo mês. Para um logo nesta página ou algo que o seu time precise, abra uma issue com o título "Sponsor" no GitHub.' },
    ],
    ask: 'Patrocinar no Ko-fi',
    wall: 'Patrocinadores',
    empty: 'O vxc ainda não tem patrocinadores.',
    slot: 'seu logo aqui',
  },
  playground: {
    title: 'Playground',
    description: 'Cole código Go e rode o vxfmt e as regras de sintaxe do vxlint no navegador. Nada é enviado: as duas ferramentas rodam como WebAssembly na sua máquina.',
    lines: ['Experimente o vxfmt e o vxlint', 'aqui mesmo.'],
    lead: 'Cole código Go. O vxfmt mostra o diff que aplicaria e o vxlint lista os achados com linha e coluna. As duas rodam como WebAssembly nesta aba, então o código nunca sai da página.',
    mode: 'Ferramenta',
    examples: 'Exemplos',
    exampleNames: { format: 'Imports e espaçamento', fumpt: 'Linhas em branco e var', lint: 'Init e comentários', hot: 'Regras de caminho quente' },
    editor: 'Código Go',
    loading: 'Carregando a versão em WebAssembly',
    failed: 'A versão em WebAssembly não carregou.',
    retry: 'Tentar de novo',
    formatted: 'Já está formatado. O vxfmt não muda nada.',
    changed: (n) => `${n} ${n === 1 ? 'linha alterada' : 'linhas alteradas'}`,
    views: 'Visão do resultado',
    diff: 'Diff',
    output: 'Saída',
    apply: 'Aplicar no editor',
    copy: 'Copiar',
    copied: 'Copiado',
    share: 'Copiar link',
    shared: 'Link copiado',
    options: {
      simplify: { name: 'gofmt -s', hint: 'Simplifica literais compostos, fatias e ranges' },
      fumpt: { name: 'gofumpt', hint: 'O estilo mais estrito do gofumpt' },
      imports: { name: 'goimports', hint: 'Agrupa e ordena os imports; aqui não adiciona nem remove nenhum' },
    },
    optionsLabel: 'Passos',
    findings: (n) => `${n} ${n === 1 ? 'achado' : 'achados'}`,
    none: 'Nenhum achado das regras ligadas.',
    syntaxError: 'Erro de sintaxe',
    rulesTitle: 'Regras',
    rulesLead: 'O playground roda as regras de sintaxe do vxlint: elas leem um arquivo e não precisam de pacotes. As regras que leem um módulo, um layout ou um arquivo de configuração, e todas as regras tipadas, rodam só no comando.',
    rulesOnly: 'Rodam só no comando: layout, deny-import, import-policy, file-header, adr-ref, nolint-unused e as regras tipadas.',
    optIn: 'desligada por padrão',
    categories: { correctness: 'Correção', suspicious: 'Suspeitas', style: 'Estilo', perf: 'Desempenho', restriction: 'Restrição', pedantic: 'Pedantes' },
    unchanged: (n) => `${n} ${n === 1 ? 'linha igual' : 'linhas iguais'}`,
    private: 'Roda no seu navegador. Nada é enviado a um servidor.',
    size: 'Versão em WebAssembly, baixada uma vez ao abrir esta página.',
  },
  preview: 'As flags, a configuração e a saída podem mudar entre versões, e ele não tem benchmark publicado.',
};

/** The strings of a language without the hidden tools (src/visibility.ts): the menu keeps a tool in preview, and questions about a hidden tool are left out. */
function shown(strings: Strings): Strings {
  return {
    ...strings,
    tools: strings.tools.filter((tool) => isToolListed(tool.id)),
    faq: { ...strings.faq, items: strings.faq.items.filter((item) => !item.tool || isToolShown(item.tool)) },
  };
}

export const ui: Record<Lang, Strings> = { en: shown(en), 'pt-br': shown(ptBr) };

export function pick<T>(table: Record<Lang, T>, lang: Lang): T {
  return table[lang];
}
