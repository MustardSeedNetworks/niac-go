import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { CopyButton } from '@mustardseednetworks/ui-shared/CopyButton';
import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';

interface HostCommandProps {
  /** The exact step for the daemon's platform and account, from the daemon. */
  step: Pick<HostStep, 'command' | 'shell'> & Partial<Pick<HostStep, 'file'>>;
  testId: string;
}

/**
 * One command to run on the NIAC host: where to run it (a terminal, or
 * PowerShell as administrator), the command, selectable and with a Copy
 * button, and the file it reads or creates, if any. Where the clipboard is missing or
 * refuses, the button says so and the text can still be selected by hand.
 */
export function HostCommand({ step, testId }: HostCommandProps): ReactElement {
  const { t } = useTranslation('common');
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <p data-testid={`${testId}-shell`} className="text-xs text-text-muted">
        {step.shell === 'powershell-admin'
          ? t('auth.hostCommand.powershellAdmin')
          : t('auth.hostCommand.posix')}
      </p>
      <div className="flex min-w-0 items-center gap-2 rounded border border-surface-border bg-surface-raised px-3 py-row">
        <code
          data-testid={testId}
          className="min-w-0 flex-1 select-all wrap-anywhere font-mono text-xs"
        >
          {step.command}
        </code>
        <CopyButton
          text={step.command}
          labels={{
            copy: t('auth.hostCommand.copy'),
            copied: t('auth.hostCommand.copied'),
            failed: t('actionError.copyFailed'),
          }}
          data-testid={`${testId}-copy`}
        />
      </div>
      {step.file && (
        <p data-testid={`${testId}-file`} className="break-all text-xs text-text-muted">
          {t('auth.hostCommand.file', { file: step.file })}
        </p>
      )}
    </div>
  );
}
