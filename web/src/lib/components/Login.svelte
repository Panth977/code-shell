<script lang="ts">
  import { api } from '../api';
  import { errorText } from '../dialog.svelte';

  let { onlogin }: { onlogin: (user: string) => void } = $props();
  let user = $state('admin');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      const r = await api.login(user, password);
      onlogin(r.user);
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<div class="wrap">
  <form onsubmit={submit}>
    <div class="brand">
      <svg width="28" height="28" viewBox="0 0 16 16" aria-hidden="true"><rect width="16" height="16" rx="3" fill="var(--accent)" /><path d="M4 5l3 3-3 3M8.5 11H12" stroke="var(--accent-fg)" stroke-width="1.6" fill="none" stroke-linecap="round" stroke-linejoin="round" /></svg>
      <span>codeshell</span>
    </div>
    <label>
      <span class="section-title">Username</span>
      <input class="field" bind:value={user} autocomplete="username" required />
    </label>
    <label>
      <span class="section-title">Password</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="field" type="password" bind:value={password} autocomplete="current-password" autofocus required />
    </label>
    {#if error}<p class="err" role="alert">{error}</p>{/if}
    <button class="btn primary" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</button>
  </form>
</div>

<style>
  .wrap {
    height: 100%;
    display: grid;
    place-items: center;
    background: var(--side);
    padding: 16px;
  }
  form {
    width: min(340px, 100%);
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 28px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    font: 600 18px var(--mono);
    margin-bottom: 6px;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .err {
    margin: 0;
    color: var(--danger);
  }
  .btn {
    height: 32px;
  }
</style>
