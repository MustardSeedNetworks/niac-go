import { RestartProgress } from '@mustardseednetworks/auth-ui/restart-progress';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import {
  type ReactElement,
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../api/actionError';
import { getRecoveryStatus, getSetupStatus, type RecoveryStatus } from '../api/auth';
import { AUTH_DISCONNECT_EVENT, AUTH_FAILURE_EVENT, resetSession } from '../api/requestCore';
import {
  probeVersion,
  RESTART_ABANDONED_EVENT,
  RESTART_PENDING_EVENT,
  RESTARTING_EVENT,
} from '../api/restart';
import { type DisconnectDetail, fetchSession, signOut } from '../api/session';
import { ActionFailure } from '../ui/ActionFailure';
import { warnOnce } from '../utils/diagnostics';
import { RecoveryForm } from './auth/AuthForms';
import { PasskeyRecoveryPage } from './auth/PasskeyRecoveryPage';
import { recoveredText } from './auth/recoveredText';
import { SetupPage } from './auth/SetupPage';
import { SignInPage } from './auth/SignInPage';

interface AuthGateProps {
  children: ReactNode;
  /** The setup code a first-run link carried (`/setup#code=`), taken before render. */
  setupCode?: string | undefined;
}

type GateState =
  | { step: 'checking' }
  | { step: 'unreachable'; error: ActionErrorValue }
  | { step: 'setup' }
  | { step: 'login'; recovery: RecoveryStatus | null }
  | { step: 'recovery'; recovery: RecoveryStatus }
  | { step: 'passkey-recovery' }
  | { step: 'sign-out-unconfirmed' }
  | { step: 'restarting'; since: string }
  | { step: 'authenticated' };

/**
 * Refusals the daemon explains in its own words: setup with no setup code names
 * the log and `niac setup`, and a session refresh can be limited or lose to
 * another tab. Anything else is worded as a failed connection.
 */
const EXPLAINED_CODES: ReadonlySet<string> = new Set(['unavailable', 'rate_limited', 'conflict']);

/**
 * AuthGate shows the app only to a signed-in administrator. A daemon with no
 * account yet shows first-run setup (proved by the setup code on the host);
 * otherwise sign-in, with password recovery offered by passkey, or once the
 * operator has asked for a token on the host. The session is an HttpOnly cookie, so the
 * gate only ever learns whether one exists.
 */
export function AuthGate({ children, setupCode }: AuthGateProps): ReactElement {
  const { t } = useTranslation('common');
  const [state, setState] = useState<GateState>({ step: 'checking' });
  const [notice, setNotice] = useState('');
  // While NIAC restarts, the requests that fail because the session ended are
  // expected; the restart screen, not "session expired", is what to show.
  const restarting = useRef(false);
  // A request sent before a sign-out can be refused after it. That session was
  // ended on purpose, so there is nothing to report.
  const signedOutHere = useRef(false);

  const showSignIn = useCallback(async () => {
    try {
      const setup = await getSetupStatus();
      if (setup.needsSetup) {
        setState({ step: 'setup' });
        return;
      }
      const recovery = await getRecoveryStatus().catch((err: unknown) => {
        // Recovery is an extra on the sign-in screen; sign-in works without it.
        warnOnce('recovery-status', err);
        return null;
      });
      setState({ step: 'login', recovery });
    } catch (err) {
      setState({ step: 'unreachable', error: toActionError(err) });
    }
  }, []);

  const checkSession = useCallback(async () => {
    try {
      if (await fetchSession()) {
        signedOutHere.current = false;
        setState({ step: 'authenticated' });
      } else {
        await showSignIn();
      }
    } catch (err) {
      // Nothing was decided about the session, so Retry asks about it again.
      setState({ step: 'unreachable', error: toActionError(err) });
    }
  }, [showSignIn]);

  useEffect(() => {
    void checkSession();
  }, [checkSession]);

  useEffect(() => {
    const restartAccepted = (event: Event) => {
      restarting.current = true;
      resetSession();
      setState({ step: 'restarting', since: (event as CustomEvent<string>).detail });
    };
    const pending = () => {
      restarting.current = true;
    };
    const abandoned = () => {
      restarting.current = false;
    };
    window.addEventListener(RESTART_PENDING_EVENT, pending);
    window.addEventListener(RESTART_ABANDONED_EVENT, abandoned);
    window.addEventListener(RESTARTING_EVENT, restartAccepted);
    return () => {
      window.removeEventListener(RESTART_PENDING_EVENT, pending);
      window.removeEventListener(RESTART_ABANDONED_EVENT, abandoned);
      window.removeEventListener(RESTARTING_EVENT, restartAccepted);
    };
  }, []);

  // restarting stays set until the next sign-in: a request sent to the old
  // daemon can be refused by the new one after sign-in is on screen, and that
  // refusal is the same ended session, not a second one to report.
  const restarted = useCallback(() => {
    setNotice(t('restart.done'));
    void showSignIn();
  }, [showSignIn, t]);
  const restartCopy = useMemo(
    () => ({
      restarting: t('restart.restarting'),
      restartingDetail: t('restart.restartingDetail'),
      slowMessage: t('restart.slowMessage'),
      slowHint: t('restart.slowHint'),
      keepWaiting: t('restart.keepWaiting'),
    }),
    [t],
  );

  useEffect(() => {
    const expired = () => {
      if (restarting.current || signedOutHere.current) return;
      resetSession();
      setNotice(t('auth.sessionExpired'));
      void showSignIn();
    };
    const signedOut = (event: Event) => {
      const confirmed =
        (event as CustomEvent<DisconnectDetail | undefined>).detail?.confirmed ?? true;
      signedOutHere.current = true;
      setNotice('');
      // The session may still be live. Signing in over it could hand this
      // browser back to it, so there is no form until the daemon has ended it.
      if (confirmed) void showSignIn();
      else setState({ step: 'sign-out-unconfirmed' });
    };
    window.addEventListener(AUTH_FAILURE_EVENT, expired);
    window.addEventListener(AUTH_DISCONNECT_EVENT, signedOut);
    return () => {
      window.removeEventListener(AUTH_FAILURE_EVENT, expired);
      window.removeEventListener(AUTH_DISCONNECT_EVENT, signedOut);
    };
  }, [showSignIn, t]);

  // Sign-in and setup answer with the session cookies; the app takes over.
  const signedIn = () => {
    restarting.current = false;
    signedOutHere.current = false;
    setNotice('');
    setState({ step: 'authenticated' });
  };

  switch (state.step) {
    case 'authenticated':
      return <>{children}</>;
    case 'restarting':
      return (
        <RestartProgress
          since={state.since}
          probe={probeVersion}
          onBack={restarted}
          copy={restartCopy}
        />
      );
    case 'checking':
      return (
        <main className="grid min-h-screen place-items-center bg-surface-base text-text-primary">
          <p role="status">{t('auth.checking')}</p>
        </main>
      );
    case 'unreachable':
      return (
        <main className="grid min-h-screen place-items-center bg-surface-base px-4 text-text-primary">
          <div className="w-full max-w-md" data-testid="auth-unreachable">
            <ActionFailure
              error={
                state.error.code !== undefined && EXPLAINED_CODES.has(state.error.code)
                  ? state.error
                  : { ...state.error, message: t('auth.connectionFailed') }
              }
              onRetry={() => {
                setState({ step: 'checking' });
                void checkSession();
              }}
              data-testid="auth-unreachable-error"
            />
          </div>
        </main>
      );
    case 'sign-out-unconfirmed':
      return (
        <main className="grid min-h-screen place-items-center bg-surface-base px-4 text-text-primary">
          <div className="w-full max-w-md">
            <ActionFailure
              error={{
                message: t('auth.signOutUnconfirmed'),
                hint: t('auth.signOutUnconfirmedHint'),
              }}
              onRetry={() => void signOut()}
              data-testid="sign-out-unconfirmed"
            />
          </div>
        </main>
      );
    case 'setup':
      return (
        <SetupPage code={setupCode} onSetUp={signedIn} onAlreadySetUp={() => void showSignIn()} />
      );
    case 'recovery':
      return (
        <RecoveryForm
          status={state.recovery}
          onRecovered={(kept) => {
            setNotice(recoveredText(t, kept));
            setState({ step: 'login', recovery: null });
          }}
          onBack={() => setState({ step: 'login', recovery: state.recovery })}
        />
      );
    case 'passkey-recovery':
      return (
        <PasskeyRecoveryPage
          onSignIn={() => {
            setNotice('');
            void showSignIn();
          }}
        />
      );
    case 'login':
      return (
        <SignInPage
          notice={notice}
          recovery={state.recovery}
          onSignedIn={signedIn}
          onRecover={() => {
            if (state.recovery) setState({ step: 'recovery', recovery: state.recovery });
          }}
          onPasskeyRecover={() => setState({ step: 'passkey-recovery' })}
        />
      );
  }
}
