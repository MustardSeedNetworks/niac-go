import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';

interface HostCommandProps {
  /** The exact step for the daemon's platform and account, from the daemon. */
  step: HostStep;
  testId: string;
}

/**
 * One command to run on the NIAC host: where to run it (a terminal, or
 * PowerShell as administrator), the command, selectable and with a Copy
 * button, and the file it reads or creates. Where the clipboard is missing or
 * refuses, the text can still be selected by hand.
 */
export function HostCommand({ step, testId }: HostCommandProps): ReactElement {
  const { t } = useTranslation('common');
  const [copied, setCopied] = useState(false);
  const copy = () => {
    navigator.clipboard?.writeText(step.command).then(
      () => setCopied(true),
      () => undefined,
    );
  };
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <p data-testid={`${testId}-shell`} className="text-xs text-text-muted">
        {step.shell === 'powershell-admin'
          ? t('auth.hostCommand.powershellAdmin')
          : t('auth.hostCommand.posix')}
      </p>
      <div className="flex min-w-0 items-center gap-2 rounded border border-surface-border bg-bg-elevated px-3 py-row">
        <code
          data-testid={testId}
          className="min-w-0 flex-1 select-all break-all font-mono text-xs"
        >
          {step.command}
        </code>
        <Button size="sm" onClick={copy} data-testid={`${testId}-copy`}>
          {copied ? t('auth.hostCommand.copied') : t('auth.hostCommand.copy')}
        </Button>
      </div>
      <p data-testid={`${testId}-file`} className="break-all text-xs text-text-muted">
        {t('auth.hostCommand.file', { file: step.file })}
      </p>
    </div>
  );
}
