// Git state for the UI: repositories and changed files (polled), the marks the
// explorer shows on files and folders, the HEAD text behind the editor's change
// gutter, and the actions of the Source Control view.
import { api, type GitFile, type GitRepo } from './api';
import { confirm, errorText, toast } from './dialog.svelte';
import { diffTab, ws, type DiffSpec } from './workspace.svelte';

export type MarkKind = 'modified' | 'added' | 'untracked' | 'deleted' | 'renamed' | 'conflict' | 'ignored';
export interface Mark {
  kind: MarkKind;
  letter: string;
  title: string;
}

const order: MarkKind[] = ['ignored', 'renamed', 'added', 'untracked', 'modified', 'deleted', 'conflict'];
const LABEL: Record<MarkKind, string> = {
  modified: 'Modified',
  added: 'Added',
  untracked: 'Untracked',
  deleted: 'Deleted',
  renamed: 'Renamed',
  conflict: 'Conflict',
  ignored: 'Ignored',
};

export const isUntracked = (f: GitFile) => f.x === '?';
export const isStaged = (f: GitFile) => !f.conflict && f.x !== '.' && f.x !== '?';
export const isUnstaged = (f: GitFile) => f.conflict || f.y !== '.';

function kindOf(code: string, conflict = false): MarkKind {
  if (conflict) return 'conflict';
  switch (code) {
    case '?':
      return 'untracked';
    case 'A':
      return 'added';
    case 'D':
      return 'deleted';
    case 'R':
    case 'C':
      return 'renamed';
    default:
      return 'modified';
  }
}

/** The mark for one side of a change ('x' staged, 'y' working tree), or both (working tree wins). */
export function markOf(f: GitFile, side?: 'x' | 'y'): Mark {
  const code = side ? f[side] : f.y !== '.' ? f.y : f.x;
  const kind = kindOf(code, f.conflict);
  const letter = kind === 'conflict' ? '!' : kind === 'untracked' ? 'U' : code === 'T' ? 'M' : code;
  return { kind, letter, title: LABEL[kind] + (side === 'x' ? ' (staged)' : '') };
}

/** Tab hint for a diff: what the right side is (VS Code style). */
export function diffHint(l: string, r: string): string {
  if (r === 'work') return l === 'index' ? 'Unstaged' : 'Working Tree';
  if (r === 'index') return 'Staged';
  if (r === 'deleted') return 'Deleted';
  return r.slice(0, 7);
}

/** Short name of a diff side: HEAD, Staged, Working Tree or a short sha. */
export function sideLabel(ref: string): string {
  if (ref === 'HEAD') return 'HEAD';
  if (ref === 'index') return 'Staged';
  if (ref === 'work') return 'Working Tree';
  if (ref === 'deleted') return 'Deleted';
  if (ref.endsWith('^')) return ref.slice(0, 7) + '^';
  return ref.slice(0, 7);
}

const IGNORED: Mark = { kind: 'ignored', letter: '', title: 'Ignored by .gitignore' };

class Git {
  available = $state(true);
  loaded = $state(false);
  repos = $state<GitRepo[]>([]);
  busy = $state<string | null>(null); // label of a running action
  /** path → mark for changed files; folder path → strongest mark below it. */
  files = $state<Map<string, Mark>>(new Map());
  dirs = $state<Map<string, Mark>>(new Map());
  private untrackedDirs: string[] = [];
  /** gitignored files, and folders ignored as a whole (no trailing '/') */
  private ignoredFiles = $state<Set<string>>(new Set());
  private ignoredDirs = $state<string[]>([]);
  private timer: ReturnType<typeof setTimeout> | null = null;
  private running = false;
  private soon: ReturnType<typeof setTimeout> | null = null;
  private inflight: Promise<void> | null = null;

  constructor() {
    ws.onDiskChange = () => this.refreshSoon();
  }

