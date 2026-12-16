/**
 * The worker that runs `buildLayout`. Dagre over a 543-device pack is one
 * synchronous call of a few hundred milliseconds, so on the page's thread it
 * froze the canvas on every load and filter change.
 *
 * The worker entry stays in NIAC's source: bundlers resolve
 * `new Worker(new URL(...))` reliably only there.
 */
export function createLayoutWorker(): Worker {
  return new Worker(new URL('./layout.worker.ts', import.meta.url), { type: 'module' });
}
