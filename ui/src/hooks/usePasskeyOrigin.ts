import { useEffect, useState } from 'react';
import { getPasskeyOrigin } from '../api/auth';

/**
 * Whether this page can use NIAC's passkeys. A passkey is bound to the one
 * origin the daemon was started with (--public-origin, else
 * https://localhost on its port), so a page reached at another address —
 * an IP, another host name, a proxy — cannot create or use one.
 */
export type PasskeyAvailability =
  | { status: 'loading' }
  | { status: 'off' }
  | { status: 'available' }
  | { status: 'wrong-origin'; origin: string };

export function passkeyAvailability(origin: string, pageOrigin: string): PasskeyAvailability {
  if (origin === '') return { status: 'off' };
  return origin === pageOrigin ? { status: 'available' } : { status: 'wrong-origin', origin };
}

export function usePasskeyOrigin(): PasskeyAvailability {
  const [availability, setAvailability] = useState<PasskeyAvailability>({ status: 'loading' });
  useEffect(() => {
    const controller = new AbortController();
    getPasskeyOrigin(controller.signal).then(
      (origin) => setAvailability(passkeyAvailability(origin, window.location.origin)),
      () => {
        if (!controller.signal.aborted) setAvailability({ status: 'off' });
      },
    );
    return () => controller.abort();
  }, []);
  return availability;
}
