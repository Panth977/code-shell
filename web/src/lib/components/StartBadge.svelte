<script lang="ts">
  import { terms } from '../terminals.svelte';

  let { compact = false }: { compact?: boolean } = $props();
  let now = $state(Date.now());

  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(t);
  });

  function ago(ms: number) {
    const s = Math.max(0, Math.round((now - ms) / 1000));
    if (s < 60) return `${s}s`;
    if (s < 3600) return `${Math.floor(s / 60)}m`;
    if (s < 86400) return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
    return `${Math.floor(s / 86400)}d ${Math.floor((s % 86400) / 3600)}h`;
  }

  const info = $derived.by(() => {
    const st = terms.start;
    if (!st) return { cls: '', text: 'start.sh' };
    switch (st.state) {
      case 'running':
        return { cls: 'running', text: compact ? `start.sh running ${st.startedAt ? ago(st.startedAt) : ''}` : `running · pid ${st.pid} · up ${st.startedAt ? ago(st.startedAt) : '?'}${st.restarts ? ` · ${st.restarts} restarts` : ''}` };
      case 'waiting':
        return { cls: 'waiting', text: `exited ${st.exitCode} · restarting in ${st.nextRunAt ? Math.max(0, Math.ceil((st.nextRunAt - now) / 1000)) : '?'}s` };
      case 'exited':
        return { cls: st.exitCode === 0 ? 'done' : 'exited', text: `${compact ? 'start.sh ' : ''}exited (code ${st.exitCode})` };
      case 'stopped':
        return { cls: '', text: `${compact ? 'start.sh ' : ''}stopped` };
      case 'missing':
        return { cls: 'exited', text: 'no start.sh' };
    }
  });
</script>

<span class="badge {info.cls}" title="start.sh restart policy: {terms.start?.policy ?? '?'}"><span class="dot"></span>{info.text}</span>

<style>
  .badge {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: 12px;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--muted);
    flex: none;
  }
  .running .dot {
    background: var(--ok);
  }
  .waiting .dot {
    background: var(--warn);
  }
  .exited .dot {
    background: var(--danger);
  }
</style>
