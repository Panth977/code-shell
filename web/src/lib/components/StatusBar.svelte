<script lang="ts">
  import { languageName } from '../cm';
  import { git } from '../git.svelte';
  import { filePathOfTab, ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';

  const doc = $derived(ws.activeDoc);
  // branch of the active file's repository, else of the only / top-level one
  const repo = $derived.by(() => {
    const p = ws.activePath ? filePathOfTab(ws.activePath) : null;
    return (p ? git.repoOf(p) : undefined) ?? git.repos.find((r) => r.root === '') ?? (git.repos.length === 1 ? git.repos[0] : undefined);
  });
  const changes = $derived(git.repos.reduce((n, r) => n + r.files.length, 0));

  function showGit() {
    ws.sidebarOpen = true;
    ws.sideView = 'git';
    ws.persist();
  }
</script>

<footer>
  <span class="left">
    {#if repo}
      <button class="branch" title="{repo.root || 'workspace'}: {repo.branch || 'detached HEAD'}{repo.upstream ? ` → ${repo.upstream}` : ''} (Source Control)" onclick={showGit}>
        <Icon name="git" size={13} />{repo.branch || repo.head.slice(0, 7) || 'no commits'}{#if repo.ahead || repo.behind}<span>↓{repo.behind} ↑{repo.ahead}</span>{/if}
      </button>
    {/if}
    {#if changes}<button class="branch" title="Changed files (Source Control)" onclick={showGit}>{changes} changed</button>{/if}
    {#if doc}
      <span title={doc.path}>{doc.path}</span>
      {#if doc.saving}<span>Saving…</span>{:else if doc.dirty}<span>● unsaved</span>{/if}
    {/if}
  </span>
  <span class="right">
    {#if doc && !doc.loading && !doc.binary}
      <span>Ln {ws.cursor.line}, Col {ws.cursor.col}{ws.cursor.sel ? ` (${ws.cursor.sel} selected)` : ''}</span>
      <span>Spaces: 2</span>
      <span>UTF-8</span>
      <span>{languageName(doc.path)}</span>
    {/if}
  </span>
</footer>

<style>
  footer {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    height: 22px;
    padding: 0 10px;
    background: var(--status);
    color: var(--status-fg);
    border-top: 1px solid var(--border);
    font-size: 12px;
    flex: none;
    white-space: nowrap;
    overflow: hidden;
  }
  .left,
  .right {
    display: flex;
    align-items: center;
    gap: 16px;
    min-width: 0;
  }
  .branch {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 100%;
    padding: 0 4px;
    border: 0;
    background: transparent;
    color: inherit;
    font-size: 12px;
    cursor: pointer;
    flex: none;
  }
  .branch:hover {
    background: var(--hover);
  }
  .left > span:first-of-type {
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
