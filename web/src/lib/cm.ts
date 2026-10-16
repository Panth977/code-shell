// CodeMirror setup: one theme driven by CSS variables (so switching themes needs
// no editor reconfiguration) and syntax modes loaded lazily per file type.
import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap } from '@codemirror/autocomplete';
import { defaultKeymap, history, historyKeymap, indentWithTab, toggleComment } from '@codemirror/commands';
import {
  bracketMatching,
  foldGutter,
  foldKeymap,
  HighlightStyle,
  indentOnInput,
  indentUnit,
  StreamLanguage,
  syntaxHighlighting,
  type LanguageSupport,
  type StreamParser,
} from '@codemirror/language';
import { highlightSelectionMatches, searchKeymap } from '@codemirror/search';
import { Compartment, EditorState, type Extension } from '@codemirror/state';
import {
  crosshairCursor,
  drawSelection,
  dropCursor,
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  highlightSpecialChars,
  keymap,
  lineNumbers,
  rectangularSelection,
} from '@codemirror/view';
import { tags as t } from '@lezer/highlight';

export const editorTheme = EditorView.theme({
  '&': { height: '100%', backgroundColor: 'var(--bg)', color: 'var(--fg)', fontSize: 'var(--editor-font-size, 13px)' },
  '.cm-scroller': { fontFamily: 'var(--mono)', lineHeight: '1.55' },
  '.cm-content': { caretColor: 'var(--ed-cursor)' },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--ed-cursor)', borderLeftWidth: '2px' },
  '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'var(--ed-sel) !important',
  },
  '.cm-activeLine': { backgroundColor: 'var(--ed-line)' },
  '.cm-selectionMatch': { backgroundColor: 'var(--ed-match)' },
  '.cm-searchMatch': { backgroundColor: 'var(--ed-match)', outline: '1px solid var(--warn)' },
  '.cm-searchMatch.cm-searchMatch-selected': { backgroundColor: 'var(--ed-sel)' },
  '&.cm-focused .cm-matchingBracket': { backgroundColor: 'var(--ed-match)', outline: '1px solid var(--muted)' },
  '.cm-gutters': { backgroundColor: 'var(--bg)', color: 'var(--ed-gutter)', border: 'none' },
  '.cm-activeLineGutter': { backgroundColor: 'transparent', color: 'var(--fg)' },
  '.cm-foldPlaceholder': { backgroundColor: 'var(--hover)', border: 'none', color: 'var(--muted)' },
  '.cm-tooltip': { backgroundColor: 'var(--side)', border: '1px solid var(--border)', color: 'var(--fg)' },
  '.cm-tooltip-autocomplete > ul > li[aria-selected]': { backgroundColor: 'var(--select)', color: 'var(--fg)' },
  '.cm-panels': { backgroundColor: 'var(--side)', color: 'var(--fg)' },
  '.cm-panels.cm-panels-top': { borderBottom: '1px solid var(--border)' },
  '.cm-panels.cm-panels-bottom': { borderTop: '1px solid var(--border)' },
  '.cm-panel input, .cm-panel button': { fontSize: '12px' },
  '.cm-textfield': { backgroundColor: 'var(--bg)', color: 'var(--fg)', border: '1px solid var(--border)', borderRadius: '3px' },
  '.cm-button': { backgroundImage: 'none', backgroundColor: 'var(--hover)', color: 'var(--fg)', border: '1px solid var(--border)', borderRadius: '3px' },
});

