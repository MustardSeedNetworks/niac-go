import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { AlertCircle, FileArchive, PackageCheck, Upload, X } from 'lucide-react';
import { useCallback, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { isApiError } from '../../api/errors';
import { installContentBundleWithProgress } from '../../api/library-client';
import { iconSizes } from '../../constants/sizes';
import { useActionFailure } from '../../hooks/useActionFailure';
import { useToast } from '../../hooks/useToast';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { SmallText } from '../../ui/Typography';
import { fileToBase64 } from '../../utils/file';
import { formatBytes } from '../../utils/format';

/**
 * ContentBundleUploader — the UI upload path for a content bundle
 * (gzip-tar mirroring the library layout: networks/, walks/, pcaps/),
 * i.e. the air-gapped/manual install counterpart to
 * `niac content install --bundle` (#897 L3b). POSTs to
 * /api/v1/library/install, which is admin-scoped like config/import — the
 * caller is expected to gate this behind <RequireScope min="admin">.
 *
 * Self-contained (owns its own upload state) rather than split into a
 * presentational component + page-level orchestration like the PCAP
 * uploader: there's no follow-on analysis view here, just "pick a file,
 * install it, see the result."
 */

/** Advertised max: mirrors internal/api's MaxLibraryBundleUploadSize (512MB
 * raw gzip-tar). The server enforces its own hard cap independently. */
const MAX_BUNDLE_SIZE = 512 * 1024 * 1024;

const ACCEPTED_EXTENSIONS = ['.tar.gz', '.tgz'];

function validateFile(file: File, invalidTypeMsg: string, tooLargeMsg: string, emptyMsg: string) {
  const name = file.name.toLowerCase();
  if (!ACCEPTED_EXTENSIONS.some((ext) => name.endsWith(ext))) {
    return invalidTypeMsg;
  }
  if (file.size > MAX_BUNDLE_SIZE) {
    return tooLargeMsg;
  }
  if (file.size === 0) {
    return emptyMsg;
  }
  return null;
}

export function ContentBundleUploader() {
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const titleId = useId();
  const { addToast } = useToast();

  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  // Why the daemon refused the bundle; kept until another file is chosen.
  const installFailure = useActionFailure([selectedFile]);
  const [validationError, setValidationError] = useState<string | null>(null);
  const [installing, setInstalling] = useState(false);
  const [uploadProgress, setUploadProgress] = useState<number | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const handleFileChange = useCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      const file = event.target.files?.[0];
      if (!file) {
        return;
      }
      const error = validateFile(
        file,
        t('libraryFiles.installBundle.invalidFileType', {
          extensions: ACCEPTED_EXTENSIONS.join(', '),
        }),
        t('libraryFiles.installBundle.fileTooLarge', { size: formatBytes(MAX_BUNDLE_SIZE) }),
        t('libraryFiles.installBundle.fileEmpty'),
      );
      if (error) {
        if (fileInputRef.current) {
          fileInputRef.current.value = '';
        }
        setValidationError(error);
        setSelectedFile(null);
        return;
      }
      setValidationError(null);
      setSelectedFile(file);
    },
    [t],
  );

  const handleClear = useCallback(() => {
    setSelectedFile(null);
    setValidationError(null);
    if (fileInputRef.current) {
      fileInputRef.current.value = '';
    }
  }, []);

  const handleInstall = useCallback(async () => {
    if (!selectedFile) {
      return;
    }
    setInstalling(true);
    setValidationError(null);
    installFailure.clear();
    setUploadProgress(0);
    try {
      const data = await fileToBase64(selectedFile);
      const result = await installContentBundleWithProgress(
        { filename: selectedFile.name, data },
        setUploadProgress,
      );
      addToast({
        type: 'success',
        title: t('libraryFiles.installBundle.installSuccessTitle'),
        message: t('libraryFiles.installBundle.installSuccessMessage', {
          networks: result.perKind.networks ?? 0,
          walks: result.perKind.walks ?? 0,
          pcaps: result.perKind.pcaps ?? 0,
        }),
      });
      handleClear();
    } catch (err) {
      if (isApiError(err) && (err.status === 413 || err.field === 'body')) {
        // The daemon's message names its limit.
        setValidationError(err.message);
      } else {
        installFailure.fail(err);
      }
    } finally {
      setInstalling(false);
      setUploadProgress(null);
    }
  }, [selectedFile, addToast, installFailure.clear, installFailure.fail, t, handleClear]);

  return (
    <Card data-testid="content-bundle-uploader">
      <div className="stack-lg">
        <div>
          {/* The first section under the page's h1. */}
          <h2 id={titleId} className="heading-4">
            {t('libraryFiles.installBundle.title')}
          </h2>
          <SmallText className="text-text-muted">
            {t('libraryFiles.installBundle.description')}
          </SmallText>
        </div>

        {/* The native file picker; there is no shared file input. */}
        <input
          ref={fileInputRef}
          type="file"
          accept=".tar.gz,.tgz"
          aria-labelledby={titleId}
          onChange={handleFileChange}
          className="hidden"
          data-testid="content-bundle-file-input"
        />

        <div className="flex flex-wrap items-center gap-compact">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => fileInputRef.current?.click()}
            disabled={installing}
            icon={<Upload className={iconSizes.md} />}
            data-testid="content-bundle-browse"
          >
            {t('libraryFiles.installBundle.browseButton')}
          </Button>

          {selectedFile && (
            <span className="inline-flex items-center gap-compact rounded-lg border border-surface-border bg-surface-base/50 px-cell py-1 text-xs text-text-primary">
              <FileArchive className={`${iconSizes.sm} text-brand-accent`} />
              {selectedFile.name} ({formatBytes(selectedFile.size)})
              <Button
                variant="ghost"
                size="sm"
                onClick={handleClear}
                disabled={installing}
                aria-label={tCommon('buttons.clear')}
              >
                <X className={iconSizes.sm} />
              </Button>
            </span>
          )}

          <ActionButton
            variant="primary"
            action="admin"
            size="sm"
            onClick={() => void handleInstall()}
            disabled={!selectedFile || installing}
            icon={<PackageCheck className={iconSizes.md} />}
            data-testid="content-bundle-install"
          >
            {installing
              ? t('libraryFiles.installBundle.installingButton')
              : t('libraryFiles.installBundle.installButton')}
          </ActionButton>
        </div>

        <SmallText className="text-text-muted">
          {t('libraryFiles.installBundle.maxFileSizeLabel', { size: formatBytes(MAX_BUNDLE_SIZE) })}
        </SmallText>

        {uploadProgress !== null && (
          <div className="stack-sm" data-testid="content-bundle-progress">
            <SmallText className="text-text-muted">
              {t('libraryFiles.installBundle.uploadingProgress', { percent: uploadProgress })}
            </SmallText>
            <div
              className="h-2 w-full overflow-hidden rounded-full bg-surface-base/60"
              role="progressbar"
              aria-valuenow={uploadProgress}
              aria-valuemin={0}
              aria-valuemax={100}
            >
              <div
                className="h-full rounded-full bg-brand-accent transition-[width] duration-150"
                style={{ width: `${uploadProgress}%` }}
                data-testid="content-bundle-progress-bar"
              />
            </div>
          </div>
        )}

        <ActionFailure error={installFailure.error} data-testid="content-bundle-install-error" />

        {validationError && (
          <div
            className="flex items-center gap-compact rounded-lg border border-status-error/30 bg-status-error/20 pad-sm"
            data-testid="content-bundle-error"
          >
            <AlertCircle className={`${iconSizes.lg} flex-shrink-0 text-status-error`} />
            <SmallText className="text-status-error-strong">{validationError}</SmallText>
          </div>
        )}
      </div>
    </Card>
  );
}

export default ContentBundleUploader;