  /**
   * Poll while the page is visible. The pause adapts to how long `git status` takes (at least
   * 4 s, else 4× the last run), so a big or slow (bind-mounted) workspace is not kept busy.
   */
  start() {
    this.stop();
    this.running = true;
    const tick = async () => {
      if (!this.running) return;
      const t0 = performance.now();
      if (document.visibilityState === 'visible') await this.refresh();
      if (this.running) this.timer = setTimeout(tick, Math.max(4000, 4 * (performance.now() - t0)));
    };
    void this.refresh(true).then(() => {
      if (this.running) this.timer = setTimeout(tick, 4000);
    });
  }

  stop() {
    this.running = false;
    if (this.timer) clearTimeout(this.timer);
    this.timer = null;
  }

  refreshSoon() {
    if (this.soon) clearTimeout(this.soon);
    this.soon = setTimeout(() => void this.refresh(), 250);
  }

  async refresh(rescan = false): Promise<void> {
    if (this.inflight) return this.inflight;
    this.inflight = (async () => {
      try {
        const r = await api.gitStatus(rescan);
        this.available = r.git;
        this.apply(r.repos);
      } catch {
        /* offline or signed out: keep the last state */
      } finally {
        this.loaded = true;
        this.inflight = null;
      }
    })();
    return this.inflight;
  }

  private apply(repos: GitRepo[]) {
    const prev = JSON.stringify(this.repos);
    if (JSON.stringify(repos) !== prev) {
      this.repos = repos;
      const files = new Map<string, Mark>();
      const dirs = new Map<string, Mark>();
      const untrackedDirs: string[] = [];
      const bump = (dir: string, m: Mark) => {
        const cur = dirs.get(dir);
        if (!cur || order.indexOf(m.kind) > order.indexOf(cur.kind)) dirs.set(dir, m);
      };
      for (const r of repos)
        for (const f of r.files) {
          const m = markOf(f);
          let p = f.path;
          if (p.endsWith('/')) {
            p = p.slice(0, -1);
            untrackedDirs.push(p);
            bump(p, m);
          } else files.set(p, m);
          let d = p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '';
          while (d) {
            bump(d, m);
            d = d.includes('/') ? d.slice(0, d.lastIndexOf('/')) : '';
          }
        }
      this.files = files;
      this.dirs = dirs;
      this.untrackedDirs = untrackedDirs;
      const ignFiles = new Set<string>();
      const ignDirs: string[] = [];
      for (const r of repos)
        for (const p of r.ignored ?? []) {
          if (p.endsWith('/')) ignDirs.push(p.slice(0, -1));
          else ignFiles.add(p);
        }
      this.ignoredFiles = ignFiles;
      this.ignoredDirs = ignDirs;
    }
    void this.syncBases();
  }

  /** The repository a code-dir path belongs to (innermost). */
  repoOf(path: string): GitRepo | undefined {
    let best: GitRepo | undefined;
    for (const r of this.repos)
      if (r.outer || r.root === '' || path === r.root || path.startsWith(r.root + '/'))
        if (!best || r.root.length > best.root.length) best = r;
    return best;
  }

  fileMark(path: string): Mark | undefined {
    const m = this.files.get(path);
    if (m) return m;
    for (const d of this.untrackedDirs) if (path.startsWith(d + '/')) return markOf({ path, x: '?', y: '?' });
    return this.ignoredMark(path, false);
  }

  /** Dimmed, no letter: the path is gitignored (itself, or a folder above it). */
  private ignoredMark(path: string, dir: boolean): Mark | undefined {
    if (!dir && this.ignoredFiles.has(path)) return IGNORED;
    if (dir && (path === '.git' || path.endsWith('/.git') || path.includes('/.git/') || path.startsWith('.git/'))) return IGNORED;
    for (const d of this.ignoredDirs) if (path === d || path.startsWith(d + '/')) return IGNORED;
    return undefined;
  }

  dirMark(path: string): Mark | undefined {
    const m = this.dirs.get(path);
    if (m) return m;
    for (const d of this.untrackedDirs) if (path.startsWith(d + '/')) return markOf({ path, x: '?', y: '?' });
    return this.ignoredMark(path, true);
  }

  entry(path: string): GitFile | undefined {
    return this.repoOf(path)?.files.find((f) => f.path === path);
  }

