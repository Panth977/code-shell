<script lang="ts">
  import { api, type GitCommit, type GitFile, type GitRepo } from '../api';
  import { errorText, toast } from '../dialog.svelte';
  import { git, isStaged, isUnstaged, isUntracked, markOf } from '../git.svelte';
  import { openMenu } from '../menu.svelte';
  import { diffTab, isMac, modKey, ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';

  // per repository UI state, keyed by repo root
  const messages = $state<Record<string, string>>({});
  const amend = $state<Record<string, boolean>>({});
  const closed = $state<Record<string, boolean>>({}); // `${root}:${section}` → collapsed
  const logs = $state<Record<string, { head: string; commits: GitCommit[]; more: boolean; loading: boolean }>>({});
  const commitFiles = $state<Record<string, GitFile[] | 'loading'>>({});

  const base = (p: string) => p.replace(/\/$/, '').split('/').pop() ?? p;
  const dirOf = (p: string) => {
    const c = p.replace(/\/$/, '');
    return c.includes('/') ? c.slice(0, c.lastIndexOf('/')) : '';
  };
  const repoName = (r: GitRepo) => (r.root ? r.root : 'workspace');
  const toggle = (k: string) => (closed[k] = !closed[k]);

  function sections(r: GitRepo) {
    return {
      conflicts: r.files.filter((f) => f.conflict),
      staged: r.files.filter(isStaged),
      changes: r.files.filter((f) => !f.conflict && isUnstaged(f)),
    };
  }

  // --- history ----------------------------------------------------------------
  async function loadLog(r: GitRepo, more = false) {
    const cur = logs[r.root];
    const skip = more && cur ? cur.commits.length : 0;
    logs[r.root] = { head: r.head, commits: more && cur ? cur.commits : [], more: false, loading: true };
    try {
      const page = await api.gitLog(r.root, 30, skip);
      const l = logs[r.root];
      l.commits = [...l.commits, ...page];
      l.more = page.length === 30;
    } catch (e) {
      toast(`History: ${errorText(e)}`, 'error');
    } finally {
      logs[r.root].loading = false;
    }
  }

  // (re)load history when a repo's head moves and its history section is open
  $effect(() => {
    for (const r of git.repos) {
      if (closed[`${r.root}:history`] ?? true) continue;
      const l = logs[r.root];
      if (!l || (l.head !== r.head && !l.loading)) void loadLog(r);
    }
  });

  async function toggleCommit(r: GitRepo, c: GitCommit) {
    const k = `${r.root}@${c.sha}`;
    if (commitFiles[k]) {
      delete commitFiles[k];
      return;
    }
    commitFiles[k] = 'loading';
    try {
      commitFiles[k] = (await api.gitCommitFiles(r.root, c.sha)).files;
    } catch (e) {
      delete commitFiles[k];
      toast(errorText(e), 'error');
    }
  }

  function openCommitFile(c: GitCommit, f: GitFile) {
    ws.open(diffTab({ p: f.path, l: `${c.sha}^`, r: c.sha, o: f.orig }));
  }

  function when(t: number) {
    const s = Date.now() / 1000 - t;
    if (s < 60) return 'just now';
    if (s < 3600) return `${Math.floor(s / 60)}m ago`;
    if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
    if (s < 86400 * 30) return `${Math.floor(s / 86400)}d ago`;
    return new Date(t * 1000).toLocaleDateString();
  }

  // --- actions ------------------------------------------------------------------
  async function commit(r: GitRepo) {
    const msg = (messages[r.root] ?? '').trim();
    if (!msg && !amend[r.root]) {
      toast('Write a commit message first');
      return;
    }
    if (await git.commit(r, msg, !!amend[r.root])) {
      messages[r.root] = '';
      amend[r.root] = false;
    }
  }

  function keydown(r: GitRepo, e: KeyboardEvent) {
    if (e.key === 'Enter' && (isMac ? e.metaKey : e.ctrlKey)) {
      e.preventDefault();
      void commit(r);
    }
  }

  function fileMenu(f: GitFile, staged: boolean, e: MouseEvent) {
    const p = f.path.replace(/\/$/, '');
    openMenu(e, [
      { label: 'Open Changes', disabled: isUntracked(f) && f.path.endsWith('/'), action: () => git.openDiff(f, staged ? 'x' : 'y') },
      { label: 'Open File', disabled: f.path.endsWith('/') || (staged ? f.x : f.y) === 'D', action: () => ws.open(p) },
      { separator: true },
      staged ? { label: 'Unstage Changes', action: () => git.unstage([p]) } : { label: 'Stage Changes', action: () => git.stage([p]) },
      { label: 'Discard Changes…', danger: true, disabled: staged, action: () => git.discard([f]) },
      { separator: true },
      { label: 'Copy Path', action: () => navigator.clipboard?.writeText(p) },
    ]);
  }

  function open(f: GitFile, staged: boolean) {
    if (f.path.endsWith('/')) {
      // an untracked folder: show it in the explorer
      ws.sideView = 'files';
      return;
    }
    git.openDiff(f, staged ? 'x' : 'y');
  }
</script>

{#snippet fileRow(f: GitFile, staged: boolean)}
  {@const m = markOf(f, staged ? 'x' : f.conflict ? undefined : 'y')}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="row file" role="button" tabindex="0" title="{f.path} · {m.title}{f.orig ? ` (from ${f.orig})` : ''}" onclick={() => open(f, staged)} onkeydown={(e) => e.key === 'Enter' && open(f, staged)} oncontextmenu={(e) => fileMenu(f, staged, e)}>
    <span class="fname" class:deleted={m.kind === 'deleted'} style:color="var(--git-fg-{m.kind})">{base(f.path)}{f.path.endsWith('/') ? '/' : ''}</span>
    <span class="fdir">{dirOf(f.path)}</span>
    <span class="hover-actions">
      {#if !f.path.endsWith('/') && (staged ? f.x : f.y) !== 'D'}
        <button class="icon-btn" title="Open File" aria-label="Open File" onclick={(e) => (e.stopPropagation(), ws.open(f.path))}><Icon name="file" size={14} /></button>
      {/if}
      {#if staged}
        <button class="icon-btn" title="Unstage Changes" aria-label="Unstage Changes" onclick={(e) => (e.stopPropagation(), git.unstage([f.path]))}><Icon name="minus" size={14} /></button>
      {:else}
        <button class="icon-btn" title="Discard Changes" aria-label="Discard Changes" onclick={(e) => (e.stopPropagation(), git.discard([f]))}><Icon name="discard" size={14} /></button>
        <button class="icon-btn" title="Stage Changes" aria-label="Stage Changes" onclick={(e) => (e.stopPropagation(), git.stage([f.path]))}><Icon name="plus" size={14} /></button>
      {/if}
    </span>
    <span class="letter" style:color="var(--git-fg-{m.kind})">{m.letter}</span>
  </div>
{/snippet}

{#snippet sectionHead(key: string, title: string, count: number, actions?: import('svelte').Snippet)}
  <div class="row sec">
    <button class="sec-toggle" onclick={() => toggle(key)} aria-expanded={!closed[key]}>
      <Icon name={closed[key] ? 'chevronRight' : 'chevronDown'} size={14} />
      <span>{title}</span>
    </button>
    {#if actions}<span class="hover-actions">{@render actions()}</span>{/if}
    <span class="count">{count}</span>
  </div>
{/snippet}

<div class="scm">
  {#if !git.available}
    <p class="empty">git is not installed in this container.</p>
  {:else if git.loaded && git.repos.length === 0}
    <p class="empty">No git repository in the workspace. Run <code>git init</code> or <code>git clone</code> in a terminal, then refresh.</p>
    <p class="empty"><button class="btn" onclick={() => git.refresh(true)}>Refresh</button></p>
  {/if}

  {#each git.repos as r (r.root)}
    {@const s = sections(r)}
    {@const multi = git.repos.length > 1}
    {@const rk = `${r.root}:repo`}
    <section class="repo">
      <div class="repo-head" class:multi>
        {#if multi}
          <button class="sec-toggle" onclick={() => toggle(rk)} aria-expanded={!closed[rk]}>
            <Icon name={closed[rk] ? 'chevronRight' : 'chevronDown'} size={14} />
            <span class="repo-name" title={r.root || 'workspace root'}>{repoName(r)}</span>
          </button>
        {/if}
        <span class="branch" title={r.upstream ? `tracking ${r.upstream}` : 'no upstream'}>
          <Icon name="git" size={13} />{r.branch || (r.head ? r.head.slice(0, 7) : 'no commits yet')}
          {#if r.ahead || r.behind}<span class="ab" title="{r.behind} to pull, {r.ahead} to push">↓{r.behind} ↑{r.ahead}</span>{/if}
        </span>
        <span class="repo-actions">
          <button class="icon-btn" title="Refresh" aria-label="Refresh" onclick={() => git.refresh(true)}><Icon name="refresh" size={14} /></button>
          <button class="icon-btn" title="Pull (fast-forward only)" aria-label="Pull" disabled={!!git.busy} onclick={() => git.remote('pull', r)}><Icon name="arrowDown" size={14} /></button>
          <button class="icon-btn" title="Push" aria-label="Push" disabled={!!git.busy} onclick={() => git.remote('push', r)}><Icon name="arrowUp" size={14} /></button>
          <button class="icon-btn" title="Fetch" aria-label="Fetch" disabled={!!git.busy} onclick={() => git.remote('fetch', r)}><Icon name="sync" size={14} /></button>
        </span>
      </div>
      {#if r.error}<p class="error">{r.error}</p>{/if}

      {#if !closed[rk]}
        <div class="commit-box">
          <textarea
            rows="2"
            placeholder="Message ({modKey}Enter to commit{r.branch ? ` on ${r.branch}` : ''})"
            bind:value={messages[r.root]}
            onkeydown={(e) => keydown(r, e)}
          ></textarea>
          <div class="commit-row">
            <button class="btn primary" disabled={!!git.busy} onclick={() => commit(r)}>
              <Icon name="check" size={14} />{git.busy === 'Commit' ? 'Committing…' : amend[r.root] ? 'Amend' : s.staged.length ? 'Commit' : 'Commit All'}
            </button>
            <label class="amend" title="Replace the last commit with the staged changes (and this message, if any)"><input type="checkbox" bind:checked={amend[r.root]} /> Amend</label>
          </div>
        </div>

        {#if s.conflicts.length}
          {@render sectionHead(`${r.root}:conflicts`, 'Merge Changes', s.conflicts.length)}
          {#if !closed[`${r.root}:conflicts`]}{#each s.conflicts as f (f.path)}{@render fileRow(f, false)}{/each}{/if}
        {/if}

        {#if s.staged.length}
          {#snippet stagedActions()}
            <button class="icon-btn" title="Unstage All" aria-label="Unstage All" onclick={() => git.unstage(s.staged.map((f) => f.path))}><Icon name="minus" size={14} /></button>
          {/snippet}
          {@render sectionHead(`${r.root}:staged`, 'Staged Changes', s.staged.length, stagedActions)}
          {#if !closed[`${r.root}:staged`]}{#each s.staged as f ('s:' + f.path)}{@render fileRow(f, true)}{/each}{/if}
        {/if}

        {#snippet changeActions()}
          <button class="icon-btn" title="Discard All Changes" aria-label="Discard All Changes" disabled={!s.changes.length} onclick={() => git.discard(s.changes)}><Icon name="discard" size={14} /></button>
          <button class="icon-btn" title="Stage All Changes" aria-label="Stage All Changes" disabled={!s.changes.length} onclick={() => git.stage(s.changes.map((f) => f.path))}><Icon name="plus" size={14} /></button>
        {/snippet}
        {@render sectionHead(`${r.root}:changes`, 'Changes', s.changes.length, changeActions)}
        {#if !closed[`${r.root}:changes`]}
          {#each s.changes as f ('c:' + f.path)}{@render fileRow(f, false)}{/each}
          {#if !s.changes.length}<p class="none">No changes in the working tree.</p>{/if}
          {#if r.truncated}<p class="none">Showing the first 5000 changes.</p>{/if}
        {/if}

        {@const hk = `${r.root}:history`}
        {@const l = logs[r.root]}
        <div class="row sec">
          <button class="sec-toggle" onclick={() => (closed[hk] = !(closed[hk] ?? true))} aria-expanded={!(closed[hk] ?? true)}>
            <Icon name={(closed[hk] ?? true) ? 'chevronRight' : 'chevronDown'} size={14} />
            <span>Commits</span>
          </button>
        </div>
        {#if !(closed[hk] ?? true)}
          {#if l}
            {#each l.commits as c (c.sha)}
              {@const ck = `${r.root}@${c.sha}`}
              {@const cf = commitFiles[ck]}
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div class="row commit" role="button" tabindex="0" title="{c.subject}\n{c.short} · {c.author} <{c.email}> · {new Date(c.time * 1000).toLocaleString()}{c.refs ? `\n${c.refs}` : ''}" onclick={() => toggleCommit(r, c)} onkeydown={(e) => e.key === 'Enter' && toggleCommit(r, c)}>
                <Icon name={cf ? 'chevronDown' : 'chevronRight'} size={12} />
                <span class="csubj">{c.subject}</span>
                {#if c.refs}<span class="refs">{c.refs.replace('HEAD -> ', '')}</span>{/if}
                <span class="cmeta">{when(c.time)}</span>
              </div>
              {#if cf === 'loading'}
                <p class="none indent">Loading…</p>
              {:else if cf}
                <p class="cinfo indent">{c.short} · {c.author}</p>
                {#each cf as f (f.path)}
                  {@const m = markOf(f, 'x')}
                  <!-- svelte-ignore a11y_no_static_element_interactions -->
                  <div class="row file indent" role="button" tabindex="0" title="{f.path} · {m.title.replace(' (staged)', '')}" onclick={() => openCommitFile(c, f)} onkeydown={(e) => e.key === 'Enter' && openCommitFile(c, f)}>
                    <span class="fname" class:deleted={m.kind === 'deleted'} style:color="var(--git-fg-{m.kind})">{base(f.path)}</span>
                    <span class="fdir">{dirOf(f.path)}</span>
                    <span class="letter" style:color="var(--git-fg-{m.kind})">{m.letter}</span>
                  </div>
                {/each}
              {/if}
            {/each}
            {#if l.loading}<p class="none">Loading…</p>{:else if !l.commits.length}<p class="none">No commits yet.</p>{/if}
            {#if l.more && !l.loading}<p class="none"><button class="link" onclick={() => loadLog(r, true)}>Load more…</button></p>{/if}
          {/if}
        {/if}
      {/if}
    </section>
  {/each}
</div>

<style>
  .scm {
    flex: 1;
    overflow: auto;
    padding-bottom: 12px;
  }
  .empty {
    margin: 12px 16px;
    color: var(--muted);
    line-height: 1.5;
  }
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  .repo + .repo {
    border-top: 1px solid var(--border);
  }
  .repo-head {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 8px 0 16px;
  }
  .repo-head.multi {
    padding-left: 4px;
  }
  .repo-name {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .branch {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--muted);
    font-size: 12px;
    white-space: nowrap;
    overflow: hidden;
    min-width: 0;
    flex: 1;
  }
  .ab {
    margin-left: 4px;
  }
  .repo-actions {
    display: flex;
    gap: 1px;
    flex: none;
  }
  .icon-btn:disabled {
    opacity: 0.35;
    cursor: default;
  }
  .error {
    margin: 4px 16px;
    color: var(--danger);
    font-size: 12px;
    white-space: pre-wrap;
  }
  .commit-box {
    padding: 4px 12px 8px 16px;
  }
  textarea {
    display: block;
    width: 100%;
    resize: vertical;
    min-height: 44px;
    padding: 5px 8px;
    border: 1px solid var(--border);
    border-radius: 3px;
    background: var(--bg);
    color: var(--fg);
    font: inherit;
  }
  textarea:focus {
    outline: none;
    border-color: var(--accent);
  }
  .commit-row {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 6px;
  }
  .commit-row .btn {
    flex: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
  }
  .amend {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--muted);
    font-size: 12px;
    cursor: pointer;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 22px;
    padding: 0 8px 0 16px;
    white-space: nowrap;
    cursor: pointer;
  }
  .row:hover {
    background: var(--hover);
  }
  .row:focus-visible {
    outline: 1px solid var(--accent);
    outline-offset: -1px;
  }
  .row.sec {
    padding-left: 4px;
    cursor: default;
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.02em;
  }
  .sec-toggle {
    display: flex;
    align-items: center;
    gap: 2px;
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    background: transparent;
    cursor: pointer;
    text-align: left;
    font: inherit;
  }
  .count {
    min-width: 18px;
    padding: 0 5px;
    border-radius: 9px;
    background: var(--hover);
    color: var(--fg);
    font-size: 11px;
    text-align: center;
    font-weight: 400;
  }
  .row.file {
    padding-left: 28px;
  }
  .fname {
    flex: none;
    max-width: 70%;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .fname.deleted {
    text-decoration: line-through;
  }
  .fdir {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--muted);
    font-size: 12px;
  }
  .letter {
    width: 14px;
    text-align: center;
    font-size: 11px;
    font-weight: 600;
    flex: none;
  }
  .hover-actions {
    display: none;
    gap: 1px;
    flex: none;
  }
  .row:hover .hover-actions,
  .row:focus-within .hover-actions {
    display: flex;
  }
  .hover-actions .icon-btn {
    width: 22px;
    height: 20px;
  }
  .none {
    margin: 2px 16px 4px 28px;
    color: var(--muted);
    font-size: 12px;
  }
  .row.commit {
    padding-left: 12px;
  }
  .csubj {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .refs {
    max-width: 40%;
    overflow: hidden;
    text-overflow: ellipsis;
    padding: 0 5px;
    border-radius: 3px;
    background: color-mix(in srgb, var(--accent) 25%, transparent);
    font-size: 11px;
  }
  .cmeta {
    color: var(--muted);
    font-size: 11px;
    flex: none;
  }
  .cinfo {
    margin: 2px 16px 2px 40px;
    color: var(--muted);
    font-size: 11px;
    font-family: var(--mono);
  }
  .row.file.indent {
    padding-left: 40px;
  }
  .none.indent {
    margin-left: 40px;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    cursor: pointer;
    font: inherit;
  }
</style>
