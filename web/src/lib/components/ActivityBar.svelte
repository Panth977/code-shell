<script lang="ts" module>
  import { git } from '../git.svelte';
  import { ws } from '../workspace.svelte';

  export type SideView = 'files' | 'git';

  /**
   * Show a sidebar view, like VS Code's activity bar.
   * With `toggle`, picking the view that is already showing hides the sidebar instead.
   */
  export function showView(v: SideView, toggle = false) {
    if (toggle && ws.sidebarOpen && ws.sideView === v) {
      ws.sidebarOpen = false;
    } else {
      ws.sidebarOpen = true;
      ws.sideView = v;
      if (v === 'git') void git.refresh();
    }
    ws.persist();
  }
</script>

<script lang="ts">
  import { isMac } from '../workspace.svelte';
  import Icon from './Icon.svelte';

  const changes = $derived(git.repos.reduce((n, r) => n + r.files.length, 0));
  const views: { id: SideView; label: string; icon: string; keys: string }[] = [
    { id: 'files', label: 'Explorer', icon: 'files', keys: isMac ? '⌘⇧E' : 'Ctrl+Shift+E' },
    { id: 'git', label: 'Source Control', icon: 'git', keys: isMac ? '⌃⇧G' : 'Ctrl+Shift+G' },
  ];
</script>

<nav class="activity" aria-label="Views">
  {#each views as v (v.id)}
    {@const on = ws.sidebarOpen && ws.sideView === v.id}
    <button class:on aria-pressed={on} title="{v.label} ({v.keys}){v.id === 'git' && changes ? ` · ${changes} changes` : ''}" aria-label={v.label} onclick={() => showView(v.id, true)}>
      <Icon name={v.icon} size={24} />
      {#if v.id === 'git' && changes}<span class="badge">{changes > 999 ? '999+' : changes}</span>{/if}
    </button>
  {/each}
</nav>

<style>
  .activity {
    flex: none;
    width: 48px;
    display: flex;
    flex-direction: column;
    background: var(--bar);
    border-right: 1px solid var(--border);
  }
  button {
    position: relative;
    width: 48px;
    height: 48px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 0;
    border-left: 2px solid transparent;
    border-right: 2px solid transparent;
    background: transparent;
    color: var(--muted);
    cursor: pointer;
  }
  button:hover {
    color: var(--fg);
  }
  button.on {
    color: var(--fg);
    border-left-color: var(--accent);
  }
  .badge {
    position: absolute;
    right: 5px;
    bottom: 7px;
    min-width: 16px;
    padding: 0 4px;
    border-radius: 8px;
    background: var(--accent);
    color: var(--accent-fg);
    font-size: 9px;
    font-weight: 600;
    line-height: 16px;
    text-align: center;
  }
</style>
