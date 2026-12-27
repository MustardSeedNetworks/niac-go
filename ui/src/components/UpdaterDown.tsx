import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import type { UpdaterDown as Down, UpdaterUnavailable } from '../api/update';
import { HostCommand } from './auth/HostCommand';

/**
 * Why the updater on this host would not take an install or a rollback, and what
 * helps: the package again, the command that switches it on, or its log and the
 * command that starts it again. Only an administrator gets the reason.
 */
export function UpdaterDown({ down }: { down: Down | UpdaterUnavailable }): ReactElement {
  const { t } = useTranslation('settings');
  if (down.state === 'unavailable') {
    return (
      <Alert tone="warning" title={t('updates.updater.title')} data-testid="updater-down">
        <p>{t('updates.updater.unavailable')}</p>
      </Alert>
    );
  }
  const { name, shell = 'posix' } = down;
  const text = {
    missing: t('updates.updater.missing', { name }),
    off: t('updates.updater.off', { name }),
    failed: t('updates.updater.failed', { name }),
  }[down.state];
  return (
    <Alert tone="error" title={t('updates.updater.title')} data-testid="updater-down">
      <div className="stack-sm">
        <p>{text}</p>
        {down.log && (
          <>
            <p>{t('updates.updater.log')}</p>
            <HostCommand step={{ command: down.log, shell }} testId="updater-log" />
          </>
        )}
        {down.fix && (
          <>
            {down.log && <p>{t('updates.updater.again')}</p>}
            <HostCommand step={{ command: down.fix, shell }} testId="updater-fix" />
          </>
        )}
        <p>{t('updates.updater.retry')}</p>
      </div>
    </Alert>
  );
}
