import { useCallback, useRef, useState } from 'react';
import { fetchSimulationUnsaved } from '../api/client';
import { isApiError } from '../api/errors';
import { saveSessionScenario } from '../api/library-client';
import { reportError } from '../utils/error-reporter';
import { useActionFailure } from './useActionFailure';

/** What becomes of a scenario that is saved nowhere: a new name for it, or nothing. */
export type UnsavedChoice = { saveAs: string } | 'discard';

interface Pending<T> {
  target: T;
  /** Ending the session would delete the only copy of its scenario. */
  unsaved: boolean;
  /** It was saved from this dialog, and changed again before the session ended. */
  changedSinceSaved: boolean;
}

interface EndSessionOptions<T> {
  idOf: (target: T) => string | undefined;
  /** Ends the session. The daemon refuses an unsaved scenario unless `discard`. */
  end: (sessionId: string | undefined, discard: boolean) => Promise<unknown>;
  /** The code of that refusal. */
  refusal: 'stop_unsaved' | 'forget_unsaved';
  onEnded: () => void | Promise<void>;
}

/**
 * useEndSession — the confirm-then-end flow for one session. `request` opens the
 * confirmation, which offers to save a scenario that is saved nowhere. Only the
 * person's own choice discards one: a scenario that became unsaved after the
 * question is refused by the daemon, and the confirmation opens again with it.
 */
export function useEndSession<T>({ idOf, end, refusal, onEnded }: EndSessionOptions<T>) {
  const [pending, setPending] = useState<Pending<T> | null>(null);
  // The session being ended ('' for the daemon's default), null when none.
  const [endingId, setEndingId] = useState<string | null>(null);
  // The session last asked for. The refusal is about that session, so it stays
  // while the confirmation closes and goes when another is asked for.
  const [asked, setAsked] = useState<string | undefined>(undefined);
  const lastRequest = useRef(0);
  const failure = useActionFailure([asked]);
  const saveFailure = useActionFailure([pending?.target]);

  const request = useCallback(
    async (target: T) => {
      lastRequest.current += 1;
      const thisRequest = lastRequest.current;
      setAsked(idOf(target));
      let unsaved = false;
      try {
        unsaved = (await fetchSimulationUnsaved(idOf(target))).unsaved;
      } catch (err) {
        // Nothing is lost: the daemon still refuses to end an unsaved one, and says so then.
        reportError(err, 'simulation-unsaved');
      }
      if (thisRequest === lastRequest.current) {
        setPending({ target, unsaved, changedSinceSaved: false });
      }
    },
    [idOf],
  );
  const cancel = useCallback(() => setPending(null), []);

  const confirm = useCallback(
    async (choice?: UnsavedChoice) => {
      if (!pending) return;
      const { target, unsaved } = pending;
      const sessionId = idOf(target);
      const saveAs = typeof choice === 'object' ? choice.saveAs : undefined;
      if (!unsaved) setPending(null);
      setEndingId(sessionId ?? '');
      failure.clear();
      saveFailure.clear();
      try {
        if (saveAs !== undefined) {
          try {
            await saveSessionScenario(saveAs, sessionId);
          } catch (err) {
            saveFailure.fail(err);
            return;
          }
        }
        await end(sessionId, choice === 'discard');
        setPending(null);
        await onEnded();
      } catch (err) {
        if (isApiError(err) && err.text?.code === refusal) {
          setPending({ target, unsaved: true, changedSinceSaved: saveAs !== undefined });
          return;
        }
        setPending(null);
        failure.fail(err);
      } finally {
        setEndingId(null);
      }
    },
    [
      pending,
      idOf,
      end,
      refusal,
      onEnded,
      failure.clear,
      failure.fail,
      saveFailure.clear,
      saveFailure.fail,
    ],
  );

  return {
    pending,
    request,
    cancel,
    confirm,
    endingId,
    ending: endingId !== null,
    failure,
    saveFailure,
  };
}
