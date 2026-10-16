// File tree data: lazily listed folders and the explorer's file actions.
import { api, type FsEntry } from './api';
import { confirm, errorText, prompt, toast } from './dialog.svelte';
import { ws } from './workspace.svelte';

export const tree = $state<{ children: Record<string, FsEntry[] | undefined>; selected: string | null; selectedDir: boolean }>({
  children: {},
  selected: null,
  selectedDir: false,
});

export const join = (dir: string, name: string) => (dir ? `${dir}/${name}` : name);
export const parentOf = (p: string) => (p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '');
export const baseOf = (p: string) => p.slice(p.lastIndexOf('/') + 1);

export async function loadDir(dir: string) {
  try {
    tree.children[dir] = await api.list(dir);
  } catch (e) {
    tree.children[dir] = [];
    if (dir === '') toast(`Cannot list workspace: ${errorText(e)}`, 'error');
  }
}

/** Re-list every loaded, expanded folder. */
export async function refreshTree() {
  const dirs = Object.keys(tree.children).filter((d) => d === '' || ws.expanded[d]);
  for (const d of Object.keys(tree.children)) if (!dirs.includes(d)) delete tree.children[d];
  await Promise.all(dirs.map(loadDir));
}

/** Folder new items go into: the selected folder, or the selected file's folder. */
export function targetDir() {
  if (!tree.selected) return '';
  return tree.selectedDir ? tree.selected : parentOf(tree.selected);
}

function validName(name: string) {
  return !name.split('/').some((s) => s === '..' || s === '.');
}

export async function newFile(dir = targetDir()) {
  const name = await prompt(dir ? `New file in ${dir}/` : 'New file', '', { placeholder: 'name.ext (use / for subfolders)', ok: 'Create' });
  if (!name || !validName(name)) return;
  const path = join(dir, name);
  try {
    await api.create(path);
    expandTo(path);
    await refreshTree();
    tree.selected = path;
    tree.selectedDir = false;
    ws.open(path);
  } catch (e) {
    toast(errorText(e), 'error');
  }
}

export async function newFolder(dir = targetDir()) {
  const name = await prompt(dir ? `New folder in ${dir}/` : 'New folder', '', { placeholder: 'folder name', ok: 'Create' });
  if (!name || !validName(name)) return;
  const path = join(dir, name);
  try {
    await api.mkdir(path);
    expandTo(path);
    ws.expanded[path] = true;
    await refreshTree();
    tree.selected = path;
    tree.selectedDir = true;
  } catch (e) {
    toast(errorText(e), 'error');
  }
}

export async function rename(path: string) {
  const name = baseOf(path);
  const dot = name.lastIndexOf('.');
  const next = await prompt('Rename', name, { select: [0, dot > 0 ? dot : name.length], ok: 'Rename' });
  if (!next || next === name || !validName(next)) return;
  await move(path, join(parentOf(path), next));
}

export async function move(from: string, to: string) {
  if (from === to) return;
  try {
    await api.rename(from, to);
    ws.renamed(from, to);
    if (tree.selected === from) tree.selected = to;
    expandTo(to);
    await refreshTree();
  } catch (e) {
    toast(errorText(e), 'error');
  }
}

export async function remove(path: string, dir: boolean) {
  if (!(await confirm(`Delete ${baseOf(path)}?`, dir ? 'The folder and everything in it will be permanently deleted.' : 'The file will be permanently deleted.', 'Delete', true))) return;
  try {
    await api.remove(path);
    ws.deleted(path);
    if (tree.selected === path) tree.selected = null;
    await refreshTree();
  } catch (e) {
    toast(errorText(e), 'error');
  }
}

export async function upload(dir: string, files: FileList | File[]) {
  if (!files.length) return;
  try {
    const saved = await api.upload(dir, files);
    if (dir) ws.expanded[dir] = true;
    await refreshTree();
    toast(`Uploaded ${saved.length} file${saved.length === 1 ? '' : 's'}`);
  } catch (e) {
    toast(`Upload failed: ${errorText(e)}`, 'error');
  }
}

export function pickAndUpload(dir = targetDir()) {
  const input = document.createElement('input');
  input.type = 'file';
  input.multiple = true;
  input.onchange = () => input.files && void upload(dir, input.files);
  input.click();
}

export function expandTo(path: string) {
  let p = parentOf(path);
  while (p) {
    ws.expanded[p] = true;
    p = parentOf(p);
  }
  ws.persist();
}

export function collapseAll() {
  ws.expanded = { '': true };
  ws.persist();
}
