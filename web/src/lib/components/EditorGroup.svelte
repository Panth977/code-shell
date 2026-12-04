<script lang="ts">
  import { prompt } from '../dialog.svelte';
  import { openMenu } from '../menu.svelte';
  import { terms } from '../terminals.svelte';
  import type { Theme } from '../themes';
  import { expandTo, tree } from '../tree.svelte';
  import { diffHint, git } from '../git.svelte';
  import { diffOfTab, docPathOfTab, isDiffTab, isTermTab, modKey, termOfTab, ws, type Group } from '../workspace.svelte';
  import CodeEditor from './CodeEditor.svelte';
  import DiffView from './DiffView.svelte';
  import Icon from './Icon.svelte';
  import TerminalView from './TerminalView.svelte';

  let { group, theme, isAppShortcut }: { group: Group; theme: Theme; isAppShortcut: (e: KeyboardEvent) => boolean } = $props();

  const isActive = $derived(ws.activeGroupId === group.id);
  let dropZone = $state<'center' | 'right' | null>(null);
  let dropIndex = $state<number | null>(null);

  const base = (p: string) => p.slice(p.lastIndexOf('/') + 1);
  const dirOf = (p: string) => (p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '');

  function label(p: string) {
    if (isTermTab(p)) return { name: terms.title(termOfTab(p)), hint: '' };
    const d = isDiffTab(p) ? diffOfTab(p) : null;
    if (d) return { name: base(d.p), hint: diffHint(d.l, d.r) };
    const b = base(p);
    const clash = group.tabs.some((o) => o !== p && base(o) === b);
    return { name: b, hint: clash ? dirOf(p) || './' : '' };
  }

  function select(p: string) {
    if (isTermTab(p)) terms.active = termOfTab(p);
    group.active = p;
    ws.activeGroupId = group.id;
    ws.persist();
  }

  function termMenu(p: string, e: MouseEvent) {
    const id = termOfTab(p);
    openMenu(e, [
      { label: 'Move to Panel', hint: 'Alt+W', action: () => ws.close(p, group.id) },
      { label: 'Move to New Group', disabled: ws.groups.length >= 4 || group.tabs.length < 2, action: () => ws.moveTabToNewGroup(p, group.id, group.id) },
      { separator: true },
      {
        label: 'Rename…',
        disabled: id === 'start',
        action: async () => {
          const t = await prompt('Rename terminal', terms.title(id), { ok: 'Rename' });
          if (t) void terms.rename(id, t);
        },
      },
      { label: 'Kill Terminal', danger: true, disabled: id === 'start', action: () => terms.kill(id) },
    ]);
  }

  function diffMenu(p: string, e: MouseEvent) {
    const d = diffOfTab(p);
    openMenu(e, [
      { label: 'Close', hint: 'Alt+W', action: () => ws.close(p, group.id) },
      { label: 'Close Others', action: () => ws.closeOthers(p, group.id) },
      { label: 'Close All', action: () => ws.closeAll(group.id) },
      { separator: true },
      { label: 'Open File', disabled: !d, action: () => d && ws.open(d.p, group.id) },
      { label: 'Split Right', hint: `${modKey}\\`, action: () => (select(p), ws.split(group.id)) },
      { separator: true },
      { label: 'Copy Path', action: () => d && navigator.clipboard?.writeText(d.p) },
    ]);
  }

  function tabMenu(p: string, e: MouseEvent) {
    if (isTermTab(p)) return termMenu(p, e);
    if (isDiffTab(p)) return diffMenu(p, e);
    openMenu(e, [
      { label: 'Close', hint: 'Alt+W', action: () => ws.close(p, group.id) },
      { label: 'Close Others', action: () => ws.closeOthers(p, group.id) },
      { label: 'Close All', action: () => ws.closeAll(group.id) },
      { separator: true },
      { label: 'Save', hint: `${modKey}S`, disabled: !ws.docs.get(p)?.dirty, action: () => ws.save(p) },
      { label: 'Split Right', hint: `${modKey}\\`, action: () => (select(p), ws.split(group.id)) },
      { label: 'Open Changes', disabled: !git.fileMark(p) || git.fileMark(p)?.kind === 'untracked', action: () => git.openFileDiff(p, group.id) },
      { separator: true },
      { label: 'Copy Path', action: () => navigator.clipboard?.writeText(p) },
      {
        label: 'Reveal in Explorer',
        action: () => {
          ws.sidebarOpen = true;
          expandTo(p);
          tree.selected = p;
          tree.selectedDir = false;
        },
      },
    ]);
  }

  // --- tab drag & drop ------------------------------------------------------
  const MIME = 'application/x-codeshell-tab';

  function dragstart(p: string, e: DragEvent) {
    e.dataTransfer!.setData(MIME, JSON.stringify({ path: p, from: group.id }));
    e.dataTransfer!.effectAllowed = 'copyMove';
  }

  function tabDragover(i: number, e: DragEvent) {
    if (!e.dataTransfer?.types.includes(MIME)) return;
    e.preventDefault();
    e.stopPropagation();
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    dropIndex = e.clientX < r.left + r.width / 2 ? i : i + 1;
  }

  function stripDragover(e: DragEvent) {
    if (!e.dataTransfer?.types.includes(MIME)) return;
    e.preventDefault();
    dropIndex = group.tabs.length;
  }

  function bodyDragover(e: DragEvent) {
    if (!e.dataTransfer?.types.includes(MIME) && !e.dataTransfer?.types.includes('application/x-codeshell-path')) return;
    e.preventDefault();
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    dropZone = e.clientX > r.left + r.width * 0.7 ? 'right' : 'center';
  }

  function dropped(e: DragEvent, index?: number) {
    e.preventDefault();
    e.stopPropagation();
    const zone = dropZone;
    dropZone = null;
    dropIndex = null;
    const raw = e.dataTransfer?.getData(MIME);
    const filePath = e.dataTransfer?.getData('application/x-codeshell-path');
    if (raw) {
      const { path, from } = JSON.parse(raw) as { path: string; from: number };
      if (from < 0 && isTermTab(path)) {
        // a terminal dragged from the panel
        terms.toEditor(termOfTab(path), group.id, { newGroup: zone === 'right' && index === undefined && group.tabs.length > 0, index });
        return;
      }
      const copy = e.altKey || e.ctrlKey;
      if (zone === 'right' && index === undefined) {
        if (group.tabs.length === 1 && from === group.id && !copy) return;
        if (copy) {
          ws.split(group.id);
          ws.open(path);
        } else ws.moveTabToNewGroup(path, from, group.id);
      } else {
        ws.moveTab(path, from, group.id, index, copy);
      }
    } else if (filePath) {
      if (zone === 'right') {
        ws.split(group.id);
        ws.open(filePath);
      } else ws.open(filePath, group.id);
    }
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<section class="group" class:active={isActive} onmousedown={() => (ws.activeGroupId = group.id)}>
  <div class="tabs" role="tablist" tabindex="-1" ondragover={stripDragover} ondragleave={() => (dropIndex = null)} ondrop={(e) => dropped(e, dropIndex ?? undefined)}>
    {#each group.tabs as p, i (p)}
      {@const d = ws.docs.get(docPathOfTab(p) ?? '')}
      {@const l = label(p)}
      {@const m = isTermTab(p) ? undefined : git.fileMark(diffOfTab(p)?.p ?? p)}
      <div
        class="tab"
        class:current={group.active === p}
        class:drop-before={dropIndex === i}
        class:drop-after={dropIndex === i + 1 && i === group.tabs.length - 1}
        role="tab"
        tabindex="0"
        aria-selected={group.active === p}
        title={isDiffTab(p) ? `${diffOfTab(p)?.p} (${l.hint})` : isTermTab(p) ? l.name : p}
        draggable="true"
        onclick={() => select(p)}
        onauxclick={(e) => e.button === 1 && ws.close(p, group.id)}
        onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && select(p)}
        oncontextmenu={(e) => tabMenu(p, e)}
        ondragstart={(e) => dragstart(p, e)}
        ondragover={(e) => tabDragover(i, e)}
        ondrop={(e) => dropped(e, dropIndex ?? i)}
      >
        {#if isTermTab(p)}<Icon name={termOfTab(p) === 'start' ? 'play' : 'terminal'} size={14} />{/if}
        {#if isDiffTab(p)}<Icon name="diff" size={14} />{/if}
        <span class="name" style:color={m && !isDiffTab(p) ? `var(--git-fg-${m.kind})` : undefined}>{l.name}</span>
        {#if l.hint}<span class="hint">{l.hint}</span>{/if}
        <button
          class="close"
          class:dirty={d?.dirty}
          aria-label="Close {l.name}"
          title={isTermTab(p) ? 'Move to Panel (Alt+W)' : 'Close (Alt+W)'}
          onclick={(e) => {
            e.stopPropagation();
            ws.close(p, group.id);
          }}
        >
          <span class="dot"></span>
          <Icon name="close" size={14} />
        </button>
      </div>
    {/each}
    <div class="strip-fill"></div>
    <div class="tab-actions">
      <button class="icon-btn" title="Split Editor Right ({modKey}\)" aria-label="Split Editor Right" onclick={() => ws.split(group.id)}><Icon name="split" /></button>
      {#if ws.groups.length > 1}
        <button class="icon-btn" title="Close Group" aria-label="Close Group" onclick={() => ws.closeAll(group.id)}><Icon name="close" /></button>
      {/if}
    </div>
  </div>

  <div class="body" ondragover={bodyDragover} ondragleave={() => (dropZone = null)} ondrop={(e) => dropped(e)}>
    {#each group.tabs as p (p)}
      {#if isTermTab(p)}
        <div class="term-tab" class:shown={group.active === p}>
          <TerminalView id={termOfTab(p)} visible={group.active === p} {theme} {isAppShortcut} />
        </div>
      {:else if isDiffTab(p)}
        <DiffView tab={p} groupId={group.id} visible={group.active === p} />
      {:else}
        {@const d = ws.docs.get(p)}
        {#if d}<CodeEditor doc={d} groupId={group.id} visible={group.active === p} />{/if}
      {/if}
    {/each}
    {#if group.tabs.length === 0}
      <div class="empty">
        <svg width="72" height="72" viewBox="0 0 16 16" aria-hidden="true"><rect width="16" height="16" rx="3" fill="currentColor" opacity=".08" /><path d="M4 5l3 3-3 3M8.5 11H12" stroke="currentColor" stroke-width="1" fill="none" opacity=".35" stroke-linecap="round" stroke-linejoin="round" /></svg>
        <dl>
          <dt>Quick Open</dt><dd><kbd>{modKey}P</kbd></dd>
          <dt>Save</dt><dd><kbd>{modKey}S</kbd></dd>
          <dt>Split Editor</dt><dd><kbd>{modKey}\</kbd></dd>
          <dt>Toggle Terminal</dt><dd><kbd>Ctrl+`</kbd></dd>
          <dt>New Terminal</dt><dd><kbd>Ctrl+Shift+`</kbd></dd>
          <dt>Toggle Sidebar</dt><dd><kbd>{modKey}B</kbd></dd>
        </dl>
      </div>
    {/if}
    {#if dropZone}<div class="drop-overlay {dropZone}"></div>{/if}
  </div>
</section>

<style>
  .group {
    height: 100%;
    display: flex;
    flex-direction: column;
    min-width: 0;
    background: var(--bg);
  }
  .tabs {
    display: flex;
    height: 35px;
    flex: none;
    background: var(--bar);
    overflow-x: auto;
    overflow-y: hidden;
    scrollbar-width: thin;
  }
  .tabs::-webkit-scrollbar {
    height: 3px;
  }
  .tab {
    position: relative;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 0 6px 0 12px;
    min-width: 0;
    max-width: 220px;
    flex: none;
    background: var(--tab);
    border-right: 1px solid var(--border);
    color: var(--muted);
    cursor: pointer;
    user-select: none;
    white-space: nowrap;
  }
  .tab.current {
    background: var(--bg);
    color: var(--fg);
  }
  .group.active .tab.current::before {
    content: '';
    position: absolute;
    inset: 0 0 auto;
    height: 1px;
    background: var(--accent);
  }
  .tab:focus-visible {
    outline: 1px solid var(--accent);
    outline-offset: -1px;
  }
  .tab.drop-before {
    box-shadow: inset 2px 0 0 var(--accent);
  }
  .tab.drop-after {
    box-shadow: inset -2px 0 0 var(--accent);
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .hint {
    font-size: 11px;
    opacity: 0.7;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .close {
    position: relative;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    padding: 0;
    border: 0;
    border-radius: 4px;
    background: transparent;
    cursor: pointer;
    flex: none;
  }
  .close :global(svg) {
    visibility: hidden;
  }
  .tab:hover .close :global(svg),
  .tab.current .close:not(.dirty) :global(svg),
  .close:focus-visible :global(svg) {
    visibility: visible;
  }
  .close:hover {
    background: var(--hover);
  }
  .dot {
    position: absolute;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: currentColor;
    display: none;
  }
  .close.dirty .dot {
    display: block;
  }
  .tab:hover .close.dirty .dot,
  .close.dirty:focus-visible .dot {
    display: none;
  }
  .strip-fill {
    flex: 1;
  }
  .tab-actions {
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 0 6px;
    position: sticky;
    right: 0;
    background: var(--bar);
  }
  .body {
    position: relative;
    flex: 1;
    min-height: 0;
  }
  .term-tab {
    position: absolute;
    inset: 0;
    display: flex;
    visibility: hidden;
  }
  .term-tab.shown {
    visibility: visible;
  }
  .term-tab :global(.term) {
    background: var(--bg);
  }
  .empty {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 24px;
    color: var(--muted);
    overflow: hidden;
  }
  dl {
    display: grid;
    grid-template-columns: auto auto;
    gap: 8px 16px;
    margin: 0;
  }
  dt {
    text-align: right;
  }
  dd {
    margin: 0;
  }
  kbd {
    font: 11px var(--mono);
    padding: 2px 6px;
    border-radius: 3px;
    background: var(--hover);
    border: 1px solid var(--border);
  }
  .drop-overlay {
    position: absolute;
    top: 0;
    bottom: 0;
    background: color-mix(in srgb, var(--accent) 18%, transparent);
    pointer-events: none;
    z-index: 4;
  }
  .drop-overlay.center {
    left: 0;
    right: 0;
  }
  .drop-overlay.right {
    left: 50%;
    right: 0;
  }
</style>
