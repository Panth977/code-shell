// Change gutter: marks lines added, modified or deleted since HEAD, next to the
// line numbers, and keeps them current while you type.
import { diff } from '@codemirror/merge';
import { RangeSetBuilder, StateEffect, StateField, type Extension, type Text } from '@codemirror/state';
import { EditorView, gutter, GutterMarker } from '@codemirror/view';

/** Set the text to compare against (null: the file is not tracked, no marks). */
export const setGitBase = StateEffect.define<string | null>();

/** A changed run of lines: [fromA, toA) in the base, [fromB, toB) in the editor (0-based line numbers). */
export interface LineChange {
  fromA: number;
  toA: number;
  fromB: number;
  toB: number;
}

interface BaseState {
  base: string[] | null;
  changes: LineChange[];
}

/**
 * Line-level diff, like `git diff`: every distinct line becomes one character, and
 * the character diff of the two strings is the line diff.
 */
export function lineDiff(a: readonly string[], b: readonly string[]): LineChange[] {
  const ids = new Map<string, number>();
  const enc = (lines: readonly string[]) => {
    let out = '';
    for (const l of lines) {
      let id = ids.get(l);
      if (id === undefined) ids.set(l, (id = ids.size));
      out += String.fromCodePoint(id + (id >= 0xd800 ? 0x800 : 0)); // skip the surrogate range
    }
    return out;
  };
  const sa = enc(a);
  const sb = enc(b);
  // positions are UTF-16 offsets; map them back to line indexes
  const index = (s: string) => {
    const at: number[] = [];
    let line = 0;
    for (let i = 0; i < s.length; ) {
      at[i] = line++;
      i += s.codePointAt(i)! > 0xffff ? 2 : 1;
    }
    at[s.length] = line;
    return at;
  };
  const ia = index(sa);
  const ib = index(sb);
  return diff(sa, sb, { timeout: 100 }).map((c) => ({ fromA: ia[c.fromA], toA: ia[c.toA], fromB: ib[c.fromB], toB: ib[c.toB] }));
}

const lines = (t: Text) => t.toJSON();

const baseField = StateField.define<BaseState>({
  create: () => ({ base: null, changes: [] }),
  update(v, tr) {
    for (const e of tr.effects)
      if (e.is(setGitBase)) {
        const base = e.value === null ? null : e.value.split(/\r\n?|\n/);
        return { base, changes: base ? lineDiff(base, lines(tr.newDoc)) : [] };
      }
    if (tr.docChanged && v.base) return { base: v.base, changes: lineDiff(v.base, lines(tr.newDoc)) };
    return v;
  },
});

class ChangeMarker extends GutterMarker {
  constructor(readonly kind: 'added' | 'modified' | 'deleted') {
    super();
  }
  eq(o: ChangeMarker) {
    return o.kind === this.kind;
  }
  toDOM() {
    const el = document.createElement('div');
    el.className = `cm-git-${this.kind}`;
    el.title = { added: 'Added line', modified: 'Changed line', deleted: 'Lines deleted here' }[this.kind] + ' (click to compare with HEAD)';
    return el;
  }
}
const added = new ChangeMarker('added');
const modified = new ChangeMarker('modified');
const deleted = new ChangeMarker('deleted');

/** The changed lines of an editor that has the change gutter (empty otherwise). */
export function gitChanges(view: EditorView): readonly LineChange[] {
  return view.state.field(baseField, false)?.changes ?? [];
}

/** Gutter marker per editor line number (1-based). */
function markersByLine(changes: readonly LineChange[], lineCount: number): Map<number, ChangeMarker> {
  const m = new Map<number, ChangeMarker>();
  for (const c of changes) {
    if (c.fromB === c.toB) {
      // lines removed: mark the line after the gap (or the last line)
      const n = Math.min(Math.max(c.fromB + 1, 1), lineCount);
      if (!m.has(n)) m.set(n, deleted);
      continue;
    }
    const kind = c.fromA === c.toA ? added : modified;
    for (let n = c.fromB + 1; n <= c.toB; n++) m.set(n, kind);
  }
  return m;
}

/** The change gutter; `onClick` runs when a marker is clicked (open the diff). */
export function gitGutter(onClick: () => void): Extension {
  return [
    baseField,
    gutter({
      class: 'cm-git-gutter',
      markers(view) {
        const doc = view.state.doc;
        const byLine = markersByLine(view.state.field(baseField).changes, doc.lines);
        const b = new RangeSetBuilder<GutterMarker>();
        for (const n of [...byLine.keys()].sort((x, y) => x - y)) {
          const l = doc.line(n);
          b.add(l.from, l.from, byLine.get(n)!);
        }
        return b.finish();
      },
      domEventHandlers: {
        mousedown(view, line) {
          const doc = view.state.doc;
          const hit = markersByLine(view.state.field(baseField).changes, doc.lines).has(doc.lineAt(line.from).number);
          if (hit) onClick();
          return hit;
        },
      },
    }),
    EditorView.theme({
      '.cm-git-gutter': { width: '4px', paddingLeft: '2px' },
      '.cm-git-gutter .cm-gutterElement': { padding: '0', cursor: 'pointer' },
      '.cm-git-added, .cm-git-modified': { width: '3px', height: '100%' },
      '.cm-git-added': { background: 'var(--git-added)' },
      '.cm-git-modified': { background: 'var(--git-modified)' },
      '.cm-git-deleted': {
        width: '0',
        height: '0',
        borderTop: '4px solid transparent',
        borderBottom: '4px solid transparent',
        borderLeft: '5px solid var(--git-deleted)',
        marginTop: '-4px',
      },
    }),
  ];
}
