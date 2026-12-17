import { type UseActionError, useActionError } from '@mustardseednetworks/ui-shared/useActionError';
import { toActionError } from '../api/actionError';

export interface UseActionFailure extends UseActionError {
  /** Records what a handler's own `catch` caught, for handlers that cannot use `run`. */
  fail: (thrown: unknown) => void;
}

/**
 * The failure of one action, kept beside that action until the inputs it read
 * change. `run(fn)` resolves to `{ok, ...}` instead of throwing, so a handler
 * that has more to do on success branches on `ok`.
 */
export function useActionFailure(inputs: readonly unknown[]): UseActionFailure {
  const failure = useActionError(inputs, { normalise: toActionError });
  return { ...failure, fail: (thrown) => failure.setError(toActionError(thrown)) };
}
