/**
 * For failures nobody asked for and nobody can act on from the page: a browser
 * that will not store a preference, an entry that no longer parses, a prefetch
 * that did not land. They are not shown (there is no action to attach them to),
 * but they are not swallowed either: the browser console gets the cause, once
 * per `context` so a failure inside a render loop does not flood it. An action
 * the operator took reports with `ActionFailure` instead.
 */
const reported = new Set<string>();

export function warnOnce(context: string, cause: unknown): void {
  if (reported.has(context)) return;
  reported.add(context);
  console.warn(`[niac] ${context}:`, cause);
}

/** Test seam: forget what was reported so the next failure logs again. */
export function resetWarnOnce(): void {
  reported.clear();
}
