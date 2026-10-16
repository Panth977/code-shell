<script lang="ts">
  import { FitAddon } from '@xterm/addon-fit';
  import { WebLinksAddon } from '@xterm/addon-web-links';
  import { Terminal } from '@xterm/xterm';
  import '@xterm/xterm/css/xterm.css';
  import { onDestroy, onMount } from 'svelte';
  import { api } from '../api';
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
      // copy with Ctrl+Shift+C off macOS (Ctrl+C stays SIGINT)
      if (!isMac && e.ctrlKey && e.shiftKey && e.code === 'KeyC' && term.hasSelection()) {
        void navigator.clipboard?.writeText(term.getSelection());
        return false;
      }
      return true;
    });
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

  export function focus() {
    term?.focus();
  }

  onDestroy(() => {
    disposed = true;
    ro?.disconnect();
    sock?.close();
    term?.dispose();
  });
</script>

<div class="term" class:focused={terms.active === id}>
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
