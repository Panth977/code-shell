// Themes are plain data: CSS variables for the UI and editor, plus an xterm palette.

export interface Theme {
  id: string;
  label: string;
  dark: boolean;
  ui: {
    bg: string; // editor
    side: string; // sidebar, panel
    bar: string; // top bar, tab strip
    tab: string; // inactive tab
    hover: string;
    select: string; // list selection
    fg: string;
    muted: string;
    border: string;
    accent: string;
    accentFg: string;
    danger: string;
    ok: string;
    warn: string;
    status: string; // status bar
    statusFg: string;
  };
  editor: { sel: string; line: string; gutter: string; cursor: string; match: string };
  syn: {
    keyword: string;
    string: string;
    number: string;
    comment: string;
    fn: string;
    type: string;
    variable: string;
    prop: string;
    op: string;
    tag: string;
    attr: string;
    constant: string;
    heading: string;
    link: string;
    invalid: string;
  };
  // xterm: black red green yellow blue magenta cyan white, then bright variants
  ansi: [string, string, string, string, string, string, string, string, string, string, string, string, string, string, string, string];
}

export const themes: Theme[] = [
  {
    id: 'dark',
    label: 'Dark+',
    dark: true,
    ui: { bg: '#1e1e1e', side: '#181818', bar: '#1f1f1f', tab: '#181818', hover: '#2a2d2e', select: '#04395e', fg: '#cccccc', muted: '#8b8b8b', border: '#2b2b2b', accent: '#0078d4', accentFg: '#ffffff', danger: '#f14c4c', ok: '#89d185', warn: '#cca700', status: '#181818', statusFg: '#cccccc' },
    editor: { sel: '#264f78', line: '#ffffff0a', gutter: '#6e7681', cursor: '#aeafad', match: '#623315' },
    syn: { keyword: '#569cd6', string: '#ce9178', number: '#b5cea8', comment: '#6a9955', fn: '#dcdcaa', type: '#4ec9b0', variable: '#9cdcfe', prop: '#9cdcfe', op: '#d4d4d4', tag: '#569cd6', attr: '#9cdcfe', constant: '#4fc1ff', heading: '#569cd6', link: '#3794ff', invalid: '#f44747' },
    ansi: ['#000000', '#cd3131', '#0dbc79', '#e5e510', '#2472c8', '#bc3fbc', '#11a8cd', '#e5e5e5', '#666666', '#f14c4c', '#23d18b', '#f5f543', '#3b8eea', '#d670d6', '#29b8db', '#ffffff'],
  },
  {
    id: 'light',
    label: 'Light+',
    dark: false,
    ui: { bg: '#ffffff', side: '#f8f8f8', bar: '#f8f8f8', tab: '#f8f8f8', hover: '#e8e8e8', select: '#cce5ff', fg: '#3b3b3b', muted: '#767676', border: '#e5e5e5', accent: '#005fb8', accentFg: '#ffffff', danger: '#c72e0f', ok: '#388a34', warn: '#895503', status: '#f8f8f8', statusFg: '#3b3b3b' },
    editor: { sel: '#add6ff', line: '#0000000a', gutter: '#6e7681', cursor: '#000000', match: '#f8c9ab' },
    syn: { keyword: '#0000ff', string: '#a31515', number: '#098658', comment: '#008000', fn: '#795e26', type: '#267f99', variable: '#001080', prop: '#001080', op: '#000000', tag: '#800000', attr: '#e50000', constant: '#0070c1', heading: '#800000', link: '#0451a5', invalid: '#cd3131' },
    ansi: ['#000000', '#cd3131', '#107c10', '#949800', '#0451a5', '#bc05bc', '#0598bc', '#555555', '#666666', '#cd3131', '#14ce14', '#b5ba00', '#0451a5', '#bc05bc', '#0598bc', '#a5a5a5'],
  },
  {
    id: 'one-dark',
    label: 'One Dark',
    dark: true,
    ui: { bg: '#282c34', side: '#21252b', bar: '#21252b', tab: '#21252b', hover: '#2c313a', select: '#2c313a', fg: '#abb2bf', muted: '#7f848e', border: '#181a1f', accent: '#4d78cc', accentFg: '#ffffff', danger: '#e06c75', ok: '#98c379', warn: '#e5c07b', status: '#21252b', statusFg: '#9da5b4' },
    editor: { sel: '#3e4451', line: '#2c313c', gutter: '#495162', cursor: '#528bff', match: '#42557b' },
    syn: { keyword: '#c678dd', string: '#98c379', number: '#d19a66', comment: '#7f848e', fn: '#61afef', type: '#e5c07b', variable: '#e06c75', prop: '#e06c75', op: '#56b6c2', tag: '#e06c75', attr: '#d19a66', constant: '#d19a66', heading: '#e06c75', link: '#61afef', invalid: '#ffffff' },
    ansi: ['#3f4451', '#e05561', '#8cc265', '#d18f52', '#4aa5f0', '#c162de', '#42b3c2', '#d7dae0', '#4f5666', '#ff616e', '#a5e075', '#f0a45d', '#4dc4ff', '#de73ff', '#4cd1e0', '#e6e6e6'],
  },
  {
    id: 'dracula',
    label: 'Dracula',
    dark: true,
    ui: { bg: '#282a36', side: '#21222c', bar: '#191a21', tab: '#21222c', hover: '#44475a75', select: '#44475a', fg: '#f8f8f2', muted: '#6272a4', border: '#191a21', accent: '#bd93f9', accentFg: '#282a36', danger: '#ff5555', ok: '#50fa7b', warn: '#f1fa8c', status: '#191a21', statusFg: '#f8f8f2' },
    editor: { sel: '#44475a', line: '#44475a55', gutter: '#6272a4', cursor: '#f8f8f0', match: '#ffb86c55' },
    syn: { keyword: '#ff79c6', string: '#f1fa8c', number: '#bd93f9', comment: '#6272a4', fn: '#50fa7b', type: '#8be9fd', variable: '#f8f8f2', prop: '#66d9ef', op: '#ff79c6', tag: '#ff79c6', attr: '#50fa7b', constant: '#bd93f9', heading: '#bd93f9', link: '#8be9fd', invalid: '#ff5555' },
    ansi: ['#21222c', '#ff5555', '#50fa7b', '#f1fa8c', '#bd93f9', '#ff79c6', '#8be9fd', '#f8f8f2', '#6272a4', '#ff6e6e', '#69ff94', '#ffffa5', '#d6acff', '#ff92df', '#a4ffff', '#ffffff'],
  },
  {
    id: 'nord',
    label: 'Nord',
    dark: true,
    ui: { bg: '#2e3440', side: '#2e3440', bar: '#2e3440', tab: '#2e3440', hover: '#3b4252', select: '#434c5e', fg: '#d8dee9', muted: '#7b88a1', border: '#3b4252', accent: '#88c0d0', accentFg: '#2e3440', danger: '#bf616a', ok: '#a3be8c', warn: '#ebcb8b', status: '#3b4252', statusFg: '#d8dee9' },
    editor: { sel: '#434c5ecc', line: '#3b4252', gutter: '#4c566a', cursor: '#d8dee9', match: '#88c0d066' },
    syn: { keyword: '#81a1c1', string: '#a3be8c', number: '#b48ead', comment: '#616e88', fn: '#88c0d0', type: '#8fbcbb', variable: '#d8dee9', prop: '#d8dee9', op: '#81a1c1', tag: '#81a1c1', attr: '#8fbcbb', constant: '#81a1c1', heading: '#88c0d0', link: '#88c0d0', invalid: '#bf616a' },
    ansi: ['#3b4252', '#bf616a', '#a3be8c', '#ebcb8b', '#81a1c1', '#b48ead', '#88c0d0', '#e5e9f0', '#4c566a', '#bf616a', '#a3be8c', '#ebcb8b', '#81a1c1', '#b48ead', '#8fbcbb', '#eceff4'],
  },
  {
    id: 'solarized-light',
    label: 'Solarized Light',
    dark: false,
    ui: { bg: '#fdf6e3', side: '#eee8d5', bar: '#eee8d5', tab: '#eee8d5', hover: '#e4ddc8', select: '#dfca88', fg: '#586e75', muted: '#93a1a1', border: '#ddd6c1', accent: '#268bd2', accentFg: '#ffffff', danger: '#dc322f', ok: '#859900', warn: '#b58900', status: '#eee8d5', statusFg: '#586e75' },
    editor: { sel: '#eee8d5', line: '#eee8d580', gutter: '#93a1a1', cursor: '#657b83', match: '#e9dfaf' },
    syn: { keyword: '#859900', string: '#2aa198', number: '#d33682', comment: '#93a1a1', fn: '#268bd2', type: '#b58900', variable: '#268bd2', prop: '#268bd2', op: '#657b83', tag: '#268bd2', attr: '#93a1a1', constant: '#cb4b16', heading: '#268bd2', link: '#2aa198', invalid: '#dc322f' },
    ansi: ['#073642', '#dc322f', '#859900', '#b58900', '#268bd2', '#d33682', '#2aa198', '#eee8d5', '#002b36', '#cb4b16', '#586e75', '#657b83', '#839496', '#6c71c4', '#93a1a1', '#fdf6e3'],
  },
];

