<script lang="ts">
  import { goToNextChunk, goToPreviousChunk, MergeView } from '@codemirror/merge';
  import { EditorState, type Extension } from '@codemirror/state';
  import { EditorView } from '@codemirror/view';
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../api';
  import { baseExtensions, languageCompartment, loadLanguage } from '../cm';
  import { errorText } from '../dialog.svelte';
  import { git, isStaged, isUnstaged, isUntracked, sideLabel } from '../git.svelte';
  import { diffOfTab, ws } from '../workspace.svelte';
  import Icon from './Icon.svelte';

  let { tab, groupId, visible }: { tab: string; groupId: number; visible: boolean } = $props();

  const spec = untrack(() => diffOfTab(tab));
  const editable = spec?.r === 'work';
  const doc = spec && editable ? untrack(() => ws.doc(spec.p)) : null;

  let host = $state<HTMLDivElement>();
  let note = $state<string | null>(spec ? null : 'Invalid diff tab');
  let mv: MergeView | null = null;
  const langA = languageCompartment();
  const langB = languageCompartment();

  /** Text of a non-working-tree side; a string note instead when it cannot be shown. */
  async function fetchSide(ref: string, path: string): Promise<{ text: string } | { note: string }> {
    if (ref === 'deleted') return { text: '' };
    const s = await api.gitShow(path, ref);
    if (!s.exists) return { text: '' };
    if (s.binary) return { note: 'Binary file: no text diff.' };
    if (s.tooLarge) return { note: 'File too large to compare (over 8 MB).' };
    return { text: s.content ?? '' };
  }

  // what the sides were loaded for: refetch when the repo head or this file's state changes
  const sig = $derived.by(() => {
    if (!spec) return '';
    const r = git.repoOf(spec.p);
    const f = git.entry(spec.p);
    return `${r?.head}|${f?.x}${f?.y}`;
  });

  let building = false;
  async function build() {
    if (!spec || !host || mv || building) return;
    if (doc && (doc.loading || doc.error || doc.binary || doc.tooLarge)) {
      if (doc.error) note = doc.error;
      else if (doc.binary) note = 'Binary file: no text diff.';
      else if (doc.tooLarge) note = 'File too large to compare (over 8 MB).';
      return;
    }
    building = true;
    try {
      const a = await fetchSide(spec.l, spec.o ?? spec.p);
      const b = editable ? { text: doc!.text() } : await fetchSide(spec.r, spec.p);
      if ('note' in a || 'note' in b) {
        note = 'note' in a ? a.note : (b as { note: string }).note;
        return;
      }
      if (!host) return;
      const ro: Extension[] = [EditorState.readOnly.of(true), EditorView.editable.of(false)];
      const bExt: Extension[] = editable
        ? [
            EditorView.updateListener.of((u) => doc!.onUpdate(u)),
            EditorView.domEventHandlers({ focus: () => void (ws.activeGroupId = groupId) }),
          ]
        : ro;
      mv = new MergeView({
        parent: host,
        a: { doc: a.text, extensions: baseExtensions([langA.of([]), ...ro]) },
        b: { doc: b.text, extensions: baseExtensions([langB.of([]), ...bExt]) },
        orientation: 'a-b',
        revertControls: editable ? 'a-to-b' : undefined,
        highlightChanges: true,
        gutter: true,
        collapseUnchanged: { margin: 3, minSize: 6 },
      });
      if (doc) {
        doc.views.add(mv.b);
        doc.updateDirty(mv.b);
      }
      lastSig = sig;
      const view = mv;
      void loadLanguage(spec.p).then((ext) => {
        if (mv !== view) return;
        view.a.dispatch({ effects: langA.reconfigure(ext) });
        view.b.dispatch({ effects: langB.reconfigure(ext) });
      });
      // start at the first change
      requestAnimationFrame(() => mv === view && goToNextChunk(view.b));
    } catch (e) {
      note = errorText(e);
    } finally {
      building = false;
    }
  }

  $effect(() => {
    void host;
    void doc?.loading;
    untrack(() => void build());
  });

  // refresh the read-only sides after a commit / stage / checkout
  let lastSig = '';
  $effect(() => {
    const s = sig;
    if (!mv || !spec || s === lastSig) return;
    lastSig = s;
    const view = mv;
    void (async () => {
      const a = await fetchSide(spec.l, spec.o ?? spec.p).catch(() => null);
      if (a && 'text' in a && mv === view && view.a.state.doc.toString() !== a.text)
        view.a.dispatch({ changes: { from: 0, to: view.a.state.doc.length, insert: a.text } });
      if (!editable) {
        const b = await fetchSide(spec.r, spec.p).catch(() => null);
        if (b && 'text' in b && mv === view && view.b.state.doc.toString() !== b.text)
          view.b.dispatch({ changes: { from: 0, to: view.b.state.doc.length, insert: b.text } });
      }
    })();
  });

  $effect(() => {
    if (!visible || !mv) return;
    const v = mv;
    requestAnimationFrame(() => {
      v.a.requestMeasure();
      v.b.requestMeasure();
    });
  });

  onDestroy(() => {
    if (mv) {
      doc?.views.delete(mv.b);
      mv.destroy();
      mv = null;
    }
  });

  const entry = $derived(spec ? git.entry(spec.p) : undefined);

  function step(next: boolean) {
    if (!mv) return;
    (next ? goToNextChunk : goToPreviousChunk)(mv.b);
    mv.b.focus();
  }
