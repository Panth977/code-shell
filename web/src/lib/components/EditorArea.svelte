<script lang="ts">
  import { startDrag } from '../drag';
  import { ws } from '../workspace.svelte';
  import type { Theme } from '../themes';
  import EditorGroup from './EditorGroup.svelte';

  let { theme, isAppShortcut }: { theme: Theme; isAppShortcut: (e: KeyboardEvent) => boolean } = $props();

  let area = $state<HTMLDivElement>();

  function resize(i: number, e: PointerEvent) {
    const total = area!.clientWidth;
    const a = ws.groupSizes[i];
    const b = ws.groupSizes[i + 1];
    const min = 160 / total;
    startDrag(
      e,
      'x',
      (dx) => {
        const d = Math.max(min - a, Math.min(b - min, dx / total));
        ws.groupSizes[i] = a + d;
        ws.groupSizes[i + 1] = b - d;
      },
      () => ws.persist(),
    );
  }
</script>

<div class="area" bind:this={area}>
  {#each ws.groups as g, i (g.id)}
    {#if i > 0}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="resizer-x" onpointerdown={(e) => resize(i - 1, e)}></div>
    {/if}
    <div class="slot" style:flex-grow={ws.groupSizes[i] ?? 1}>
      <EditorGroup group={g} {theme} {isAppShortcut} />
    </div>
  {/each}
</div>

<style>
  .area {
    display: flex;
    height: 100%;
    min-height: 0;
    min-width: 0;
  }
  .slot {
    flex-basis: 0;
    min-width: 0;
  }
</style>
