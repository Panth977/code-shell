<script lang="ts">
  import { languageName } from '../cm';
  import { ws } from '../workspace.svelte';

  const doc = $derived(ws.activePath ? ws.docs.get(ws.activePath) : undefined);
</script>

<footer>
  <span class="left">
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
  .left span:first-child {
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
