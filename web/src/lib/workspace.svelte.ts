// Editor workspace: open documents, editor groups (split panes) and layout.
// A document opened in two groups has one EditorView per group; edits are
// mirrored between them so both always show the same text.
import { Annotation, Transaction } from '@codemirror/state';
import type { EditorView, ViewUpdate } from '@codemirror/view';
import { SvelteMap } from 'svelte/reactivity';
import { api, ApiError } from './api';
import { choose, errorText, toast } from './dialog.svelte';

const remote = Annotation.define<boolean>();

/** Editor tabs are file paths, or `term:<id>` for a terminal moved into the editor area. */
export const TERM_TAB = 'term:';
export const isTermTab = (p: string) => p.startsWith(TERM_TAB);
export const termTab = (id: string) => TERM_TAB + id;
export const termOfTab = (p: string) => p.slice(TERM_TAB.length);

/**
 * `diff:<json>` tabs compare a file between two versions. A side is 'HEAD', a commit sha (`<sha>^` for its parent),
 * 'index' (staged), 'work' (the file on disk, editable) or 'deleted' (empty: the file is gone from disk). `o` is the left side's path when the file was renamed.
 */
export interface DiffSpec {
  p: string;
  l: string;
  r: string;
  o?: string;
}
export const DIFF_TAB = 'diff:';
export const isDiffTab = (p: string) => p.startsWith(DIFF_TAB);
export const diffTab = (s: DiffSpec) => DIFF_TAB + JSON.stringify(s.o ? { p: s.p, l: s.l, r: s.r, o: s.o } : { p: s.p, l: s.l, r: s.r });
export function diffOfTab(p: string): DiffSpec | null {
  try {
    const s = JSON.parse(p.slice(DIFF_TAB.length));
    return typeof s?.p === 'string' && typeof s.l === 'string' && typeof s.r === 'string' ? s : null;
  } catch {
    return null;
  }
}
/** The file a tab edits: the path for a file tab, the file of an editable diff, else null. */
export function docPathOfTab(p: string): string | null {
  if (isTermTab(p)) return null;
  if (!isDiffTab(p)) return p;
  const d = diffOfTab(p);
  return d && d.r === 'work' ? d.p : null;
}
/** The file a tab is about (also for read-only diffs). */
export function filePathOfTab(p: string): string | null {
  if (isTermTab(p)) return null;
  return isDiffTab(p) ? (diffOfTab(p)?.p ?? null) : p;
}

export class Doc {
  path = $state('');
  loading = $state(true);
  error = $state<string | null>(null);
  binary = $state(false);
  tooLarge = $state(false);
  dirty = $state(false);
  saving = $state(false);
  /** The file's text at HEAD for the change gutter; null = not tracked by git (no gutter). */
  gitBase = $state<string | null>(null);
  gitSig = ''; // what gitBase was loaded for (repo head + tracked)
  saved = ''; // text as last loaded/saved
  version = '';
  views = new Set<EditorView>();

  constructor(path: string) {
    this.path = path;
  }

  /** Current text (from a live view if any, else the saved text). */
  text(): string {
    const v = this.views.values().next().value;
    return v ? v.state.doc.toString() : this.saved;
  }

  updateDirty(view: EditorView) {
    const d = view.state.doc;
    this.dirty = d.length !== this.saved.length || d.toString() !== this.saved;
  }

  /** Mirror a local change into the doc's other views. */
  onUpdate(u: ViewUpdate) {
    if (!u.docChanged) return;
    const isRemote = u.transactions.some((tr: Transaction) => tr.annotation(remote));
    if (!isRemote) {
      for (const other of this.views) {
        if (other !== u.view) other.dispatch({ changes: u.changes, annotations: remote.of(true) });
      }
    }
    this.updateDirty(u.view);
  }

  /** Replace the text in every view (e.g. reload from disk). */
  replaceAll(text: string) {
    for (const v of this.views) {
      if (v.state.doc.toString() === text) continue;
      v.dispatch({ changes: { from: 0, to: v.state.doc.length, insert: text }, annotations: [remote.of(true), Transaction.addToHistory.of(false)] });
    }
  }
}

export class Group {
  id: number;
  tabs = $state<string[]>([]);
  active = $state<string | null>(null);
  constructor(id: number) {
    this.id = id;
  }
}

interface Persisted {
  groups: { tabs: string[]; active: string | null }[];
  activeGroup: number;
  sizes: number[];
  expanded: string[];
  sidebar: number;
  panel: number;
  panelOpen: boolean;
  sidebarOpen: boolean;
  sideView?: 'files' | 'git';
}

const KEY = 'codeshell.layout';

