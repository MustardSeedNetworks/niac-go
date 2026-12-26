import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { HostCommand as CommandBox } from '@mustardseednetworks/ui-shared/HostCommand';
import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';

interface HostCommandProps {
  /** The exact step for the daemon's platform and account, from the daemon. */
  step: Pick<HostStep, 'command' | 'shell'> & Partial<Pick<HostStep, 'file'>>;
  testId: string;
}

/**
 * One command to run on the NIAC host, in NIAC's words, and the file it reads or
 * creates, if any.
 */
export function HostCommand({ step, testId }: HostCommandProps): ReactElement {
  const { t } = useTranslation('common');
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <CommandBox
        command={step.command}
        where={
          step.shell === 'powershell-admin'
            ? t('auth.hostCommand.powershellAdmin')
            : t('auth.hostCommand.posix')
        }
        labels={{
          copy: t('auth.hostCommand.copy'),
          copied: t('auth.hostCommand.copied'),
          failed: t('actionError.copyFailed'),
        }}
        data-testid={testId}
      />
      {step.file && (
        <p data-testid={`${testId}-file`} className="break-all text-xs text-text-muted">
          {t('auth.hostCommand.file', { file: step.file })}
        </p>
      )}
    </div>
  );
}