  /** Load the HEAD text of every open document whose repo head or tracked state changed. */
  private async syncBases() {
    for (const d of ws.docs.values()) {
      const r = this.repoOf(d.path);
      const k = this.fileMark(d.path)?.kind;
      const untracked = !r || k === 'untracked' || k === 'ignored';
      const sig = untracked ? 'none' : `${r!.root}@${r!.head}`;
      if (sig === d.gitSig) continue;
      d.gitSig = sig;
      if (untracked) {
        d.gitBase = null;
        continue;
      }
      if (!r!.head) {
        d.gitBase = ''; // no commit yet: everything is new
        continue;
      }
      try {
        const s = await api.gitShow(d.path, 'HEAD');
        d.gitBase = s.exists && s.content !== undefined ? s.content : s.exists ? null : '';
      } catch {
        d.gitBase = null;
        d.gitSig = '';
      }
    }
  }

  // --- actions ---------------------------------------------------------------

  private async act(label: string, fn: () => Promise<unknown>, after = true): Promise<boolean> {
    this.busy = label;
    try {
      await fn();
      return true;
    } catch (e) {
      toast(`${label} failed: ${errorText(e)}`, 'error');
      return false;
    } finally {
      this.busy = null;
      if (after) {
        await this.refresh();
        await ws.refreshOpen();
      }
    }
  }

  stage(paths: string[]) {
    return this.act('Stage', () => api.gitStage(paths));
  }

  unstage(paths: string[]) {
    return this.act('Unstage', () => api.gitUnstage(paths));
  }

  async discard(files: GitFile[]) {
    if (!files.length) return false;
    const untracked = files.filter(isUntracked).map((f) => f.path);
    const tracked = files.filter((f) => !isUntracked(f)).map((f) => f.path);
    const what = files.length === 1 ? files[0].path.replace(/\/$/, '').split('/').pop() : `${files.length} files`;
    const msg = untracked.length
      ? `Untracked files will be DELETED${tracked.length ? ', the rest restored to their last staged or committed state' : ''}. This cannot be undone.`
      : 'Your changes will be lost: the files go back to their last staged or committed state.';
    if (!(await confirm(`Discard changes in ${what}?`, msg, 'Discard', true))) return false;
    return this.act('Discard', () => api.gitDiscard(tracked, untracked));
  }

  async commit(repo: GitRepo, message: string, amend = false) {
    const staged = repo.files.some(isStaged);
    let all = false;
    if (!staged && !amend) {
      if (!repo.files.length) {
        toast('Nothing to commit');
        return false;
      }
      if (!(await confirm('Commit all changes?', 'Nothing is staged. Stage every change (including untracked files) and commit?', 'Commit All'))) return false;
      all = true;
    }
    return this.act('Commit', () => api.gitCommit(repo.root, message, { amend, all }));
  }

  remote(op: 'fetch' | 'pull' | 'push', repo: GitRepo) {
    const label = op[0].toUpperCase() + op.slice(1);
    return this.act(label, async () => {
      await api.gitRemote(op, repo.root);
      toast(`${label} done`);
    });
  }

  /** Open a diff tab for a changed file: staged → HEAD↔index, else HEAD/index↔working tree. */
  openDiff(f: GitFile, side: 'x' | 'y' = f.y !== '.' ? 'y' : 'x', groupId?: number) {
    const path = f.path.replace(/\/$/, '');
    let spec: DiffSpec;
    if (side === 'x') spec = { p: path, l: 'HEAD', r: 'index', o: f.orig };
    else spec = { p: path, l: f.x !== '.' && f.x !== '?' ? 'index' : 'HEAD', r: f.y === 'D' ? 'deleted' : 'work', o: f.x === 'R' ? undefined : f.orig };
    ws.open(diffTab(spec), groupId);
  }

  /** Diff of the working file against HEAD (from the editor or explorer). */
  openFileDiff(path: string, groupId?: number) {
    ws.open(diffTab({ p: path, l: 'HEAD', r: 'work' }), groupId);
  }
}

export const git = new Git();