const highlight = HighlightStyle.define([
  { tag: [t.keyword, t.modifier, t.controlKeyword, t.operatorKeyword, t.definitionKeyword, t.moduleKeyword], color: 'var(--syn-keyword)' },
  { tag: [t.string, t.special(t.string), t.regexp, t.character], color: 'var(--syn-string)' },
  { tag: [t.number, t.integer, t.float], color: 'var(--syn-number)' },
  { tag: [t.bool, t.null, t.atom, t.self, t.constant(t.variableName), t.standard(t.variableName)], color: 'var(--syn-constant)' },
  { tag: [t.comment, t.lineComment, t.blockComment, t.docComment, t.meta], color: 'var(--syn-comment)', fontStyle: 'italic' },
  { tag: [t.function(t.variableName), t.function(t.propertyName), t.macroName], color: 'var(--syn-fn)' },
  { tag: [t.typeName, t.className, t.namespace, t.definition(t.typeName)], color: 'var(--syn-type)' },
  { tag: [t.variableName, t.definition(t.variableName)], color: 'var(--syn-variable)' },
  { tag: [t.propertyName, t.definition(t.propertyName)], color: 'var(--syn-prop)' },
  { tag: [t.operator, t.punctuation, t.bracket, t.separator], color: 'var(--syn-op)' },
  { tag: [t.tagName], color: 'var(--syn-tag)' },
  { tag: [t.attributeName, t.labelName], color: 'var(--syn-attr)' },
  { tag: [t.heading], color: 'var(--syn-heading)', fontWeight: 'bold' },
  { tag: [t.link, t.url], color: 'var(--syn-link)', textDecoration: 'underline' },
  { tag: t.emphasis, fontStyle: 'italic' },
  { tag: t.strong, fontWeight: 'bold' },
  { tag: t.strikethrough, textDecoration: 'line-through' },
  { tag: t.invalid, color: 'var(--syn-invalid)' },
]);

/** Extensions every editor gets; `extra` comes first so caller keys win. */
export function baseExtensions(extra: Extension[]): Extension[] {
  return [
    ...extra,
    lineNumbers(),
    highlightActiveLineGutter(),
    highlightSpecialChars(),
    history(),
    foldGutter(),
    drawSelection(),
    dropCursor(),
    EditorState.allowMultipleSelections.of(true),
    indentOnInput(),
    syntaxHighlighting(highlight),
    bracketMatching(),
    closeBrackets(),
    autocompletion({ activateOnTyping: true }), // word completion from the language, no LSP
    rectangularSelection(),
    crosshairCursor(),
    highlightActiveLine(),
    highlightSelectionMatches(),
    indentUnit.of('  '),
    keymap.of([
      ...closeBracketsKeymap,
      ...defaultKeymap,
      ...searchKeymap,
      ...historyKeymap,
      ...foldKeymap,
      ...completionKeymap,
      { key: 'Mod-/', run: toggleComment },
      indentWithTab,
    ]),
    editorTheme,
  ];
}

export const languageCompartment = () => new Compartment();

const legacy = async (pick: (m: typeof import('@codemirror/legacy-modes/mode/shell')) => StreamParser<unknown>) =>
  StreamLanguage.define(pick(await import('@codemirror/legacy-modes/mode/shell')));

type Loader = () => Promise<LanguageSupport | Extension>;

