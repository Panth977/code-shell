<script lang="ts">
  import { api, setUnauthorizedHandler } from './lib/api';
  import ActivityBar, { showView } from './lib/components/ActivityBar.svelte';
  import ContextMenu from './lib/components/ContextMenu.svelte';
  import Dialog from './lib/components/Dialog.svelte';
  import EditorArea from './lib/components/EditorArea.svelte';
  import Login from './lib/components/Login.svelte';
  import Panel from './lib/components/Panel.svelte';
  import QuickOpen from './lib/components/QuickOpen.svelte';
  import Sidebar from './lib/components/Sidebar.svelte';
  import StatusBar from './lib/components/StatusBar.svelte';
  import TopBar from './lib/components/TopBar.svelte';
  import { confirm } from './lib/dialog.svelte';
  import { git } from './lib/git.svelte';
  import { startDrag } from './lib/drag';
  import { terms } from './lib/terminals.svelte';
  import { applyTheme, initialTheme } from './lib/themes';
  import { isMac, ws } from './lib/workspace.svelte';

  let user = $state<string | null>(null);
  let checking = $state(true);
  let theme = $state(initialTheme());
  let quickOpen = $state(false);
  let panelMax = $state(false);

  $effect(() => applyTheme(theme));

  setUnauthorizedHandler(() => {
    user = null;
    terms.stopPolling();
  });

  let open = $state(false);

  /**
   * `?login=user:pass` signs in without the form (split at the first ':', so the
   * password may contain ':'). The param is removed from the address bar and
   * history right away; a wrong pair falls through to the normal login page.
   */
  function takeUrlLogin(): [string, string] | null {
    const url = new URL(location.href);
    const v = url.searchParams.get('login');
    if (v === null) return null;
    url.searchParams.delete('login');
    history.replaceState(history.state, '', url.pathname + url.search + url.hash);
    const i = v.indexOf(':');
    return i > 0 ? [v.slice(0, i), v.slice(i + 1)] : null;
  }

  (async () => {
    const creds = takeUrlLogin();
    try {
      const r = await api.me();
      user = r.user;
      open = !!r.open;
    } catch {
      user = null;
      if (creds) user = await api.login(creds[0], creds[1]).then((r) => r.user, () => null);
    } finally {
      checking = false;
    }
  })();

  $effect(() => {
    if (!user) return;
    terms.poll();
    git.start();
    return () => {
      terms.stopPolling();
      git.stop();
    };
  });

  async function logout() {
    if (ws.hasDirty() && !(await confirm('Sign out?', 'You have unsaved changes that will be lost.', 'Sign out', true))) return;
    await api.logout().catch(() => {});
    user = null;
    terms.stopPolling();
  }

  // --- keyboard shortcuts ---------------------------------------------------
  type Action = () => void;
  const mod = (e: KeyboardEvent) => (isMac ? e.metaKey : e.ctrlKey);

  function focusTerminalPanel() {
    ws.panelOpen = true;
    if (!terms.active || terms.active === 'start') {
      const shell = terms.list.find((t) => t.kind === 'shell');
      if (shell) terms.active = shell.id;
      else void terms.create();
    }
  }

  function shortcut(e: KeyboardEvent, inTerminal: boolean): Action | null {
    const k = e.key.toLowerCase();
    // Ctrl+` / Ctrl+Shift+` work everywhere, like VS Code
    if (e.ctrlKey && !e.metaKey && e.code === 'Backquote') {
      return e.shiftKey
        ? () => {
            ws.panelOpen = true;
            void terms.create();
          }
        : () => {
            if (ws.panelOpen && inTerminal) {
              ws.panelOpen = false;
              panelMax = false;
            } else focusTerminalPanel();
            ws.persist();
          };
    }
    // Inside a terminal on Linux/Windows, Ctrl+letter belongs to the shell.
    if (inTerminal && !isMac) return null;
    // VS Code's view shortcuts: ⌘⇧E Explorer, ⌃⇧G Source Control (Ctrl+Shift+E / G elsewhere)
    if (e.shiftKey && !e.altKey && e.code === 'KeyE' && mod(e) && !(isMac && e.ctrlKey)) return () => showView('files');
    if (e.shiftKey && !e.altKey && e.code === 'KeyG' && e.ctrlKey && !e.metaKey) return () => showView('git');
    if (mod(e) && !e.altKey) {
      if (k === 's' && !e.shiftKey) return () => void ws.save();
      if (k === 'p' && !e.shiftKey) return () => (quickOpen = true);
      if (k === 'b' && !e.shiftKey) return () => ((ws.sidebarOpen = !ws.sidebarOpen), ws.persist());
      if (k === 'j' && !e.shiftKey) return () => ((ws.panelOpen = !ws.panelOpen), ws.persist());
      if (e.code === 'Backslash') return () => ws.split();
      if (/^[1-4]$/.test(e.key)) {
        const g = ws.groups[Number(e.key) - 1];
        return g ? () => (ws.activeGroupId = g.id) : null;
      }
    }
    if (mod(e) && e.altKey && e.code === 'KeyS') return () => void ws.saveAll();
    if (e.altKey && !mod(e) && e.code === 'KeyW') return () => ws.activePath && void ws.close(ws.activePath, ws.activeGroupId);
    if (e.altKey && !mod(e) && (e.code === 'BracketLeft' || e.code === 'BracketRight')) {
      const g = ws.activeGroup;
      if (!g.active || g.tabs.length < 2) return null;
      const i = g.tabs.indexOf(g.active);
      const n = (i + (e.code === 'BracketRight' ? 1 : -1) + g.tabs.length) % g.tabs.length;
      return () => ((g.active = g.tabs[n]), ws.persist());
    }
    return null;
  }

  // used by xterm to let app shortcuts through instead of sending them to the shell
  function isAppShortcut(e: KeyboardEvent) {
    return shortcut(e, true) !== null;
  }

  function onkeydown(e: KeyboardEvent) {
    if (!user) return;
    const inTerminal = !!(e.target as HTMLElement | null)?.closest?.('.xterm');
    const action = shortcut(e, inTerminal);
    if (action) {
      e.preventDefault();
      e.stopPropagation();
      action();
    }
  }

  function onbeforeunload(e: BeforeUnloadEvent) {
    if (user && ws.hasDirty()) e.preventDefault();
  }

  function onfocus() {
    if (user) void ws.refreshOpen();
  }

  // --- splitters ------------------------------------------------------------
  function resizeSidebar(e: PointerEvent) {
    const start = ws.sidebarWidth;
    startDrag(e, 'x', (dx) => (ws.sidebarWidth = Math.max(160, Math.min(innerWidth * 0.6, start + dx))), () => ws.persist());
  }

  let mainEl = $state<HTMLDivElement>();
  function resizePanel(e: PointerEvent) {
    const start = ws.panelHeight;
    const max = (mainEl?.clientHeight ?? innerHeight) - 80;
    startDrag(e, 'y', (dy) => (ws.panelHeight = Math.max(100, Math.min(max, start - dy))), () => ws.persist());
  }
