/**
 * TrustCertificate — the fleet's TrustCertificate with NIAC's certificate
 * route and copy. The file goes to the computer the browser runs on, which
 * installs it with the person approving there; nothing runs on the NIAC host,
 * so it works from any browser.
 */

import {
  type CertificateFile,
  type CertificateFormat,
  TrustCertificate as SharedTrustCertificate,
} from '@mustardseednetworks/ui-shared/TrustCertificate';
import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../api/actionError';
import { downloadCertificate } from '../api/client';
import { ActionFailure } from '../ui/ActionFailure';

const FILE_NAMES: Record<CertificateFormat, string> = {
  macos: 'niac.mobileconfig',
  crt: 'niac.crt',
};

async function fetchCertificate(format: CertificateFormat): Promise<CertificateFile> {
  return {
    blob: await downloadCertificate(format),
    filename: FILE_NAMES[format],
  };
}

export function TrustCertificate(): ReactElement {
  const { t } = useTranslation('common');
  return (
    <SharedTrustCertificate
      labels={{
        what: t('trustCertificate.what'),
        downloadMacos: t('trustCertificate.downloadMacos'),
        downloadCrt: t('trustCertificate.downloadCrt'),
        stepsMacos: t('trustCertificate.stepsMacos'),
        stepsWindows: t('trustCertificate.stepsWindows'),
        stepsLinux: t('trustCertificate.stepsLinux'),
      }}
      fetchCertificate={fetchCertificate}
      renderError={(error) => (
        <ActionFailure error={toActionError(error)} data-testid="trust-certificate-error" />
      )}
    />
  );
}