const byExt: Record<string, Loader> = {
  js: async () => (await import('@codemirror/lang-javascript')).javascript(),
  mjs: async () => (await import('@codemirror/lang-javascript')).javascript(),
  cjs: async () => (await import('@codemirror/lang-javascript')).javascript(),
  jsx: async () => (await import('@codemirror/lang-javascript')).javascript({ jsx: true }),
  ts: async () => (await import('@codemirror/lang-javascript')).javascript({ typescript: true }),
  mts: async () => (await import('@codemirror/lang-javascript')).javascript({ typescript: true }),
  tsx: async () => (await import('@codemirror/lang-javascript')).javascript({ typescript: true, jsx: true }),
  json: async () => (await import('@codemirror/lang-json')).json(),
  py: async () => (await import('@codemirror/lang-python')).python(),
  go: async () => (await import('@codemirror/lang-go')).go(),
  html: async () => (await import('@codemirror/lang-html')).html(),
  htm: async () => (await import('@codemirror/lang-html')).html(),
  svelte: async () => (await import('@codemirror/lang-html')).html(),
  vue: async () => (await import('@codemirror/lang-html')).html(),
  css: async () => (await import('@codemirror/lang-css')).css(),
  scss: async () => (await import('@codemirror/lang-css')).css(),
  md: async () => (await import('@codemirror/lang-markdown')).markdown(),
  markdown: async () => (await import('@codemirror/lang-markdown')).markdown(),
  yml: async () => (await import('@codemirror/lang-yaml')).yaml(),
  yaml: async () => (await import('@codemirror/lang-yaml')).yaml(),
  sql: async () => (await import('@codemirror/lang-sql')).sql(),
  xml: async () => (await import('@codemirror/lang-xml')).xml(),
  svg: async () => (await import('@codemirror/lang-xml')).xml(),
  rs: async () => (await import('@codemirror/lang-rust')).rust(),
  java: async () => (await import('@codemirror/lang-java')).java(),
  c: async () => (await import('@codemirror/lang-cpp')).cpp(),
  h: async () => (await import('@codemirror/lang-cpp')).cpp(),
  cpp: async () => (await import('@codemirror/lang-cpp')).cpp(),
  hpp: async () => (await import('@codemirror/lang-cpp')).cpp(),
  php: async () => (await import('@codemirror/lang-php')).php(),
  sh: () => legacy((m) => m.shell),
  bash: () => legacy((m) => m.shell),
  zsh: () => legacy((m) => m.shell),
  env: () => legacy((m) => m.shell),
  toml: async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/toml')).toml),
  ini: async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/properties')).properties),
  conf: async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/properties')).properties),
  properties: async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/properties')).properties),
  lua: async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/lua')).lua),
  rb: async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/ruby')).ruby),
};

const byName: Record<string, Loader> = {
  dockerfile: async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/dockerfile')).dockerFile),
  makefile: () => legacy((m) => m.shell),
  '.bashrc': () => legacy((m) => m.shell),
  '.profile': () => legacy((m) => m.shell),
  '.env': () => legacy((m) => m.shell),
  'nginx.conf': async () => StreamLanguage.define((await import('@codemirror/legacy-modes/mode/nginx')).nginx),
};

export function languageName(path: string): string {
  const name = path.split('/').pop()!.toLowerCase();
  if (byName[name]) return name === 'dockerfile' ? 'Dockerfile' : name === 'makefile' ? 'Makefile' : 'Shell';
  const ext = name.includes('.') ? name.split('.').pop()! : '';
  const labels: Record<string, string> = {
    js: 'JavaScript', mjs: 'JavaScript', cjs: 'JavaScript', jsx: 'JavaScript JSX', ts: 'TypeScript', mts: 'TypeScript', tsx: 'TypeScript JSX',
    json: 'JSON', py: 'Python', go: 'Go', html: 'HTML', htm: 'HTML', svelte: 'Svelte', vue: 'Vue', css: 'CSS', scss: 'SCSS',
    md: 'Markdown', markdown: 'Markdown', yml: 'YAML', yaml: 'YAML', sql: 'SQL', xml: 'XML', svg: 'SVG', rs: 'Rust', java: 'Java',
    c: 'C', h: 'C', cpp: 'C++', hpp: 'C++', php: 'PHP', sh: 'Shell', bash: 'Shell', zsh: 'Shell', env: 'Env', toml: 'TOML',
    ini: 'INI', conf: 'Config', properties: 'Properties', lua: 'Lua', rb: 'Ruby',
  };
  return labels[ext] ?? 'Plain Text';
}

export async function loadLanguage(path: string): Promise<Extension> {
  const name = path.split('/').pop()!.toLowerCase();
  const ext = name.includes('.') ? name.split('.').pop()! : '';
  const loader = byName[name] ?? byExt[ext];
  if (!loader) return [];
  try {
    return await loader();
  } catch {
    return [];
  }
}
