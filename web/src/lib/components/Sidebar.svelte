<script lang="ts">
  import { untrack } from 'svelte';
  import { openMenu } from '../menu.svelte';
  import { collapseAll, move, newFile, newFolder, pickAndUpload, refreshTree, tree, upload } from '../tree.svelte';
  import { ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';
  import SourceControl from './SourceControl.svelte';
  import TreeNode from './TreeNode.svelte';

  let rootDrop = $state(false);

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
  {#if ws.sideView === 'git'}
    <header><span class="view-title">Source Control</span></header>
    <SourceControl />
  {:else}
  <header>
    <span class="view-title">Explorer</span>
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
  .view-title {
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    color: var(--fg);
    white-space: nowrap;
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
