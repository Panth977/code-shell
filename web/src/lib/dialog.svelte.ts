// In-app modal dialogs (no window.prompt/confirm).

export interface DialogButton {
  label: string;
  value: string;
  primary?: boolean;
  danger?: boolean;
}

interface DialogState {
  title: string;
  message?: string;
  input?: { value: string; placeholder?: string; select?: [number, number] };
  buttons: DialogButton[];
  resolve: (r: { button: string; value: string }) => void;
}

export const dialog = $state<{ current: DialogState | null }>({ current: null });

function open(d: Omit<DialogState, 'resolve'>): Promise<{ button: string; value: string }> {
  return new Promise((resolve) => {
    dialog.current = {
      ...d,
      resolve: (r) => {
        dialog.current = null;
        resolve(r);
      },
    };
  });
}

/** Ask for a string; resolves null on cancel. */
export async function prompt(title: string, value = '', opts: { placeholder?: string; select?: [number, number]; ok?: string } = {}) {
  const r = await open({
    title,
    input: { value, placeholder: opts.placeholder, select: opts.select },
    buttons: [
      { label: 'Cancel', value: 'cancel' },
      { label: opts.ok ?? 'OK', value: 'ok', primary: true },
    ],
  });
  const v = r.value.trim();
  return r.button === 'ok' && v ? v : null;
}

export async function confirm(title: string, message: string, ok = 'OK', danger = false) {
  const r = await open({
    title,
    message,
    buttons: [
      { label: 'Cancel', value: 'cancel' },
      { label: ok, value: 'ok', primary: !danger, danger },
    ],
  });
  return r.button === 'ok';
}

/** Generic choice; resolves the chosen button value ('cancel' on Escape). */
export async function choose(title: string, message: string, buttons: DialogButton[]) {
  return (await open({ title, message, buttons })).button;
}

// --- toasts -----------------------------------------------------------------

export interface Toast {
  id: number;
  text: string;
  kind: 'info' | 'error';
}
export const toasts = $state<Toast[]>([]);
let nextToast = 1;

export function toast(text: string, kind: Toast['kind'] = 'info') {
  const id = nextToast++;
  toasts.push({ id, text, kind });
  setTimeout(() => {
    const i = toasts.findIndex((t) => t.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, kind === 'error' ? 6000 : 3000);
}

export function errorText(e: unknown) {
  return e instanceof Error ? e.message : String(e);
}
