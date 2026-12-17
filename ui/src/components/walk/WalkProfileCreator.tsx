import { Card } from '@mustardseednetworks/ui-shared/Card';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  captureWalkProfile,
  createCapturedProfile,
  importWalkProfile,
  type WalkCaptureCredentials,
  type WalkProfileReview,
} from '../../api/walk-profile-client';
import { useActionFailure } from '../../hooks/useActionFailure';
import { ActionFailure } from '../../ui/ActionFailure';
import { WalkProfileReviewForm } from './WalkProfileReviewForm';
import { WalkProfileSource } from './WalkProfileSource';

const maximumWalkBytes = 16 * 1024 * 1024;

const emptyCapture = (): WalkCaptureCredentials => ({
  target: '',
  port: 161,
  version: '2c',
  community: '',
  username: '',
  authProtocol: 'sha256',
  authPassword: '',
  privProtocol: 'aes',
  privPassword: '',
  timeoutSeconds: 20,
});

const walkFilename = (name: string) => {
  const stem = name.replace(/\.(?:snmpwalk|txt|walk)$/i, '');
  return `${stem}.walk`;
};

export function WalkProfileCreator() {
  const { t } = useTranslation('pages');
  const [mode, setMode] = useState<'import' | 'capture'>('import');
  const [file, setFile] = useState<File | null>(null);
  const [captureName, setCaptureName] = useState('captured-device.walk');
  const [capture, setCapture] = useState<WalkCaptureCredentials>(emptyCapture);
  const [review, setReview] = useState<WalkProfileReview | null>(null);
  const [busy, setBusy] = useState<'idle' | 'reading' | 'capturing' | 'creating'>('idle');
  // The server enumerates why a capture failed (#1488); ActionFailure lists each
  // finding with the next step and request ID. Cleared when the next action starts.
  const failure = useActionFailure([]);
  const [createdRole, setCreatedRole] = useState<string | null>(null);
  const controller = useRef<AbortController | null>(null);
  const fileInput = useRef<HTMLInputElement | null>(null);

  const resetResult = () => {
    setReview(null);
    setCreatedRole(null);
    failure.clear();
  };

  const runImport = async () => {
    if (!file) return;
    if (file.size > maximumWalkBytes) {
      failure.setError({ message: t('walkAnalyzer.profile.fileTooLarge') });
      return;
    }
    setBusy('reading');
    failure.clear();
    setCreatedRole(null);
    controller.current = new AbortController();
    try {
      setReview(
        await importWalkProfile(
          walkFilename(file.name),
          await file.text(),
          controller.current.signal,
        ),
      );
    } catch (caught) {
      if ((caught as Error).name !== 'AbortError') {
        failure.fail(caught);
      }
    } finally {
      controller.current = null;
      setFile(null);
      if (fileInput.current) fileInput.current.value = '';
      setBusy('idle');
    }
  };

  const runCapture = async () => {
    setBusy('capturing');
    failure.clear();
    setCreatedRole(null);
    controller.current = new AbortController();
    try {
      setReview(
        await captureWalkProfile(walkFilename(captureName), capture, controller.current.signal),
      );
    } catch (caught) {
      if ((caught as Error).name !== 'AbortError') {
        failure.fail(caught);
      }
    } finally {
      controller.current = null;
      setCapture((current) => ({
        ...current,
        community: '',
        username: '',
        authPassword: '',
        privPassword: '',
      }));
      setBusy('idle');
    }
  };

  const createProfile = async () => {
    if (!review) return;
    setBusy('creating');
    failure.clear();
    try {
      const created = await createCapturedProfile({
        role: review.profile.role,
        deviceType: review.profile.deviceType,
        vendor: review.profile.vendor,
        model: review.profile.model,
        platform: review.profile.platform,
        software: review.profile.software,
        walkName: review.walkName,
      });
      setCreatedRole(created.role);
      setReview(null);
    } catch (caught) {
      failure.fail(caught);
    } finally {
      setBusy('idle');
    }
  };

  return (
    <Card data-testid="walk-profile-creator">
      <div className="stack-lg">
        <header>
          <h2 className="heading-3 text-text-primary">{t('walkAnalyzer.profile.title')}</h2>
          <p className="text-sm text-text-muted">{t('walkAnalyzer.profile.description')}</p>
        </header>
        <WalkProfileSource
          mode={mode}
          setMode={setMode}
          file={file}
          setFile={setFile}
          fileInput={fileInput}
          capture={capture}
          setCapture={setCapture}
          captureName={captureName}
          setCaptureName={setCaptureName}
          busy={busy}
          resetResult={resetResult}
          runImport={runImport}
          runCapture={runCapture}
          cancel={() => controller.current?.abort()}
        />
        <ActionFailure error={failure.error} data-testid="walk-profile-error" />
        {createdRole && (
          <p
            role="status"
            data-testid="walk-profile-created"
            className="text-sm text-status-success"
          >
            {t('walkAnalyzer.profile.created', { role: createdRole })}
          </p>
        )}
        {review && (
          <WalkProfileReviewForm
            review={review}
            setReview={setReview}
            creating={busy === 'creating'}
            createProfile={createProfile}
          />
        )}
      </div>
    </Card>
  );
}
