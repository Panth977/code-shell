// Terminal <-> browser plumbing that TUIs such as Claude Code rely on:
// OSC 52 clipboard writes, pasted/dropped files and absolute paths.
import type { Terminal } from '@xterm/xterm';
import { api } from './api';
import { toast } from './dialog.svelte';

// --- clipboard ---------------------------------------------------------------

let pending: string | null = null;

function execCopy(text: string): boolean {
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.setAttribute('readonly', '');
  ta.style.cssText = 'position:fixed;top:-1000px;opacity:0';
  const active = document.activeElement as HTMLElement | null;
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try {
    ok = document.execCommand('copy');
  } catch {
    ok = false;
  }
  ta.remove();
  active?.focus?.({ preventScroll: true });
  return ok;
}

// A copy that was blocked (no focus, plain-http origin without the async
// clipboard API) is retried on the next click or key press, which counts as a
// user gesture for execCommand('copy').
function flushPending() {
  if (pending === null) return;
  const text = pending;
  pending = null;
  if (execCopy(text)) toast('Copied to clipboard');
}
window.addEventListener('pointerdown', flushPending, true);
window.addEventListener('keydown', flushPending, true);

/** Write text to the browser (system) clipboard. */
export async function writeClipboard(text: string) {
  try {
    if (!navigator.clipboard?.writeText) throw new Error('no async clipboard');
    await navigator.clipboard.writeText(text);
    pending = null;
    return;
  } catch {
    if (execCopy(text)) return;
  }
  pending = text;
  toast('Copy is waiting: click or press a key to put it on the clipboard');
}

const MAX_OSC52 = 8 << 20;

/**
 * OSC 52 (`ESC ] 52 ; c ; <base64> BEL`) is how terminal apps copy: Claude
 * Code, tmux, neovim and others send it when you select or /copy. Write it to
 * the browser clipboard. Clipboard reads (`?`) are refused on purpose.
 */
export function attachClipboard(term: Terminal) {
  term.parser.registerOscHandler(52, (data) => {
    const i = data.indexOf(';');
    const b64 = i >= 0 ? data.slice(i + 1) : data;
    if (!b64 || b64 === '?' || b64.length > MAX_OSC52) return true;
    try {
      const bin = atob(b64.replace(/\s+/g, ''));
      const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
      void writeClipboard(new TextDecoder().decode(bytes));
    } catch {
      /* not base64 */
    }
    return true;
  });
}

// --- files -------------------------------------------------------------------

/**
 * Files on a paste: screenshots and images, or files copied in the OS file
 * manager. Ignored when the clipboard also has real text (e.g. a web page
 * selection with images), so text pastes stay text pastes.
 */
export function pastedFiles(dt: DataTransfer | null): File[] {
  if (!dt) return [];
  const files: File[] = [...(dt.files ?? [])];
  if (!files.length) {
    for (const it of dt.items ?? []) {
      if (it.kind !== 'file') continue;
      const f = it.getAsFile();
      if (f) files.push(f);
    }
  }
  if (!files.length) return [];
  const text = dt.getData('text/plain').trim();
  if (text) {
    // Finder/Explorer put the file names on the clipboard as text too
    const names = new Set(files.map((f) => f.name));
    const lines = text.split(/\r?\n/).map((l) => l.trim().split(/[\\/]/).pop() ?? '');
    if (!lines.every((l) => names.has(l))) return [];
  }
  return files.map((f) => (f.name && f.name !== 'image.png' ? f : new File([f], `pasted-${stamp()}.${ext(f.type)}`, { type: f.type })));
}

function stamp() {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`;
}

function ext(mime: string) {
  const sub = mime.split('/')[1]?.replace(/\+.*$/, '') ?? 'bin';
  return sub === 'jpeg' ? 'jpg' : sub || 'bin';
}

/** POSIX shell quoting, only when needed. */
export function shellQuote(p: string) {
  return /^[\w@%+=:,./-]+$/.test(p) ? p : `'${p.replace(/'/g, `'\\''`)}'`;
}

let codeDir: Promise<string> | null = null;

/** Absolute paths for code-dir-relative paths (tree items). */
export async function dropPaths(rel: string[]): Promise<string[]> {
  codeDir ??= api
    .termInfo()
    .then((i) => i.codeDir)
    .catch((e) => {
      codeDir = null;
      throw e;
    });
  const root = (await codeDir).replace(/\/+$/, '');
  return rel.map((r) => `${root}/${r.replace(/^\/+/, '')}`);
}