const KEY = 'codeshell.theme';

export function initialTheme(): Theme {
  let id: string | null = null;
  try {
    id = localStorage.getItem(KEY);
  } catch {
    /* storage blocked */
  }
  const found = themes.find((t) => t.id === id);
  if (found) return found;
  return matchMedia('(prefers-color-scheme: light)').matches ? themes[1] : themes[0];
}

export function applyTheme(t: Theme) {
  const s = document.documentElement.style;
  const set = (group: string, obj: Record<string, string>) => {
    for (const [k, v] of Object.entries(obj)) s.setProperty(`--${group}${k.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase())}`, v);
  };
  set('', t.ui);
  set('ed-', t.editor);
  set('syn-', t.syn);
  // git colours (VS Code's): explorer names and the editor's change gutter
  const g = t.dark
    ? { modified: '#e2c08d', added: '#73c991', untracked: '#73c991', deleted: '#e5534b', conflict: '#e4676b', renamed: '#73c991', ignored: '#8c8c8c', gutterModified: '#1b81a8', gutterAdded: '#487e02', gutterDeleted: '#f14c4c', insBg: '#9bb95533', delBg: '#ff000033' }
    : { modified: '#895503', added: '#587c0c', untracked: '#007100', deleted: '#ad0707', conflict: '#ad0707', renamed: '#007100', ignored: '#8e8e90', gutterModified: '#2090d3', gutterAdded: '#48985d', gutterDeleted: '#e51400', insBg: '#9ccc2c40', delBg: '#ff000033' };
  set('git-', { ...g, added: g.gutterAdded, modified: g.gutterModified, deleted: g.gutterDeleted });
  set('git-fg-', { modified: g.modified, added: g.added, untracked: g.untracked, deleted: g.deleted, conflict: g.conflict, renamed: g.renamed, ignored: g.ignored });
  s.colorScheme = t.dark ? 'dark' : 'light';
  try {
    localStorage.setItem(KEY, t.id);
  } catch {
    /* storage blocked */
  }
}

export function xtermTheme(t: Theme) {
  const a = t.ansi;
  return {
    background: t.ui.side,
    foreground: t.ui.fg,
    cursor: t.editor.cursor,
    cursorAccent: t.ui.side,
    selectionBackground: t.editor.sel,
    black: a[0], red: a[1], green: a[2], yellow: a[3], blue: a[4], magenta: a[5], cyan: a[6], white: a[7],
    brightBlack: a[8], brightRed: a[9], brightGreen: a[10], brightYellow: a[11], brightBlue: a[12], brightMagenta: a[13], brightCyan: a[14], brightWhite: a[15],
  };
}