</script>

<div class="diff" class:hidden={!visible}>
  {#if spec}
    <div class="bar">
      <span class="sides"><span class="side">{sideLabel(spec.l)}{spec.o ? ` · ${spec.o}` : ''}</span><Icon name="arrowRight" size={12} /><span class="side">{sideLabel(spec.r)}</span></span>
      <span class="path" title={spec.p}>{spec.p}</span>
      <span class="actions">
        <button class="icon-btn" title="Previous Change" aria-label="Previous Change" onclick={() => step(false)}><Icon name="arrowUp" /></button>
        <button class="icon-btn" title="Next Change" aria-label="Next Change" onclick={() => step(true)}><Icon name="arrowDown" /></button>
        {#if entry && spec.r === 'work' && isUnstaged(entry)}
          <button class="icon-btn" title="Stage File" aria-label="Stage File" onclick={() => git.stage([spec.p])}><Icon name="plus" /></button>
        {/if}
        {#if entry && spec.r === 'index' && isStaged(entry)}
          <button class="icon-btn" title="Unstage File" aria-label="Unstage File" onclick={() => git.unstage([spec.p])}><Icon name="minus" /></button>
        {/if}
        {#if entry && spec.r === 'work' && (isUnstaged(entry) || isUntracked(entry))}
          <button class="icon-btn" title="Discard Changes" aria-label="Discard Changes" onclick={() => git.discard([entry])}><Icon name="discard" /></button>
        {/if}
        <button class="icon-btn" title="Open File" aria-label="Open File" onclick={() => ws.open(spec.p, groupId)}><Icon name="file" /></button>
      </span>
    </div>
  {/if}
  {#if note}<div class="msg">{note}</div>{:else if doc?.loading}<div class="msg">Loading…</div>{/if}
  <div class="host" bind:this={host}></div>
</div>

<style>
  .diff {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
  }
  .hidden {
    visibility: hidden;
    pointer-events: none;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 28px;
    padding: 0 6px 0 12px;
    border-bottom: 1px solid var(--border);
    background: var(--bg);
    color: var(--muted);
    font-size: 12px;
    flex: none;
    white-space: nowrap;
  }
  .sides {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .side {
    color: var(--fg);
  }
  .path {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    direction: rtl;
    text-align: left;
  }
  .actions {
    display: flex;
    gap: 2px;
  }
  .host {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .host :global(.cm-mergeView) {
    flex: 1;
    min-width: 0;
  }
  .host :global(.cm-mergeViewEditor + .cm-mergeViewEditor),
  .host :global(.cm-merge-revert + .cm-mergeViewEditor) {
    border-left: 1px solid var(--border);
  }
  .host :global(.cm-editor.cm-focused) {
    outline: none;
  }
  .host :global(.cm-merge-a .cm-changedLine),
  .host :global(.cm-deletedChunk) {
    background-color: var(--git-del-bg);
  }
  .host :global(.cm-merge-b .cm-changedLine) {
    background-color: var(--git-ins-bg);
  }
  .host :global(.cm-merge-a .cm-changedText) {
    background: color-mix(in srgb, var(--git-deleted) 40%, transparent);
  }
  .host :global(.cm-merge-b .cm-changedText) {
    background: color-mix(in srgb, var(--git-added) 45%, transparent);
  }
  .host :global(.cm-merge-a .cm-changedLineGutter) {
    background: var(--git-deleted);
  }
  .host :global(.cm-merge-b .cm-changedLineGutter) {
    background: var(--git-added);
  }
  .host :global(.cm-collapsedLines) {
    color: var(--muted);
    background: var(--side);
    font-family: var(--sans);
    font-size: 12px;
  }
  .host :global(.cm-merge-revert) {
    background: var(--side);
  }
  .host :global(.cm-merge-revert button) {
    color: var(--muted);
  }
  .host :global(.cm-merge-revert button:hover) {
    color: var(--fg);
  }
  .msg {
    padding: 24px;
    color: var(--muted);
  }
</style>
