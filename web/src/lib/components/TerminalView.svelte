<script lang="ts">
  import { FitAddon } from '@xterm/addon-fit';
  import { WebLinksAddon } from '@xterm/addon-web-links';
  import { Terminal } from '@xterm/xterm';
  import '@xterm/xterm/css/xterm.css';
  import { onDestroy, onMount } from 'svelte';
  import { api } from '../api';
  import { attachClipboard, dropPaths, pastedFiles, shellQuote, writeClipboard } from '../termio';
  import { errorText, toast } from '../dialog.svelte';
  import { terms } from '../terminals.svelte';
  import { xtermTheme, type Theme } from '../themes';
  import { isMac } from '../workspace.svelte';

  let { id, visible, theme, isAppShortcut }: { id: string; visible: boolean; theme: Theme; isAppShortcut: (e: KeyboardEvent) => boolean } = $props();

  let host = $state<HTMLDivElement>();
  let status = $state<'connecting' | 'open' | 'closed'>('connecting');
  let term: Terminal;
  let fit: FitAddon;
  let sock: WebSocket | null = null;
  let disposed = false;
  let exited = $state(false);
  let retry = 500;
  let ro: ResizeObserver;
  const enc = new TextEncoder();

  function send(data: string | Uint8Array) {
    if (sock?.readyState !== WebSocket.OPEN) return;
    sock.send(typeof data === 'string' ? enc.encode(data) : data);
  }

  function sendSize() {
    if (sock?.readyState === WebSocket.OPEN) sock.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }));
  }

  function connect() {
    if (disposed || exited) return;
    status = 'connecting';
    const s = new WebSocket(api.termSocketUrl(id));
    s.binaryType = 'arraybuffer';
    let first = true;
    s.onopen = () => {
      status = 'open';
      retry = 500;
      sendSize();
    };
    s.onmessage = (ev) => {
      if (typeof ev.data === 'string') {
        const msg = JSON.parse(ev.data) as { type: string; code?: number };
        if (msg.type === 'exit') {
          exited = true;
          terms.removed(id);
        } else if (msg.type === 'state') {
          void terms.refresh();
        }
        return;
      }
      if (first) {
        // the first frame is the server's scrollback: start from a clean screen
        term.reset();
        first = false;
      }
      term.write(new Uint8Array(ev.data as ArrayBuffer));
    };
    s.onclose = () => {
      if (sock === s) sock = null;
      status = 'closed';
      if (disposed || exited) return;
      // the session may be gone (server restarted); stop retrying if so
      setTimeout(async () => {
        await terms.refresh();
        if (!terms.list.some((t) => t.id === id)) return terms.removed(id);
        connect();
      }, retry);
      retry = Math.min(retry * 2, 8000);
    };
    sock = s;
  }

  onMount(() => {
    term = new Terminal({
      fontFamily: getComputedStyle(document.documentElement).getPropertyValue('--mono') || 'monospace',
      fontSize: 13,
      lineHeight: 1.15,
      cursorBlink: true,
      scrollback: 10000,
      allowProposedApi: true,
      macOptionIsMeta: true,
      theme: xtermTheme(theme),
    });
    fit = new FitAddon();
    term.loadAddon(fit);
    term.loadAddon(new WebLinksAddon());
    term.open(host!);
    term.attachCustomKeyEventHandler((e) => {
      if (e.type !== 'keydown') return true;
      if (isAppShortcut(e)) return false; // let the app handle it
      // Shift+Enter: newline in TUIs (Claude Code, etc.) instead of submit. ESC CR is
      // what Option+Enter sends, which those apps read as "insert newline".
      if (e.key === 'Enter' && e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey) {
        e.preventDefault();
        send('\x1b\r');
        return false;
      }
      // Ctrl+V: TUIs read images from the system clipboard there, which a container
      // does not have. Upload a clipboard image instead and type its path.
      if (e.ctrlKey && !e.shiftKey && !e.metaKey && !e.altKey && e.code === 'KeyV' && typeof navigator.clipboard?.read === 'function') {
        e.preventDefault();
        void ctrlV();
        return false;
      }
      // copy with Ctrl+Shift+C off macOS (Ctrl+C stays SIGINT)
      if (!isMac && e.ctrlKey && e.shiftKey && e.code === 'KeyC' && term.hasSelection()) {
        void writeClipboard(term.getSelection());
        return false;
      }
      return true;
    });
    attachClipboard(term);
    host!.addEventListener('paste', onpaste, true);
    term.onData((d) => send(d));
    term.onBinary((d) => send(Uint8Array.from(d, (c) => c.charCodeAt(0))));
    term.onResize(() => sendSize());
    term.textarea?.addEventListener('focus', () => (terms.active = id));
    ro = new ResizeObserver(() => {
      if (visible && host && host.clientWidth > 0) fit.fit();
    });
    ro.observe(host!);
    if (visible) fit.fit();
    connect();
  });

  $effect(() => {
    if (term) term.options.theme = xtermTheme(theme);
  });

  $effect(() => {
    if (!visible || !term) return;
    requestAnimationFrame(() => {
      if (host && host.clientWidth > 0) fit.fit();
      if (terms.active === id) term.focus();
    });
  });

  /** Type text as a paste, so bracketed-paste apps see it as one paste. */
  function typePaths(paths: string[]) {
    if (!paths.length) return;
    term.paste(paths.map(shellQuote).join(' ') + ' ');
    term.focus();
  }

  async function upload(files: File[]) {
    if (!files.length) return;
    if (files.reduce((n, f) => n + f.size, 0) > 2 << 20) toast(files.length === 1 ? `Uploading ${files[0].name}…` : `Uploading ${files.length} files…`);
    try {
      typePaths(await api.termDrop(files));
    } catch (e) {
      toast(`Upload failed: ${errorText(e)}`, 'error');
    }
  }

  // Cmd+V / Ctrl+Shift+V with files or an image (screenshot) on the clipboard
  function onpaste(e: ClipboardEvent) {
    const files = pastedFiles(e.clipboardData);
    if (!files.length) return; // plain text: xterm pastes it
    e.preventDefault();
    e.stopImmediatePropagation();
    void upload(files);
  }

  async function ctrlV() {
    try {
      const items = await navigator.clipboard.read();
      const files: File[] = [];
      for (const it of items) {
        const type = it.types.find((t) => t.startsWith('image/'));
        if (type) files.push(new File([await it.getType(type)], `pasted.${type === 'image/jpeg' ? 'jpg' : type.slice(6).replace(/\+.*/, '')}`, { type }));
      }
      if (files.length) return void (await upload(files));
    } catch {
      /* no permission or nothing readable: fall through to a plain Ctrl+V */
    }
    send('\x16');
  }

  // --- drag & drop onto the terminal ------------------------------------------
  let dropOver = $state(false);
  const PATH = 'application/x-codeshell-path';

  function dragover(e: DragEvent) {
    const types = e.dataTransfer?.types ?? [];
    if (!types.includes(PATH) && !types.includes('Files')) return;
    e.preventDefault();
    e.stopPropagation();
    e.dataTransfer!.dropEffect = types.includes(PATH) ? 'move' : 'copy';
    dropOver = true;
  }

  async function drop(e: DragEvent) {
    const types = e.dataTransfer?.types ?? [];
    if (!types.includes(PATH) && !types.includes('Files')) return;
    e.preventDefault();
    e.stopPropagation();
    dropOver = false;
    const rel = e.dataTransfer!.getData(PATH);
    if (rel) return typePaths(await dropPaths([rel]));
    const files = [...(e.dataTransfer!.files ?? [])];
    if (files.length) void upload(files);
  }

  export function focus() {
    term?.focus();
  }

  onDestroy(() => {
    disposed = true;
    ro?.disconnect();
    host?.removeEventListener('paste', onpaste, true);
    sock?.close();
    term?.dispose();
  });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="term" class:focused={terms.active === id} class:drop={dropOver} ondragover={dragover} ondragleave={() => (dropOver = false)} ondrop={drop}>
  {#if status !== 'open' && !exited}<div class="status">{status === 'connecting' ? 'connecting…' : 'disconnected — retrying'}</div>{/if}
  <div class="host" bind:this={host}></div>
</div>

<style>
  .term {
    position: relative;
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 4px 0 0 10px;
    background: var(--side);
  }
  .host {
    height: 100%;
  }
  .term.drop::after {
    content: '';
    position: absolute;
    inset: 0;
    z-index: 4;
    pointer-events: none;
    background: color-mix(in srgb, var(--accent) 14%, transparent);
    outline: 1px dashed var(--accent);
    outline-offset: -2px;
  }
  .host :global(.xterm) {
    height: 100%;
  }
  .host :global(.xterm-viewport) {
    background: transparent !important;
  }
  .status {
    position: absolute;
    top: 4px;
    right: 14px;
    z-index: 3;
    font-size: 11px;
    color: var(--muted);
  }
</style>
