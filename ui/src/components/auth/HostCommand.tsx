import { type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '../../shared/Button';

interface HostCommandProps {
  /** The exact command for the daemon's platform and account, from the daemon. */
  command: string;
  testId: string;
}

/**
 * One command to run in a terminal on the NIAC host, selectable and with a Copy
 * button. Where the clipboard is missing or refuses, the text can still be
 * selected by hand.
 */
export function HostCommand({ command, testId }: HostCommandProps): ReactElement {
  const { t } = useTranslation('common');
  const [copied, setCopied] = useState(false);
  const copy = () => {
    navigator.clipboard?.writeText(command).then(
      () => setCopied(true),
      () => undefined,
    );
  };
  return (
    <div className="flex min-w-0 items-center gap-2 rounded border border-surface-border bg-bg-elevated px-3 py-row">
      <code data-testid={testId} className="min-w-0 flex-1 select-all break-all font-mono text-xs">
        {command}
      </code>
      <Button size="sm" onClick={copy} data-testid={`${testId}-copy`}>
        {copied ? t('auth.hostCommand.copied') : t('auth.hostCommand.copy')}
      </Button>
    </div>
  );
}