class Workspace {
  docs = new SvelteMap<string, Doc>();
  groups = $state<Group[]>([]);
  activeGroupId = $state(0);
  groupSizes = $state<number[]>([]); // fractions, sum 1
  expanded = $state<Record<string, boolean>>({ '': true });
  sidebarWidth = $state(260);
  panelHeight = $state(280);
  panelOpen = $state(true);
  sidebarOpen = $state(true);
  sideView = $state<'files' | 'git'>('files');
  cursor = $state({ line: 1, col: 1, sel: 0 });
  treeVersion = $state(0); // bump to make the file tree refetch
  private nextGroup = 1;
  /** Set by the terminals store: a terminal tab left the editor area. */
  onTermTabClosed: (id: string) => void = () => {};
  /** Set by the git store: a file was saved or reloaded, so git status may have changed. */
  onDiskChange: () => void = () => {};

  constructor() {
    this.restore();
    if (this.groups.length === 0) this.groups = [new Group(this.nextGroup++)];
    if (!this.groups.some((g) => g.id === this.activeGroupId)) this.activeGroupId = this.groups[0].id;
    this.normalizeSizes();
  }

  get activeGroup(): Group {
    return this.groups.find((g) => g.id === this.activeGroupId) ?? this.groups[0];
  }

  get activePath(): string | null {
    return this.activeGroup?.active ?? null;
  }

  /** The document behind the active tab (a file, or the editable side of a diff). */
  get activeDoc(): Doc | undefined {
    const p = this.activePath && docPathOfTab(this.activePath);
    return p ? this.docs.get(p) : undefined;
  }

  doc(path: string): Doc {
    let d = this.docs.get(path);
    if (!d) {
      d = new Doc(path);
      this.docs.set(path, d);
      void this.load(d);
    }
    return d;
  }

  private async load(d: Doc) {
    try {
      const f = await api.read(d.path);
      d.version = f.version;
      d.binary = !!f.binary;
      d.tooLarge = !!f.tooLarge;
      d.saved = f.content ?? '';
      d.replaceAll(d.saved);
      d.dirty = false;
    } catch (e) {
      d.error = errorText(e);
    } finally {
      d.loading = false;
      this.onDiskChange(); // lets git load the change-gutter base
    }
  }

  open(path: string, groupId = this.activeGroupId, focus = true) {
    const g = this.groups.find((x) => x.id === groupId) ?? this.activeGroup;
    if (isTermTab(path)) {
      // a terminal lives in one place only
      for (const o of this.groups) if (o !== g && o.tabs.includes(path)) this.dropTab(o, path);
    } else {
      const dp = docPathOfTab(path);
      if (dp) this.doc(dp);
    }
    if (!g.tabs.includes(path)) {
      const at = g.active ? g.tabs.indexOf(g.active) + 1 : g.tabs.length;
      g.tabs.splice(at, 0, path);
    }
    g.active = path;
    if (focus) this.activeGroupId = g.id;
    this.persist();
  }

  /** How many tabs (files and editable diffs) show this file. */
  private openCount(path: string) {
    let n = 0;
    for (const g of this.groups) for (const t of g.tabs) if (docPathOfTab(t) === path) n++;
    return n;
  }

  async close(path: string, groupId: number, force = false): Promise<boolean> {
    const g = this.groups.find((x) => x.id === groupId);
    if (!g) return true;
    if (isTermTab(path)) {
      if (!g.tabs.includes(path)) return true;
      this.dropTab(g, path);
      this.persist();
      this.onTermTabClosed(termOfTab(path));
      return true;
    }
    const dp = docPathOfTab(path);
    const d = dp ? this.docs.get(dp) : undefined;
    if (!force && dp && d?.dirty && this.openCount(dp) === 1) {
      const name = dp.split('/').pop();
      const r = await choose(`Save changes to ${name}?`, 'Your changes will be lost if you do not save them.', [
        { label: 'Cancel', value: 'cancel' },
        { label: "Don't Save", value: 'discard' },
        { label: 'Save', value: 'save', primary: true },
      ]);
      if (r === 'cancel') return false;
      if (r === 'save' && !(await this.save(dp))) return false;
    }
    const i = g.tabs.indexOf(path);
    if (i < 0) return true;
    g.tabs.splice(i, 1);
    if (g.active === path) g.active = g.tabs[Math.min(i, g.tabs.length - 1)] ?? null;
    if (dp && this.openCount(dp) === 0) this.docs.delete(dp);
    if (g.tabs.length === 0 && this.groups.length > 1) this.removeGroup(g.id);
    this.persist();
    return true;
  }

  async closeOthers(path: string, groupId: number) {
    const g = this.groups.find((x) => x.id === groupId);
    if (!g) return;
    for (const p of [...g.tabs]) if (p !== path && !(await this.close(p, groupId))) return;
  }

  async closeAll(groupId: number) {
    const g = this.groups.find((x) => x.id === groupId);
    if (!g) return;
    for (const p of [...g.tabs]) if (!(await this.close(p, groupId))) return;
  }

