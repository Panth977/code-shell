<script lang="ts">
  import { api } from '../api';
  import { ws } from '../workspace.svelte';

  let { open = $bindable(false) }: { open: boolean } = $props();

  let query = $state('');
  let results = $state<string[]>([]);
  let index = $state(0);
  let input = $state<HTMLInputElement>();
  let seq = 0;

  $effect(() => {
    if (!open) return;
    query = '';
    index = 0;
    queueMicrotask(() => input?.focus());
  });

  $effect(() => {
    if (!open) return;
    const q = query.trim();
    const mine = ++seq;
    const t = setTimeout(async () => {
      if (!q) {
        // recently opened tabs first
        results = [...new Set(ws.groups.flatMap((g) => g.tabs))].slice(0, 50);
        index = 0;
        return;
      }
      try {
        const r = await api.find(q);
        if (mine !== seq) return;
        results = rank(r, q.toLowerCase()).slice(0, 60);
        index = 0;
      } catch {
        results = [];
      }
    }, q ? 80 : 0);
    return () => clearTimeout(t);
  });

  // prefer matches in the file name, then shorter paths
  function rank(paths: string[], q: string) {
    const score = (p: string) => {
      const name = p.slice(p.lastIndexOf('/') + 1).toLowerCase();
      let s = p.length;
      if (name.startsWith(q)) s -= 1000;
      else if (name.includes(q)) s -= 500;
      else if (p.toLowerCase().includes(q)) s -= 200;
      return s;
    };
    return paths.sort((a, b) => score(a) - score(b));
  }

  function choose(p: string | undefined, side = false) {
    if (!p) return;
    open = false;
    if (side) {
      ws.split();
      ws.open(p);
    } else ws.open(p);
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      index = Math.min(index + 1, results.length - 1);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      index = Math.max(index - 1, 0);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      choose(results[index], e.metaKey || e.ctrlKey);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      open = false;
    }
  }

  $effect(() => {
    void index;
    document.querySelector('.qo .sel')?.scrollIntoView({ block: 'nearest' });
  });
</script>

{#if open}
  <!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
  <div class="backdrop" onclick={() => (open = false)}></div>
  <div class="qo" role="dialog" aria-label="Go to file">
    <input class="field" bind:this={input} bind:value={query} onkeydown={key} placeholder="Search files by name (Enter opens, {navigator.platform.includes('Mac') ? '⌘' : 'Ctrl+'}Enter opens to the side)" spellcheck="false" />
    <ul role="listbox">
      {#each results as p, i (p)}
        {@const slash = p.lastIndexOf('/')}
        <li role="option" aria-selected={i === index}>
          <button class:sel={i === index} onmousemove={() => (index = i)} onclick={() => choose(p)}>
            <span class="name">{p.slice(slash + 1)}</span>
            <span class="dir">{slash > 0 ? p.slice(0, slash) : ''}</span>
          </button>
        </li>
      {:else}
        <li class="empty">{query ? 'No matching files' : 'Type to search files'}</li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 80;
  }
  .qo {
    position: fixed;
    z-index: 81;
    top: 44px;
    left: 50%;
    transform: translateX(-50%);
    width: min(600px, calc(100vw - 32px));
    padding: 6px;
    background: var(--side);
    border: 1px solid var(--border);
    border-radius: 6px;
    box-shadow: 0 8px 28px rgb(0 0 0 / 0.4);
  }
  ul {
    list-style: none;
    margin: 6px 0 0;
    padding: 0;
    max-height: min(420px, 60vh);
    overflow-y: auto;
  }
  button {
    display: flex;
    align-items: baseline;
    gap: 8px;
    width: 100%;
    padding: 4px 8px;
    border: 0;
    border-radius: 4px;
    background: transparent;
    text-align: left;
    cursor: pointer;
    white-space: nowrap;
    overflow: hidden;
  }
  button.sel {
    background: var(--select);
  }
  .dir {
    color: var(--muted);
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .empty {
    padding: 8px;
    color: var(--muted);
  }
</style>
