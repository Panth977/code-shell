<script lang="ts">
  import { EditorState, Prec } from '@codemirror/state';
  import { EditorView } from '@codemirror/view';
  import { onDestroy } from 'svelte';
  import { baseExtensions, languageCompartment, loadLanguage } from '../cm';
  import { git } from '../git.svelte';
  import { gitGutter, setGitBase } from '../gitgutter';
  import { ws, type Doc } from '../workspace.svelte';

  let { doc, groupId, visible }: { doc: Doc; groupId: number; visible: boolean } = $props();

  let host = $state<HTMLDivElement>();
  let view: EditorView | null = null;
  const lang = languageCompartment();

  function cursor(v: EditorView) {
    const sel = v.state.selection.main;
    const line = v.state.doc.lineAt(sel.head);
    ws.cursor = { line: line.number, col: sel.head - line.from + 1, sel: Math.abs(sel.to - sel.from) };
  }

  $effect(() => {
    if (!host || view || doc.loading || doc.binary || doc.tooLarge || doc.error) return;
    const v = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: doc.text(),
        extensions: baseExtensions([
          lang.of([]),
          Prec.low(gitGutter(() => git.openFileDiff(doc.path, groupId))), // after the line numbers, next to the text
          EditorView.updateListener.of((u) => {
            doc.onUpdate(u);
            if (u.view.hasFocus && (u.selectionSet || u.docChanged || u.focusChanged)) cursor(u.view);
          }),
          EditorView.domEventHandlers({
            focus: (_e, v) => {
              ws.activeGroupId = groupId;
              cursor(v);
            },
          }),
        ]),
      }),
    });
    view = v;
    lastPath = doc.path;
    doc.views.add(v);
    doc.updateDirty(v);
    if (doc.gitBase !== null) v.dispatch({ effects: setGitBase.of(doc.gitBase) });
    void loadLanguage(doc.path).then((ext) => view === v && v.dispatch({ effects: lang.reconfigure(ext) }));
    if (visible && ws.activeGroupId === groupId) v.focus();
  });

  // focus/measure when this tab becomes the visible one in the active group
  $effect(() => {
    if (!visible || !view) return;
    const v = view;
    requestAnimationFrame(() => {
      v.requestMeasure();
      if (ws.activeGroupId === groupId && !document.querySelector('[role=dialog]')) v.focus();
      cursor(v);
    });
  });

  // the change gutter follows the file's text at HEAD
  $effect(() => {
    const base = doc.gitBase;
    view?.dispatch({ effects: setGitBase.of(base) });
  });

  // a renamed file may need a different language
  let lastPath = '';
  $effect(() => {
    const p = doc.path;
    if (!view || p === lastPath) return;
    lastPath = p;
    const v = view;
    void loadLanguage(p).then((ext) => view === v && v.dispatch({ effects: lang.reconfigure(ext) }));
  });

  onDestroy(() => {
    if (view) {
      doc.views.delete(view);
      view.destroy();
      view = null;
    }
  });
</script>

<div class="editor" class:hidden={!visible}>
  {#if doc.loading}
    <div class="msg">Loading…</div>
  {:else if doc.error}
    <div class="msg err">{doc.error}</div>
  {:else if doc.binary}
    <div class="msg">This file is binary and cannot be edited here.</div>
  {:else if doc.tooLarge}
    <div class="msg">This file is too large to open in the editor (over 8 MB).</div>
  {/if}
  <div class="host" bind:this={host}></div>
</div>

<style>
  .editor {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
  }
  .hidden {
    visibility: hidden;
    pointer-events: none;
  }
  .host {
    flex: 1;
    min-height: 0;
  }
  .host :global(.cm-editor) {
    height: 100%;
  }
  .host :global(.cm-editor.cm-focused) {
    outline: none;
  }
  .msg {
    padding: 24px;
    color: var(--muted);
  }
  .err {
    color: var(--danger);
  }
</style>
