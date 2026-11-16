// Terminal sessions live on the server; this mirrors the list and arranges
// them into panel groups (a group shows its terminals side by side). A
// terminal can also be moved into the editor area, where it is an editor tab
// (`term:<id>`) instead of a member of a panel group.
import { api, type StartState, type TermInfo } from './api';
import { errorText, toast } from './dialog.svelte';
import { isTermTab, termOfTab, termTab, ws } from './workspace.svelte';

class Terminals {
  list = $state<TermInfo[]>([]);
  groups = $state<string[][]>([]);
  active = $state<string | null>(null); // focused terminal id
  start = $state<StartState | null>(null);
  private timer: ReturnType<typeof setInterval> | null = null;

  constructor() {
    ws.onTermTabClosed = (id) => this.toPanel(id);
  }

  /** Terminal ids shown as editor tabs. */
  get inEditor(): Set<string> {
    return new Set(ws.groups.flatMap((g) => g.tabs.filter(isTermTab).map(termOfTab)));
  }

  get activeGroup(): string[] {
    return this.groups.find((g) => this.active !== null && g.includes(this.active)) ?? this.groups[0] ?? [];
  }

  title(id: string) {
    return this.list.find((t) => t.id === id)?.title ?? id;
  }

  kind(id: string) {
    return this.list.find((t) => t.id === id)?.kind;
  }

  async refresh() {
    try {
      const [list, start] = await Promise.all([api.terms(), api.startState()]);
      this.list = list;
      this.start = start;
      const ids = new Set(list.map((t) => t.id));
      // editor tabs of terminals that are gone (server restarted, shell exited)
      for (const g of [...ws.groups]) for (const p of [...g.tabs]) if (isTermTab(p) && !ids.has(termOfTab(p))) void ws.close(p, g.id, true);
      const editor = this.inEditor;
      let groups = this.groups.map((g) => g.filter((id) => ids.has(id) && !editor.has(id))).filter((g) => g.length);
      const placed = new Set([...groups.flat(), ...editor]);
      for (const t of list) if (!placed.has(t.id)) groups.push([t.id]);
      // start.sh stays first
      groups = [...groups.filter((g) => g.includes('start')), ...groups.filter((g) => !g.includes('start'))];
      this.groups = groups;
      if (!this.active || !ids.has(this.active)) this.active = this.groups.at(-1)?.at(-1) ?? null;
    } catch {
      /* offline or logged out; next poll retries */
    }
  }

  poll() {
    void this.refresh();
    this.timer ??= setInterval(() => void this.refresh(), 5000);
  }

  stopPolling() {
    if (this.timer) clearInterval(this.timer);
    this.timer = null;
  }

  /** New shell; with splitWith it joins that terminal's group. */
  async create(splitWith?: string) {
    try {
      const t = await api.newTerm(120, 30);
      this.list.push(t);
      const g = splitWith ? this.groups.find((x) => x.includes(splitWith)) : undefined;
      if (g) g.push(t.id);
      else this.groups.push([t.id]);
      this.active = t.id;
      return t.id;
    } catch (e) {
      toast(`Could not start terminal: ${errorText(e)}`, 'error');
      return null;
    }
  }

  async kill(id: string) {
    if (id === 'start') return;
    try {
      await api.killTerm(id);
    } catch {
      /* already gone */
    }
    this.removed(id);
  }

  /** Called when a session ends (killed or the shell exited). */
  removed(id: string) {
    this.list = this.list.filter((t) => t.id !== id);
    for (const g of [...ws.groups]) if (g.tabs.includes(termTab(id))) void ws.close(termTab(id), g.id, true);
    this.ungroup(id);
    if (this.active === id) this.active = this.groups.at(-1)?.at(-1) ?? null;
  }

  /** Take a terminal out of its panel group. */
  private ungroup(id: string) {
    const gi = this.groups.findIndex((g) => g.includes(id));
    if (gi >= 0) {
      const g = this.groups[gi];
      g.splice(g.indexOf(id), 1);
      if (!g.length) this.groups.splice(gi, 1);
    }
  }

  /**
   * Show a terminal as an editor tab, in the given group (default: the active
   * one) or in a new group to the right of it.
   */
  toEditor(id: string, groupId = ws.activeGroupId, opts: { newGroup?: boolean; index?: number } = {}) {
    if (!this.list.some((t) => t.id === id)) return;
    let gid = groupId;
    if (opts.newGroup) {
      const g = ws.newGroupBeside(groupId);
      if (!g) return;
      gid = g.id;
    }
    this.ungroup(id);
    ws.open(termTab(id), gid);
    if (opts.index !== undefined) ws.moveTab(termTab(id), gid, gid, opts.index);
    this.active = id;
  }

  /** Back into the terminal panel (called when its editor tab closes). */
  toPanel(id: string) {
    if (!this.list.some((t) => t.id === id) || this.groups.some((g) => g.includes(id))) return;
    this.groups.push([id]);
    this.active = id;
    ws.panelOpen = true;
    ws.persist();
  }

  /** Move the editor tab of a terminal back to the panel. */
  async closeTab(id: string) {
    for (const g of ws.groups) if (g.tabs.includes(termTab(id))) return void (await ws.close(termTab(id), g.id));
  }

  async rename(id: string, title: string) {
    try {
      await api.renameTerm(id, title);
      const t = this.list.find((x) => x.id === id);
      if (t) t.title = title;
    } catch (e) {
      toast(errorText(e), 'error');
    }
  }

  async restartStart() {
    await api.startRestart().catch((e) => toast(errorText(e), 'error'));
    setTimeout(() => void this.refresh(), 400);
  }

  async stopStart() {
    await api.startStop().catch((e) => toast(errorText(e), 'error'));
    setTimeout(() => void this.refresh(), 400);
  }
}

export const terms = new Terminals();
