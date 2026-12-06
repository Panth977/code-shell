<script lang="ts">
  import { untrack } from 'svelte';
  import type { FsEntry } from '../api';
  import { api } from '../api';
  import { toast } from '../dialog.svelte';
  import { git, isUnstaged } from '../git.svelte';
  import { openMenu, type MenuItem } from '../menu.svelte';
  import { join, loadDir, move, newFile, newFolder, parentOf, pickAndUpload, remove, rename, tree, upload } from '../tree.svelte';
  import { modKey, ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';
  import Self from './TreeNode.svelte';

  let { dir, depth }: { dir: string; depth: number } = $props();

  const entries = $derived(tree.children[dir]);

  $effect(() => {
    if (tree.children[dir] === undefined) untrack(() => void loadDir(dir));
  });

  let dropTarget = $state<string | null>(null);

  function click(e: FsEntry, path: string) {
    tree.selected = path;
    tree.selectedDir = e.dir;
    if (e.dir) {
      ws.expanded[path] = !ws.expanded[path];
      if (ws.expanded[path]) void loadDir(path);
      ws.persist();
    } else {
      ws.open(path);
    }
  }

  function menuFor(e: FsEntry, path: string, ev: MouseEvent) {
    tree.selected = path;
    tree.selectedDir = e.dir;
    const common = [
      { separator: true },
      { label: 'Rename…', hint: 'F2', action: () => rename(path) },
      { label: 'Delete', hint: 'Del', danger: true, action: () => remove(path, e.dir) },
      { separator: true },
      { label: 'Copy Path', action: () => copy(path) },
    ];
    openMenu(
      ev,
      e.dir
        ? [
            { label: 'New File…', action: () => newFile(path) },
            { label: 'New Folder…', action: () => newFolder(path) },
            { label: 'Upload Files…', action: () => pickAndUpload(path) },
            ...common,
          ]
        : [
            { label: 'Open', action: () => ws.open(path) },
            { label: 'Open to the Side', hint: `${modKey}\\`, action: () => openSide(path) },
            { label: 'Download', action: () => download(path) },
            ...gitItems(path),
            ...common,
          ],
    );
  }

  function gitItems(path: string) {
    const f = git.entry(path);
    const m = git.fileMark(path);
    if (!m) return [];
    const items: MenuItem[] = [{ separator: true }];
    if (f && m.kind !== 'untracked') items.push({ label: 'Open Changes', action: () => git.openDiff(f) });
    if (!f || isUnstaged(f)) items.push({ label: 'Stage Changes', action: () => git.stage([path]) });
    if (f && f.x !== '.' && f.x !== '?') items.push({ label: 'Unstage Changes', action: () => git.unstage([path]) });
    if (f && isUnstaged(f)) items.push({ label: 'Discard Changes…', danger: true, action: () => git.discard([f]) });
    return items;
  }

  function openSide(path: string) {
    if (ws.groups.length < 2) ws.split();
    const i = ws.groups.findIndex((g) => g.id === ws.activeGroupId);
    const target = ws.groups[i + 1] ?? ws.groups[i - 1];
    ws.open(path, target.id);
  }

  function download(path: string) {
    const a = document.createElement('a');
    a.href = api.downloadUrl(path);
    a.download = '';
    a.click();
  }

  function copy(path: string) {
    void navigator.clipboard?.writeText(path).then(() => toast('Path copied'));
  }

  function keydown(e: FsEntry, path: string, ev: KeyboardEvent) {
    if (ev.key === 'F2') {
      ev.preventDefault();
      void rename(path);
    } else if (ev.key === 'Delete' || (ev.key === 'Backspace' && ev.metaKey)) {
      ev.preventDefault();
      void remove(path, e.dir);
    }
  }

  // drag a tree item onto a folder to move it; drop OS files to upload
  function dragstart(path: string, ev: DragEvent) {
    ev.dataTransfer?.setData('application/x-codeshell-path', path);
    ev.dataTransfer!.effectAllowed = 'move';
  }

  function dragover(target: string, ev: DragEvent) {
    const types = ev.dataTransfer?.types ?? [];
    if (!types.includes('application/x-codeshell-path') && !types.includes('Files')) return;
    ev.preventDefault();
    ev.stopPropagation();
    dropTarget = target;
  }

  function drop(target: string, ev: DragEvent) {
    ev.preventDefault();
    ev.stopPropagation();
    dropTarget = null;
    const from = ev.dataTransfer?.getData('application/x-codeshell-path');
    if (from) {
      if (from === target || target.startsWith(from + '/') || parentOf(from) === target) return;
      void move(from, join(target, from.split('/').pop()!));
    } else if (ev.dataTransfer?.files.length) {
      void upload(target, ev.dataTransfer.files);
    }
  }
</script>

{#if entries}
  <ul role={depth === 0 ? 'tree' : 'group'}>
    {#each entries as e (e.name)}
      {@const path = join(dir, e.name)}
      {@const open = e.dir && !!ws.expanded[path]}
      {@const m = e.dir ? git.dirMark(path) : git.fileMark(path)}
      <li role="treeitem" aria-expanded={e.dir ? open : undefined} aria-selected={tree.selected === path}>
        <button
          class="row"
          class:selected={tree.selected === path}
          class:active={!e.dir && ws.activePath === path}
          class:drop={dropTarget === path}
          style:padding-left="{8 + depth * 12}px"
          draggable="true"
          title={m ? `${path} · ${m.title}` : path}
          onclick={() => click(e, path)}
          oncontextmenu={(ev) => menuFor(e, path, ev)}
          onkeydown={(ev) => keydown(e, path, ev)}
          ondragstart={(ev) => dragstart(path, ev)}
          ondragover={(ev) => dragover(e.dir ? path : dir, ev)}
          ondragleave={() => (dropTarget = null)}
          ondrop={(ev) => drop(e.dir ? path : dir, ev)}
        >
          {#if e.dir}
            <Icon name={open ? 'chevronDown' : 'chevronRight'} size={14} />
          {:else}
            <span class="spacer"></span>
          {/if}
          <span class="name" class:dir={e.dir} class:deleted={m?.kind === 'deleted' && !e.dir} style:color={m ? `var(--git-fg-${m.kind})` : undefined}>{e.name}</span>
          {#if e.link}<Icon name="link" size={12} title="symlink" />{/if}
          {#if !e.dir && ws.docs.get(path)?.dirty}<span class="dot" title="unsaved"></span>{/if}
          {#if m && m.kind !== 'ignored'}
            {#if e.dir}<span class="gdot" style:background="var(--git-fg-{m.kind})" title="Contains changes"></span>{:else}<span class="badge" style:color="var(--git-fg-{m.kind})" title={m.title}>{m.letter}</span>{/if}
          {/if}
        </button>
        {#if open}
          <Self dir={path} depth={depth + 1} />
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 4px;
    width: 100%;
    height: 22px;
    padding-right: 8px;
    border: 1px solid transparent;
    background: transparent;
    text-align: left;
    cursor: pointer;
    white-space: nowrap;
  }
  .row:hover {
    background: var(--hover);
  }
  .row.active {
    background: var(--hover);
  }
  .row.selected {
    background: var(--select);
  }
  .row:focus-visible {
    outline: none;
    border-color: var(--accent);
  }
  .row.drop {
    background: color-mix(in srgb, var(--accent) 25%, transparent);
  }
  .spacer {
    width: 14px;
    flex: none;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    flex: 1;
  }
  .name.deleted {
    text-decoration: line-through;
  }
  .badge {
    width: 14px;
    text-align: center;
    font-size: 11px;
    font-weight: 600;
    flex: none;
  }
  .gdot {
    width: 6px;
    height: 6px;
    margin: 0 4px;
    border-radius: 50%;
    opacity: 0.85;
    flex: none;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--fg);
    opacity: 0.7;
    flex: none;
  }
</style>
