// Pointer-drag helper for splitters.
export function startDrag(e: PointerEvent, axis: 'x' | 'y', onMove: (delta: number) => void, onEnd?: () => void) {
  e.preventDefault();
  const el = e.currentTarget as HTMLElement;
  const start = axis === 'x' ? e.clientX : e.clientY;
  el.classList.add('dragging');
  document.body.classList.add(`resizing-${axis}`);
  const move = (ev: PointerEvent) => onMove((axis === 'x' ? ev.clientX : ev.clientY) - start);
  const up = () => {
    el.classList.remove('dragging');
    document.body.classList.remove(`resizing-${axis}`);
    window.removeEventListener('pointermove', move);
    window.removeEventListener('pointerup', up);
    onEnd?.();
  };
  window.addEventListener('pointermove', move);
  window.addEventListener('pointerup', up);
}
