<script lang="ts">
  import { untrack } from 'svelte';
  import { openMenu } from '../menu.svelte';
  import { collapseAll, move, newFile, newFolder, pickAndUpload, refreshTree, tree, upload } from '../tree.svelte';
  import { git } from '../git.svelte';
  import { ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';
  import SourceControl from './SourceControl.svelte';
  import TreeNode from './TreeNode.svelte';

  let rootDrop = $state(false);
  const changes = $derived(git.repos.reduce((n, r) => n + r.files.length, 0));

  function view(v: 'files' | 'git') {
    ws.sideView = v;
    ws.persist();
    if (v === 'git') void git.refresh();
  }

  $effect(() => {
    void ws.treeVersion;
    untrack(() => void refreshTree());
  });

  function rootMenu(e: MouseEvent) {
    tree.selected = null;
    openMenu(e, [
      { label: 'New File…', action: () => newFile('') },
      { label: 'New Folder…', action: () => newFolder('') },
      { label: 'Upload Files…', action: () => pickAndUpload('') },
      { separator: true },
      { label: 'Refresh', action: () => refreshTree() },
    ]);
  }

  function rootDragover(e: DragEvent) {
    const types = e.dataTransfer?.types ?? [];
    if (!types.includes('Files') && !types.includes('application/x-codeshell-path')) return;
    e.preventDefault();
    rootDrop = true;
  }

  function rootDropped(e: DragEvent) {
    e.preventDefault();
    rootDrop = false;
    const from = e.dataTransfer?.getData('application/x-codeshell-path');
    if (from && from.includes('/')) {
      void move(from, from.split('/').pop()!);
    } else if (e.dataTransfer?.files.length) {
      void upload('', e.dataTransfer.files);
    }
  }
</script>

<aside>
  <div class="views" role="tablist">
    <button role="tab" aria-selected={ws.sideView === 'files'} class:on={ws.sideView === 'files'} onclick={() => view('files')} title="Explorer"><Icon name="file" size={14} />Explorer</button>
    <button role="tab" aria-selected={ws.sideView === 'git'} class:on={ws.sideView === 'git'} onclick={() => view('git')} title="Source Control">
      <Icon name="git" size={14} />Source Control{#if changes}<span class="badge">{changes}</span>{/if}
    </button>
  </div>
  {#if ws.sideView === 'git'}
    <SourceControl />
  {:else}
  <header>
    <span class="section-title">Workspace</span>
    <div class="actions">
      <button class="icon-btn" title="New File" aria-label="New File" onclick={() => newFile()}><Icon name="newFile" /></button>
      <button class="icon-btn" title="New Folder" aria-label="New Folder" onclick={() => newFolder()}><Icon name="newFolder" /></button>
      <button class="icon-btn" title="Upload Files" aria-label="Upload Files" onclick={() => pickAndUpload()}><Icon name="upload" /></button>
      <button class="icon-btn" title="Refresh" aria-label="Refresh" onclick={() => refreshTree()}><Icon name="refresh" /></button>
      <button class="icon-btn" title="Collapse Folders" aria-label="Collapse Folders" onclick={collapseAll}><Icon name="collapse" /></button>
    </div>
  </header>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="scroll"
    class:drop={rootDrop}
    oncontextmenu={rootMenu}
    ondragover={rootDragover}
    ondragleave={(e) => {
      if (e.target === e.currentTarget) rootDrop = false;
    }}
    ondrop={rootDropped}
  >
    <TreeNode dir="" depth={0} />
    <div class="fill"></div>
  </div>
  {/if}
</aside>

<style>
  aside {
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--side);
    min-width: 0;
  }
  .views {
    display: flex;
    gap: 2px;
    height: 32px;
    padding: 0 8px;
    border-bottom: 1px solid var(--border);
    flex: none;
  }
  .views button {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 0 8px;
    border: 0;
    border-bottom: 1px solid transparent;
    margin-bottom: -1px;
    background: transparent;
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    cursor: pointer;
    white-space: nowrap;
  }
  .views button:hover {
    color: var(--fg);
  }
  .views button.on {
    color: var(--fg);
    border-bottom-color: var(--accent);
  }
  .badge {
    min-width: 16px;
    padding: 0 4px;
    border-radius: 8px;
    background: var(--accent);
    color: var(--accent-fg);
    font-size: 10px;
    line-height: 16px;
    text-align: center;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: 35px;
    padding: 0 8px 0 16px;
    flex: none;
  }
  .actions {
    display: flex;
    gap: 2px;
    opacity: 0;
    transition: opacity 0.1s;
  }
  aside:hover .actions,
  .actions:focus-within {
    opacity: 1;
  }
  .scroll {
    flex: 1;
    overflow: auto;
    display: flex;
    flex-direction: column;
    padding-bottom: 8px;
  }
  .scroll.drop {
    outline: 1px dashed var(--accent);
    outline-offset: -2px;
  }
  .fill {
    flex: 1;
    min-height: 40px;
  }
</style>
