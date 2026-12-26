import { useCallback, useState } from 'react';

interface Edit<T> {
  base: T;
  value: T;
  /** What was loaded when this edit was saved: older than `base`. */
  replaced?: T;
}

export interface Edits<T> {
  /** What the fields show: the loaded values until somebody changes one. */
  value: T;
  /** The loaded values `value` started from, so a save can name their revision. */
  base: T;
  dirty: boolean;
  change: (update: (value: T) => T) => void;
  /**
   * After a save of `sent`: `base` is what the daemon holds now. What was typed
   * while the save was on its way stays, as an edit of `base`.
   */
  saved: (sent: T, base: T) => void;
  discard: () => void;
}

/**
 * The fields of a form that edits something loaded. Nothing is copied into the
 * fields when the values arrive, so no answer can replace what somebody typed
 * in the meantime. While nothing is edited the fields follow what is loaded.
 *
 * `same` compares two values and has to stay the same function.
 */
export function useEdits<T>(loaded: T, same: (a: T, b: T) => boolean): Edits<T> {
  const [edit, setEdit] = useState<Edit<T> | null>(null);
  // Once something else was read after a save, the daemon's answers count again,
  // also one that goes back to what was there before the save.
  if (edit?.replaced !== undefined && !same(edit.replaced, loaded)) {
    setEdit({ base: edit.base, value: edit.value });
  }
  // An edit that was taken back or saved stays on screen until the daemon has
  // something else: its rows keep their keys, and the cursor its field. What was
  // loaded before the save is not something else, so a read that fails after it
  // does not bring the old values back.
  const onScreen = useCallback(
    (current: Edit<T> | null): Edit<T> => {
      if (current === null) return { base: loaded, value: loaded };
      const { base, value, replaced } = current;
      const kept =
        !same(value, base) ||
        same(base, loaded) ||
        (replaced !== undefined && same(replaced, loaded));
      return kept ? current : { base: loaded, value: loaded };
    },
    [loaded, same],
  );
  const change = useCallback(
    (update: (value: T) => T) =>
      setEdit((current) => {
        const shown = onScreen(current);
        return { ...shown, value: update(shown.value) };
      }),
    [onScreen],
  );
  const saved = useCallback(
    (sent: T, base: T) =>
      setEdit((current) => ({
        base,
        value: current === null || current.value === sent ? base : current.value,
        replaced: loaded,
      })),
    [loaded],
  );
  const discard = useCallback(() => setEdit(null), []);

  const { base, value } = onScreen(edit);
  return { value, base, dirty: !same(value, base), change, saved, discard };
}
