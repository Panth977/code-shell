<script lang="ts">
  import { terms } from '../terminals.svelte';
  import { themes, type Theme } from '../themes';
  import { modKey, ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';
  import StartBadge from './StartBadge.svelte';

  let { theme = $bindable(), user, open = false, onquickopen, onlogout }: { theme: Theme; user: string; open?: boolean; onquickopen: () => void; onlogout: () => void } = $props();

  function showStart() {
    ws.panelOpen = true;
    terms.active = 'start';
    ws.persist();
  }
</script>

<nav>
  <div class="left">
    <button class="icon-btn" title="Toggle Sidebar ({modKey}B)" aria-label="Toggle Sidebar" aria-pressed={ws.sidebarOpen} onclick={() => ((ws.sidebarOpen = !ws.sidebarOpen), ws.persist())}><Icon name="sidebar" /></button>
    <span class="brand">
      <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><rect width="16" height="16" rx="3" fill="var(--accent)" /><path d="M4 5l3 3-3 3M8.5 11H12" stroke="var(--accent-fg)" stroke-width="1.6" fill="none" stroke-linecap="round" stroke-linejoin="round" /></svg>
      codeshell
    </span>
  </div>

  <button class="search" onclick={onquickopen}>
    <Icon name="search" size={14} />
    <span>Go to file</span>
    <kbd>{modKey}P</kbd>
  </button>

  <div class="right">
    <button class="start" onclick={showStart} title="Show start.sh output"><StartBadge compact /></button>
    <button class="icon-btn" title="Restart start.sh" aria-label="Restart start.sh" onclick={() => terms.restartStart()}><Icon name="restart" /></button>
    <button class="icon-btn" title="Toggle Panel (Ctrl+`)" aria-label="Toggle Panel" aria-pressed={ws.panelOpen} onclick={() => ((ws.panelOpen = !ws.panelOpen), ws.persist())}><Icon name="panel" /></button>
    <label class="theme">
      <span class="sr">Theme</span>
      <select value={theme.id} onchange={(e) => (theme = themes.find((t) => t.id === e.currentTarget.value) ?? theme)} title="Color theme">
        {#each themes as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
      </select>
    </label>
    {#if open}
      <span class="user" title="Login is off (CODESHELL_PASSWORD=-)">{user}</span>
    {:else}
      <span class="user" title="Signed in as {user}">{user}</span>
      <button class="icon-btn" title="Sign out" aria-label="Sign out" onclick={onlogout}><Icon name="logout" /></button>
    {/if}
  </div>
</nav>

<style>
  nav {
    display: grid;
    grid-template-columns: 1fr minmax(160px, 420px) 1fr;
    align-items: center;
    gap: 12px;
    height: 36px;
    padding: 0 8px;
    background: var(--bar);
    border-bottom: 1px solid var(--border);
    flex: none;
  }
  .left,
  .right {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .right {
    justify-content: flex-end;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    font: 600 13px var(--mono);
    white-space: nowrap;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 24px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--bg);
    color: var(--muted);
    cursor: pointer;
    min-width: 0;
  }
  .search:hover {
    border-color: var(--muted);
  }
  .search span {
    flex: 1;
    text-align: left;
    overflow: hidden;
    white-space: nowrap;
  }
  kbd {
    font: 11px var(--mono);
  }
  .start {
    display: flex;
    align-items: center;
    height: 24px;
    padding: 0 8px;
    border: 0;
    border-radius: 4px;
    background: transparent;
    color: var(--muted);
    cursor: pointer;
    min-width: 0;
  }
  .start:hover {
    background: var(--hover);
    color: var(--fg);
  }
  select {
    height: 24px;
    padding: 0 4px;
    border: 1px solid var(--border);
    border-radius: 4px;
    background: var(--bg);
    color: var(--fg);
    cursor: pointer;
  }
  .user {
    color: var(--muted);
    max-width: 120px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
  @media (max-width: 760px) {
    nav {
      grid-template-columns: auto 1fr auto;
    }
    .user,
    .start,
    .brand {
      display: none;
    }
  }
</style>