</script>

<svelte:window onkeydowncapture={onkeydown} {onbeforeunload} {onfocus} />

{#if checking}
  <div class="splash"></div>
{:else if !user}
  <Login onlogin={(u) => (user = u)} />
{:else}
  <div class="app">
    <TopBar bind:theme {user} {open} onquickopen={() => (quickOpen = true)} onlogout={logout} />
    <div class="body">
      <ActivityBar />
      {#if ws.sidebarOpen}
        <div class="sidebar" style:width="{ws.sidebarWidth}px"><Sidebar /></div>
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="resizer-x" onpointerdown={resizeSidebar}></div>
      {/if}
      <div class="main" bind:this={mainEl}>
        <div class="editors" class:hidden={ws.panelOpen && panelMax}><EditorArea {theme} {isAppShortcut} /></div>
        {#if ws.panelOpen && !panelMax}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div class="resizer-y" onpointerdown={resizePanel}></div>
        {/if}
        <!-- kept mounted while hidden so terminals keep their state -->
        <div class="panel" class:hidden={!ws.panelOpen} class:max={panelMax} style:height={panelMax ? 'auto' : `${ws.panelHeight}px`}>
          <Panel {theme} bind:maximized={panelMax} {isAppShortcut} />
        </div>
      </div>
    </div>
    <StatusBar />
  </div>
  <QuickOpen bind:open={quickOpen} />
{/if}
<ContextMenu />
<Dialog />

<style>
  .splash {
    height: 100%;
    background: var(--bg);
  }
  .app {
    height: 100%;
    display: flex;
    flex-direction: column;
  }
  .body {
    flex: 1;
    display: flex;
    min-height: 0;
  }
  .sidebar {
    flex: none;
    min-width: 0;
  }
  .main {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .editors {
    flex: 1;
    min-height: 0;
  }
  .panel {
    flex: none;
    min-height: 0;
  }
  .panel.max {
    flex: 1;
  }
  .hidden {
    display: none;
  }
</style>