  /** Remove a tab from a group (no save prompt, no doc bookkeeping). */
  private dropTab(g: Group, path: string) {
    const i = g.tabs.indexOf(path);
    if (i < 0) return;
    g.tabs.splice(i, 1);
    if (g.active === path) g.active = g.tabs[Math.min(i, g.tabs.length - 1)] ?? null;
    if (g.tabs.length === 0 && this.groups.length > 1) this.removeGroup(g.id);
  }

  /** A new empty group to the right of the given one (undefined when there are already 4). */
  newGroupBeside(besideGroup: number): Group | undefined {
    if (this.groups.length >= 4) {
      toast('At most 4 editor groups');
      return undefined;
    }
    const i = this.groups.findIndex((g) => g.id === besideGroup);
    const g = new Group(this.nextGroup++);
    this.groups.splice(i + 1, 0, g);
    const half = (this.groupSizes[i] ?? 1) / 2;
    this.groupSizes[i] = half;
    this.groupSizes.splice(i + 1, 0, half);
    return g;
  }

  private removeGroup(id: number) {
    const i = this.groups.findIndex((g) => g.id === id);
    if (i < 0) return;
    const freed = this.groupSizes[i] ?? 0;
    this.groups.splice(i, 1);
    this.groupSizes.splice(i, 1);
    if (this.groupSizes.length) this.groupSizes[Math.max(0, i - 1)] += freed;
    if (this.activeGroupId === id) this.activeGroupId = this.groups[Math.max(0, i - 1)].id;
    this.normalizeSizes();
  }

  /** Split the given group to the right, showing its active file in the new group. */
  split(groupId = this.activeGroupId) {
    if (this.groups.length >= 4) return toast('At most 4 editor groups');
    const i = this.groups.findIndex((g) => g.id === groupId);
    const src = this.groups[i];
    const g = this.newGroupBeside(groupId);
    if (!g) return;
    // a terminal is not duplicated: the new group starts empty
    if (src?.active && !isTermTab(src.active)) this.open(src.active, g.id);
    this.activeGroupId = g.id;
    this.persist();
  }

  /** Move (or copy, when copy=true) a tab to another group at an index. */
  moveTab(path: string, from: number, to: number, index?: number, copy = false) {
    const src = this.groups.find((g) => g.id === from);
    const dst = this.groups.find((g) => g.id === to);
    if (!src || !dst) return;
    if (isTermTab(path)) copy = false;
    if (from === to) {
      const i = src.tabs.indexOf(path);
      if (i < 0) return;
      src.tabs.splice(i, 1);
      src.tabs.splice(index ?? src.tabs.length, 0, path);
      src.active = path;
      this.persist();
      return;
    }
    const existing = dst.tabs.indexOf(path);
    if (existing >= 0) dst.tabs.splice(existing, 1);
    dst.tabs.splice(Math.min(index ?? dst.tabs.length, dst.tabs.length), 0, path);
    dst.active = path;
    this.activeGroupId = dst.id;
    if (!copy) {
      const i = src.tabs.indexOf(path);
      src.tabs.splice(i, 1);
      if (src.active === path) src.active = src.tabs[Math.min(i, src.tabs.length - 1)] ?? null;
      if (src.tabs.length === 0 && this.groups.length > 1) this.removeGroup(src.id);
    }
    this.persist();
  }

  /** Drop a tab onto the right edge of a group: new group to its right. */
  moveTabToNewGroup(path: string, from: number, besideGroup: number) {
    const g = this.newGroupBeside(besideGroup);
    if (g) this.moveTab(path, from, g.id);
  }

  normalizeSizes() {
    const n = this.groups.length;
    if (this.groupSizes.length !== n || this.groupSizes.some((s) => !(s > 0))) this.groupSizes = Array(n).fill(1 / n);
    const sum = this.groupSizes.reduce((a, b) => a + b, 0);
    this.groupSizes = this.groupSizes.map((s) => s / sum);
  }

