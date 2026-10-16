<script lang="ts">
  import { prompt } from '../dialog.svelte';
  import { openMenu } from '../menu.svelte';
  import { terms } from '../terminals.svelte';
  import type { Theme } from '../themes';
  import { ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';
  import StartBadge from './StartBadge.svelte';
  import TerminalView from './TerminalView.svelte';

  let { theme, maximized = $bindable(false), isAppShortcut }: { theme: Theme; maximized: boolean; isAppShortcut: (e: KeyboardEvent) => boolean } = $props();

  const activeIsStart = $derived(terms.active === 'start');

  async function renameTerm(id: string) {
    if (id === 'start') return;
    const t = await prompt('Rename terminal', terms.title(id), { ok: 'Rename' });
    if (t) void terms.rename(id, t);
  }

  function itemMenu(id: string, e: MouseEvent) {
    openMenu(
      e,
      id === 'start'
        ? [
            { label: 'Restart start.sh', action: () => terms.restartStart() },
            { label: 'Stop start.sh', disabled: terms.start?.state !== 'running' && terms.start?.state !== 'waiting', action: () => terms.stopStart() },
            { separator: true },
            { label: 'Open start.sh', action: () => ws.open('start.sh') },
          ]
        : [
            { label: 'Split Terminal', action: () => terms.create(id) },
            { label: 'Rename…', action: () => renameTerm(id) },
            { separator: true },
            { label: 'Kill Terminal', danger: true, action: () => terms.kill(id) },
          ],
    );
  }
</script>

<section class="panel">
  <header>
    <div class="title">
      <span class="section-title">Terminal</span>
      {#if activeIsStart}
        <StartBadge />
      {/if}
    </div>
    <div class="actions">
      {#if activeIsStart}
        <button class="icon-btn" title="Restart start.sh" aria-label="Restart start.sh" onclick={() => terms.restartStart()}><Icon name="restart" /></button>
        <button class="icon-btn" title="Stop start.sh" aria-label="Stop start.sh" onclick={() => terms.stopStart()}><Icon name="stop" /></button>
        <button class="icon-btn" title="Edit start.sh" aria-label="Edit start.sh" onclick={() => ws.open('start.sh')}><Icon name="edit" /></button>
        <span class="sep"></span>
      {/if}
      <button class="icon-btn" title="New Terminal (Ctrl+Shift+`)" aria-label="New Terminal" onclick={() => terms.create()}><Icon name="plus" /></button>
      <button class="icon-btn" title="Split Terminal" aria-label="Split Terminal" disabled={activeIsStart || !terms.active} onclick={() => terms.active && terms.create(terms.active)}><Icon name="split" /></button>
      <button class="icon-btn" title="Kill Terminal" aria-label="Kill Terminal" disabled={activeIsStart || !terms.active} onclick={() => terms.active && terms.kill(terms.active)}><Icon name="trash" /></button>
      <span class="sep"></span>
      <button class="icon-btn" title={maximized ? 'Restore Panel Size' : 'Maximize Panel'} aria-label="Maximize Panel" onclick={() => (maximized = !maximized)}><Icon name={maximized ? 'restore' : 'maximize'} /></button>
      <button
        class="icon-btn"
        title="Hide Panel (Ctrl+`)"
        aria-label="Hide Panel"
        onclick={() => {
          ws.panelOpen = false;
          maximized = false;
          ws.persist();
        }}><Icon name="close" /></button
      >
    </div>
  </header>

  <div class="content">
    <div class="views">
      <!-- flat keyed list so splitting/regrouping never remounts a terminal -->
      {#each terms.list as t (t.id)}
        {@const g = terms.groups.find((x) => x.includes(t.id)) ?? []}
        {@const shown = g === terms.activeGroup}
        <div class="tview" class:shown class:joined={shown && g.indexOf(t.id) > 0} style:order={g.indexOf(t.id)}>
          <TerminalView id={t.id} visible={shown && ws.panelOpen} {theme} {isAppShortcut} />
        </div>
      {/each}
      {#if terms.groups.length === 0}
        <div class="none">
          <button class="btn" onclick={() => terms.create()}>New Terminal</button>
        </div>
      {/if}
    </div>

    <ul class="list" aria-label="Terminals">
      {#each terms.groups as g (g.join(','))}
        {#each g as id, i (id)}
          <li>
            <button
              class="item"
              class:current={terms.active === id}
              class:child={i > 0}
              onclick={() => (terms.active = id)}
              ondblclick={() => renameTerm(id)}
              oncontextmenu={(e) => itemMenu(id, e)}
              title={id === 'start' ? 'start.sh — runs on every container start' : terms.title(id)}
            >
              {#if g.length > 1}<span class="tree">{i === 0 ? '┌' : i === g.length - 1 ? '└' : '├'}</span>{/if}
              {#if id === 'start'}
                <Icon name="play" size={14} />
                <span class="label">start.sh</span>
                <span class="state {terms.start?.state === 'exited' && terms.start.exitCode === 0 ? 'done' : (terms.start?.state ?? '')}"></span>
              {:else}
                <Icon name="terminal" size={14} />
                <span class="label">{terms.title(id)}</span>
              {/if}
            </button>
            {#if id !== 'start'}
              <button class="icon-btn kill" title="Kill Terminal" aria-label="Kill {terms.title(id)}" onclick={() => terms.kill(id)}><Icon name="trash" size={14} /></button>
            {/if}
          </li>
        {/each}
      {/each}
    </ul>
  </div>
</section>

<style>
  .panel {
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--side);
    min-height: 0;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: 35px;
    padding: 0 8px 0 16px;
    flex: none;
  }
  .title {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .icon-btn:disabled {
    opacity: 0.35;
    cursor: default;
    background: transparent;
  }
  .sep {
    width: 1px;
    height: 16px;
    margin: 0 4px;
    background: var(--border);
  }
  .content {
    flex: 1;
    display: flex;
    min-height: 0;
  }
  .views {
    flex: 1;
    min-width: 0;
    position: relative;
    display: flex;
  }
  .tview {
    position: absolute;
    inset: 0;
    display: flex;
    visibility: hidden;
  }
  .tview.shown {
    position: relative;
    inset: auto;
    flex: 1;
    min-width: 0;
    visibility: visible;
  }
  .tview.joined {
    border-left: 1px solid var(--border);
  }
  .none {
    height: 100%;
    display: grid;
    place-items: center;
  }
  .list {
    width: 170px;
    flex: none;
    margin: 0;
    padding: 0 0 8px;
    list-style: none;
    overflow-y: auto;
    border-left: 1px solid var(--border);
  }
  li {
    position: relative;
    display: flex;
    align-items: center;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 24px;
    padding: 0 30px 0 10px;
    border: 0;
    background: transparent;
    cursor: pointer;
    text-align: left;
    color: var(--muted);
  }
  .item:hover {
    background: var(--hover);
  }
  .item.current {
    background: var(--select);
    color: var(--fg);
  }
  .tree {
    font-family: var(--mono);
    opacity: 0.6;
    width: 10px;
  }
  .label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
  }
  .kill {
    position: absolute;
    right: 4px;
    visibility: hidden;
  }
  li:hover .kill,
  .kill:focus-visible {
    visibility: visible;
  }
  .state {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--muted);
    flex: none;
  }
  .state.running {
    background: var(--ok);
  }
  .state.waiting {
    background: var(--warn);
  }
  .state.exited {
    background: var(--danger);
  }
</style>
