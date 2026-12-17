import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Activity, Download, FileCog } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { fetchConfig } from '../../api/client';
import { iconSizes } from '../../constants/sizes';
import { useActionFailure } from '../../hooks/useActionFailure';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';

interface RunningActionsProps {
  /** Keys the download refusal to this run, so it goes when the run does. */
  startedAt?: string;
  stopping: boolean;
  onStop: () => void;
}

/**
 * RunningActions — what an operator does with a running scenario, together on
 * the status band at the top of the Simulation page: Stop, its devices, and
 * its document. Nothing about the scenario can push them off the screen.
 */
export function RunningActions({ startedAt, stopping, onStop }: RunningActionsProps) {
  const { t } = useTranslation('pages');
  const downloadFailure = useActionFailure([startedAt]);
  const navigate = useNavigate();

  const handleDownload = async () => {
    downloadFailure.clear();
    try {
      const doc = await fetchConfig();
      const blob = new Blob([doc.content], { type: 'application/x-yaml' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = doc.filename || 'niac-config.yaml';
      link.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      downloadFailure.fail(err);
    }
  };

  return (
    <div className="stack-xs">
      <div className="flex flex-wrap gap-default">
        {/* Stopping is the primary action while a scenario runs: red
              because it ends the run, confirmed before it fires. */}
        <ActionButton
          action="stop"
          variant="destructive"
          disabled={stopping}
          onClick={onStop}
          data-testid="runtime-stop"
          icon={<Activity className={iconSizes.md} />}
        >
          {stopping ? t('runtime.running.stoppingLabel') : t('runtime.running.stopButton')}
        </ActionButton>
        <Button
          variant="ghost"
          icon={<FileCog className={iconSizes.md} />}
          onClick={() => navigate('/devices')}
          data-testid="runtime-view-devices"
        >
          {t('runtime.running.viewDevices')}
        </Button>
        <ActionButton
          variant="ghost"
          icon={<Download className={iconSizes.md} />}
          onClick={handleDownload}
          data-testid="runtime-download-yaml"
          title={t('runtime.running.downloadYamlTitle')}
        >
          {t('runtime.running.downloadYaml')}
        </ActionButton>
      </div>
      <ActionFailure error={downloadFailure.error} data-testid="runtime-download-error" />
    </div>
  );
}
