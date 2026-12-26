import {
  type UndoneUpdateCause,
  type UndoneUpdateMode,
  UndoneUpdateNotice,
} from '@mustardseednetworks/ui-shared/UndoneUpdateNotice';
import type { ReactElement, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../api/actionError';
import { fetchUndoneLog, type UndoneUpdate as Undone } from '../api/update';
import { useScope } from '../contexts/ScopeContext';
import { formatRoom, formatTime } from '../utils/format';

/**
 * The newer release whose update failed here and was undone: why, and when
 * automatic updates try it again. Everyone sees it. The last lines that
 * release logged are read only for an administrator, as the daemon enforces.
 */
export function UndoneUpdate({
  undone,
  mode,
}: {
  undone: Undone;
  mode: UndoneUpdateMode;
}): ReactElement {
  const { t } = useTranslation('settings');
  const { isAdmin } = useScope();
  const { version } = undone;
  const until = undone.until ? formatTime(undone.until) : '';
  const causes: Record<UndoneUpdateCause, string> = {
    start_limit: t('updates.undone.cause.start_limit', { version }),
    start_silent: t('updates.undone.cause.start_silent', { version }),
    cut_short: t('updates.undone.cause.cut_short', { version }),
    no_room: t('updates.undone.cause.no_room', { version }),
    failed: t('updates.undone.cause.failed', { version }),
  };
  return (
    <UndoneUpdateNotice
      undone={undone}
      mode={mode}
      labels={{
        title: t('updates.undone.title', { version, time: formatTime(undone.at) }),
        causes,
        waitsForNewer: t('updates.undone.waitsForNewer', { version }),
        waitsForRoom: t('updates.undone.waitsForRoom', {
          version,
          size: formatRoom(undone.room ?? 0),
        }),
        waitsUntil: t('updates.undone.waitsUntil', { version, until }),
        triedAgain: t('updates.undone.triedAgain', { version }),
        onRequestOnly: t('updates.undone.onRequestOnly', { version }),
        log: t('updates.undone.log', { version }),
      }}
      loadLog={isAdmin ? fetchUndoneLog : undefined}
      renderLogError={(error): ReactNode => (
        <p data-testid="undone-update-log-error">
          {t('updates.undone.logFailed', { reason: toActionError(error).message })}
        </p>
      )}
    />
  );
}
