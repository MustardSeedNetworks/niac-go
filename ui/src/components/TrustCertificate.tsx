import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../api/actionError';
import { downloadCertificate } from '../api/client';
import { ActionFailure } from '../ui/ActionFailure';

type Format = 'macos' | 'crt';

const FILE_NAMES: Record<Format, string> = { macos: 'niac.mobileconfig', crt: 'niac.crt' };

/**
 * Trust this certificate: downloads NIAC's certificate for the computer the
 * browser runs on, which then installs it with the person approving. Nothing
 * runs on the NIAC host, so it works from any browser.
 */
export function TrustCertificate(): ReactElement {
  const { t } = useTranslation('common');
  const [busy, setBusy] = useState<Format | null>(null);
  const [error, setError] = useState<ActionErrorValue | null>(null);
  // The certificate goes on the computer the browser runs on; lead with its form.
  const onMac = /Macintosh|Mac OS X/.test(navigator.userAgent);

  const download = async (format: Format) => {
    setBusy(format);
    setError(null);
    try {
      const blob = await downloadCertificate(format);
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = FILE_NAMES[format];
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(toActionError(err));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="stack-sm" data-testid="trust-certificate">
      <p className="text-xs text-text-muted">{t('trustCertificate.what')}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          variant={onMac ? 'primary' : 'secondary'}
          size="sm"
          loading={busy === 'macos'}
          disabled={busy !== null}
          onClick={() => void download('macos')}
          data-testid="trust-certificate-macos"
        >
          {t('trustCertificate.downloadMacos')}
        </Button>
        <Button
          variant={onMac ? 'secondary' : 'primary'}
          size="sm"
          loading={busy === 'crt'}
          disabled={busy !== null}
          onClick={() => void download('crt')}
          data-testid="trust-certificate-crt"
        >
          {t('trustCertificate.downloadCrt')}
        </Button>
      </div>
      <ul className="list-disc space-y-0.5 pl-5 text-xs text-text-muted">
        <li>{t('trustCertificate.stepsMacos')}</li>
        <li>{t('trustCertificate.stepsWindows')}</li>
        <li>{t('trustCertificate.stepsLinux')}</li>
      </ul>
      <ActionFailure error={error} data-testid="trust-certificate-error" />
    </div>
  );
}
