// Thin client for the codeshell backend.

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

async function req<T>(method: string, url: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, headers: { 'X-Codeshell': '1' }, credentials: 'same-origin' };
  if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)['Content-Type'] = 'application/json';
  }
  const res = await fetch(url, init);
  if (res.status === 401 && !url.startsWith('api/login')) onUnauthorized();
  if (!res.ok) {
    let msg = res.statusText;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* not json */
    }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

const q = (path: string) => encodeURIComponent(path);
/**
 * Every URL is RELATIVE to the page (vite `base: './'`), so the UI works at `/` and under any path prefix a proxy adds
 * (e.g. `/x/codeshell/` with the prefix stripped before the backend). Websockets resolve the same way.
 */
export function wsUrl(rel: string, base: string = document.baseURI): string {
  const u = new URL(rel, base);
  u.protocol = u.protocol === 'https:' ? 'wss:' : 'ws:';
  return u.toString();
}

export interface FsEntry {
  name: string;
  dir: boolean;
  link?: boolean;
  size: number;
}
export interface FileData {
  version: string;
  size: number;
  content?: string;
  binary?: boolean;
  tooLarge?: boolean;
}
export interface TermInfo {
  id: string;
  title: string;
  kind: 'shell' | 'start';
  created: string;
}
export interface StartState {
  state: 'running' | 'stopped' | 'exited' | 'waiting' | 'missing';
  pid?: number;
  exitCode?: number;
  startedAt?: number;
  restarts: number;
  policy: string;
  nextRunAt?: number;
}

export interface GitFile {
  path: string;
  orig?: string;
  /** index (staged) state: M A D R C T U, '.' unchanged, '?' untracked */
  x: string;
  /** working tree state, same letters */
  y: string;
  conflict?: boolean;
}
export interface GitRepo {
  root: string;
  outer?: boolean;
  branch: string;
  head: string;
  upstream?: string;
  ahead: number;
  behind: number;
  files: GitFile[];
  /** gitignored paths (an ignored folder as a whole ends in '/') */
  ignored?: string[];
  truncated?: boolean;
  error?: string;
}
export interface GitShow {
  exists: boolean;
  content?: string;
  binary?: boolean;
  tooLarge?: boolean;
}
export interface GitCommit {
  sha: string;
  short: string;
  author: string;
  email: string;
  time: number;
  subject: string;
  refs?: string;
}

export const api = {
  me: () => req<{ user: string; open?: boolean }>('GET', 'api/me'),
  login: (user: string, password: string) => req<{ user: string }>('POST', 'api/login', { user, password }),
  logout: () => req<void>('POST', 'api/logout'),

  list: (path: string) => req<FsEntry[]>('GET', `api/fs/list?path=${q(path)}`),
  read: (path: string) => req<FileData>('GET', `api/fs/read?path=${q(path)}`),
  write: (path: string, content: string, version?: string) =>
    req<{ version: string }>('PUT', `api/fs/write?path=${q(path)}`, { content, version: version ?? '' }),
  create: (path: string) => req<{ path: string }>('POST', 'api/fs/create', { path }),
  mkdir: (path: string) => req<{ path: string }>('POST', 'api/fs/mkdir', { path }),
  rename: (from: string, to: string) => req<{ path: string }>('POST', 'api/fs/rename', { from, to }),
  remove: (path: string) => req<void>('POST', 'api/fs/delete', { path }),
  find: (query: string) => req<string[]>('GET', `api/fs/find?q=${q(query)}`),
  downloadUrl: (path: string) => `api/fs/download?path=${q(path)}`,
  async upload(dir: string, files: FileList | File[]) {
    const fd = new FormData();
    for (const f of files) fd.append('file', f, f.name);
    const res = await fetch(`api/fs/upload?dir=${q(dir)}`, { method: 'POST', body: fd, headers: { 'X-Codeshell': '1' } });
    if (!res.ok) throw new ApiError(res.status, (await res.json().catch(() => ({}))).error ?? res.statusText);
    return (await res.json()) as string[];
  },

  terms: () => req<TermInfo[]>('GET', 'api/term'),
  newTerm: (cols: number, rows: number) => req<TermInfo>('POST', 'api/term', { cols, rows }),
  killTerm: (id: string) => req<void>('DELETE', `api/term/${id}`),
  renameTerm: (id: string, title: string) => req<void>('PATCH', `api/term/${id}`, { title }),
  termSocketUrl: (id: string) => wsUrl(`api/term/${id}/ws`),
  termInfo: () => req<{ codeDir: string; dropDir: string }>('GET', 'api/term/info'),
  /** Store files dropped/pasted into a terminal outside the code dir; returns their absolute paths. */
  async termDrop(files: File[]) {
    const fd = new FormData();
    for (const f of files) fd.append('file', f, f.name);
    const res = await fetch('api/term/drop', { method: 'POST', body: fd, headers: { 'X-Codeshell': '1' } });
    if (res.status === 401) onUnauthorized();
    if (!res.ok) throw new ApiError(res.status, (await res.json().catch(() => ({}))).error ?? res.statusText);
    return (await res.json()) as string[];
  },

  gitStatus: (rescan = false) => req<{ git: boolean; repos: GitRepo[] }>('GET', `api/git/status${rescan ? '?rescan=1' : ''}`),
  /** A file at a ref: 'HEAD', a sha (optionally `^`), or 'index' for the staged version. */
  gitShow: (path: string, ref: string) => req<GitShow>('GET', `api/git/show?path=${q(path)}&ref=${q(ref)}`),
  gitLog: (repo: string, n = 50, skip = 0) => req<GitCommit[]>('GET', `api/git/log?repo=${q(repo)}&n=${n}&skip=${skip}`),
  gitCommitFiles: (repo: string, sha: string) => req<{ sha: string; files: GitFile[] }>('GET', `api/git/commit?repo=${q(repo)}&sha=${q(sha)}`),
  gitStage: (paths: string[]) => req<void>('POST', 'api/git/stage', { paths }),
  gitUnstage: (paths: string[]) => req<void>('POST', 'api/git/unstage', { paths }),
  gitDiscard: (paths: string[], untracked: string[]) => req<void>('POST', 'api/git/discard', { paths, untracked }),
  gitCommit: (repo: string, message: string, opts: { amend?: boolean; all?: boolean } = {}) =>
    req<{ sha: string }>('POST', 'api/git/commit', { repo, message, ...opts }),
  gitRemote: (op: 'fetch' | 'pull' | 'push', repo: string) => req<void>('POST', `api/git/${op}`, { repo }),

  startState: () => req<StartState>('GET', 'api/start'),
  startRestart: () => req<void>('POST', 'api/start/restart'),
  startStop: () => req<void>('POST', 'api/start/stop'),
};