  async save(tab = this.activePath ?? ''): Promise<boolean> {
    const path = docPathOfTab(tab) ?? '';
    const d = this.docs.get(path);
    if (!d || d.loading || d.binary || d.tooLarge) return false;
    const text = d.text();
    d.saving = true;
    try {
      const r = await api.write(path, text, d.version);
      d.version = r.version;
      d.saved = text;
      for (const v of d.views) d.updateDirty(v);
      if (!d.views.size) d.dirty = false;
      this.onDiskChange();
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        const r = await choose('File changed on disk', `${path} was modified outside the editor since you opened it.`, [
          { label: 'Cancel', value: 'cancel' },
          { label: 'Reload from disk', value: 'reload' },
          { label: 'Overwrite', value: 'overwrite', danger: true },
        ]);
        if (r === 'overwrite') {
          d.version = '';
          d.saving = false;
          return this.save(path);
        }
        if (r === 'reload') await this.reload(d, true);
        return false;
      }
      if (e instanceof ApiError && e.status === 404) {
        // deleted on disk: recreate it
        d.version = '';
        d.saving = false;
        return this.save(path);
      }
      toast(`Save failed: ${errorText(e)}`, 'error');
      return false;
    } finally {
      d.saving = false;
    }
  }

  async saveAll() {
    for (const d of this.docs.values()) if (d.dirty) await this.save(d.path);
  }

  /** Pick up changes made on disk (terminal, start.sh, git) for clean docs. */
  async reload(d: Doc, force = false) {
    if (d.dirty && !force) return;
    try {
      const f = await api.read(d.path);
      if (f.version === d.version && !force) return;
      d.version = f.version;
      d.binary = !!f.binary;
      d.tooLarge = !!f.tooLarge;
      d.saved = f.content ?? '';
      d.replaceAll(d.saved);
      d.dirty = false;
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) d.error = 'File was deleted on disk';
    }
  }

  async refreshOpen() {
    await Promise.all([...this.docs.values()].map((d) => this.reload(d)));
    this.treeVersion++;
    this.onDiskChange();
  }

  /** Keep tabs pointing at renamed files/folders. */
  renamed(from: string, to: string) {
    const map = (p: string) => (p === from ? to : p.startsWith(from + '/') ? to + p.slice(from.length) : p);
    for (const [p, d] of [...this.docs]) {
      const np = map(p);
      if (np !== p) {
        this.docs.delete(p);
        d.path = np;
        this.docs.set(np, d);
      }
    }
    const mapTab = (t: string) => {
      const d = isDiffTab(t) ? diffOfTab(t) : null;
      return d ? diffTab({ ...d, p: map(d.p) }) : map(t);
    };
    for (const g of this.groups) {
      g.tabs = g.tabs.map(mapTab);
      if (g.active) g.active = mapTab(g.active);
    }
    const ex: Record<string, boolean> = {};
    for (const [k, v] of Object.entries(this.expanded)) ex[map(k)] = v;
    this.expanded = ex;
    this.persist();
  }

  /** Close tabs of deleted files/folders without asking. */
  deleted(path: string) {
    const gone = (t: string) => {
      const p = filePathOfTab(t);
      return !!p && (p === path || p.startsWith(path + '/'));
    };
    for (const g of [...this.groups]) for (const p of [...g.tabs]) if (gone(p)) void this.close(p, g.id, true);
  }

  hasDirty() {
    return [...this.docs.values()].some((d) => d.dirty);
  }

  persist() {
    const data: Persisted = {
      groups: this.groups.map((g) => ({ tabs: [...g.tabs], active: g.active })),
      activeGroup: Math.max(0, this.groups.findIndex((g) => g.id === this.activeGroupId)),
      sizes: [...this.groupSizes],
      expanded: Object.keys(this.expanded).filter((k) => this.expanded[k]),
      sidebar: this.sidebarWidth,
      panel: this.panelHeight,
      panelOpen: this.panelOpen,
      sidebarOpen: this.sidebarOpen,
      sideView: this.sideView,
    };
    try {
      localStorage.setItem(KEY, JSON.stringify(data));
    } catch {
      /* storage blocked */
    }
  }

  private restore() {
    let data: Persisted | null = null;
    try {
      data = JSON.parse(localStorage.getItem(KEY) ?? 'null');
    } catch {
      return;
    }
    if (!data) return;
    for (const pg of data.groups ?? []) {
      if (!pg.tabs?.length) continue;
      const g = new Group(this.nextGroup++);
      g.tabs = pg.tabs;
      g.active = pg.active && pg.tabs.includes(pg.active) ? pg.active : pg.tabs[0];
      this.groups.push(g);
    }
    for (const g of this.groups)
      for (const p of g.tabs) {
        const dp = docPathOfTab(p);
        if (dp) this.doc(dp);
      }
    if (this.groups[data.activeGroup]) this.activeGroupId = this.groups[data.activeGroup].id;
    if (data.sizes?.length === this.groups.length) this.groupSizes = data.sizes;
    this.expanded = { '': true };
    for (const k of data.expanded ?? []) this.expanded[k] = true;
    if (data.sidebar) this.sidebarWidth = data.sidebar;
    if (data.panel) this.panelHeight = data.panel;
    this.panelOpen = data.panelOpen ?? true;
    this.sidebarOpen = data.sidebarOpen ?? true;
    this.sideView = data.sideView === 'git' ? 'git' : 'files';
  }
}

export const ws = new Workspace();

export const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
export const modKey = isMac ? '⌘' : 'Ctrl+';
