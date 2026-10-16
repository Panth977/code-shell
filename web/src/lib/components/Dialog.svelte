<script lang="ts">
  import { dialog, toasts } from '../dialog.svelte';

  let value = $state('');
  let input = $state<HTMLInputElement>();
  let box = $state<HTMLDivElement>();

  $effect(() => {
    const d = dialog.current;
    if (!d) return;
    value = d.input?.value ?? '';
    queueMicrotask(() => {
      if (input) {
        input.focus();
        const sel = d.input?.select;
        if (sel) input.setSelectionRange(sel[0], sel[1]);
        else input.select();
      } else {
        box?.querySelector<HTMLButtonElement>('button.primary, button.danger')?.focus();
      }
    });
  });

  function pick(button: string) {
    dialog.current?.resolve({ button, value });
  }

  function onkey(e: KeyboardEvent) {
    if (!dialog.current) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      pick('cancel');
    } else if (e.key === 'Enter' && document.activeElement === input) {
      e.preventDefault();
      pick(dialog.current.buttons.find((b) => b.primary)?.value ?? 'ok');
    }
  }
</script>

<svelte:window onkeydown={onkey} />

{#if dialog.current}
  {@const d = dialog.current}
  <div class="overlay">
    <div class="dialog" role="dialog" aria-modal="true" aria-label={d.title} bind:this={box}>
      <h2>{d.title}</h2>
      {#if d.message}<p>{d.message}</p>{/if}
      {#if d.input}<input class="field" bind:this={input} bind:value placeholder={d.input.placeholder} spellcheck="false" />{/if}
      <div class="buttons">
        {#each d.buttons as b (b.value)}
          <button class="btn" class:primary={b.primary} class:danger={b.danger} onclick={() => pick(b.value)}>{b.label}</button>
        {/each}
      </div>
    </div>
  </div>
{/if}

<div class="toasts" aria-live="polite">
  {#each toasts as t (t.id)}
    <div class="toast" class:error={t.kind === 'error'}>{t.text}</div>
  {/each}
</div>

<style>
  .overlay {
    position: fixed;
    inset: 0;
    z-index: 100;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding: 12vh 16px 0;
    background: rgb(0 0 0 / 0.35);
  }
  .dialog {
    width: min(440px, 100%);
    padding: 16px;
    background: var(--side);
    border: 1px solid var(--border);
    border-radius: 6px;
    box-shadow: 0 10px 30px rgb(0 0 0 / 0.4);
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  h2 {
    margin: 0;
    font-size: 14px;
    font-weight: 600;
  }
  p {
    margin: 0;
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .toasts {
    position: fixed;
    right: 16px;
    bottom: 36px;
    z-index: 110;
    display: flex;
    flex-direction: column;
    gap: 8px;
    pointer-events: none;
  }
  .toast {
    max-width: 380px;
    padding: 8px 12px;
    background: var(--side);
    border: 1px solid var(--border);
    border-left: 3px solid var(--accent);
    border-radius: 4px;
    box-shadow: 0 4px 14px rgb(0 0 0 / 0.3);
    overflow-wrap: anywhere;
  }
  .toast.error {
    border-left-color: var(--danger);
  }
</style>
