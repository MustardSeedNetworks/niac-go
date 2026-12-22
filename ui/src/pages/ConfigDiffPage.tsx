import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { AlertCircle, FileCheck, GitCompare, Layers, X } from 'lucide-react';
import { useCallback, useMemo, useState } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { mergeConfigs as apiMergeConfigs } from '../api/client';
import { isApiError } from '../api/errors';
import {
  computeDiff,
  type DiffBlock,
  DiffViewer,
  generateMergedContent,
  type MergeDecision,
} from '../components/config/DiffViewer';
import { MergeControls, MergePreviewModal } from '../components/config/MergeControls';
import { iconSizes } from '../constants/sizes';
import { ActionButton } from '../ui/ActionButton';
import { H2, P, SmallText } from '../ui/Typography';
import { FileUploadZone, type UploadedFile } from './config-diff/FileUploadZone';

/**
 * Config Diff/Merge Page
 *
 * Allows users to:
 * - Upload two YAML config files
 * - View side-by-side diff with syntax highlighting
 * - Make merge decisions for each change
 * - Export the merged result
 */
export function ConfigDiffPage() {
  const permission = useActionPermission('edit');
  const { t } = useTranslation('pages');
  // File state
  const [leftFile, setLeftFile] = useState<UploadedFile | null>(null);
  const [rightFile, setRightFile] = useState<UploadedFile | null>(null);

  // Merge state
  const [mergeDecisions, setMergeDecisions] = useState<Map<string, MergeDecision>>(new Map());

  // UI state
  const [message, setMessage] = useState<{
    type: 'success' | 'error';
    text: string;
  } | null>(null);
  const [showPreview, setShowPreview] = useState(false);

  // Compute diff blocks for merge controls
  const diffBlocks = useMemo<DiffBlock[]>(() => {
    if (!(leftFile && rightFile)) {
      return [];
    }
    return computeDiff(leftFile.content, rightFile.content);
  }, [leftFile, rightFile]);

  // Generate merged content
  const mergedContent = useMemo(() => {
    if (!(leftFile && rightFile)) {
      return '';
    }
    return generateMergedContent(leftFile.content, rightFile.content, mergeDecisions);
  }, [leftFile, rightFile, mergeDecisions]);

  // Handle file uploads
  const handleLeftFileUpload = useCallback((file: UploadedFile) => {
    setLeftFile(file);
    setMergeDecisions(new Map());
    setMessage(null);
  }, []);

  const handleRightFileUpload = useCallback((file: UploadedFile) => {
    setRightFile(file);
    setMergeDecisions(new Map());
    setMessage(null);
  }, []);

  // Handle merge decisions
  const handleMergeDecision = useCallback((blockId: string, choice: MergeDecision['choice']) => {
    setMergeDecisions((prev) => {
      const next = new Map(prev);
      next.set(blockId, { blockId, choice });
      return next;
    });
  }, []);

  // Accept all from left
  const handleAcceptAllLeft = useCallback(() => {
    const changedBlocks = diffBlocks.filter((b) => b.type !== 'unchanged');
    const decisions = new Map<string, MergeDecision>();
    for (const block of changedBlocks) {
      decisions.set(block.id, { blockId: block.id, choice: 'left' });
    }
    setMergeDecisions(decisions);
    setMessage({
      type: 'success',
      text: t('configDiff.acceptAllLeftMessage'),
    });
  }, [diffBlocks, t]);

  // Accept all from right
  const handleAcceptAllRight = useCallback(() => {
    const changedBlocks = diffBlocks.filter((b) => b.type !== 'unchanged');
    const decisions = new Map<string, MergeDecision>();
    for (const block of changedBlocks) {
      decisions.set(block.id, { blockId: block.id, choice: 'right' });
    }
    setMergeDecisions(decisions);
    setMessage({
      type: 'success',
      text: t('configDiff.acceptAllRightMessage'),
    });
  }, [diffBlocks, t]);

  // Reset all decisions
  const handleReset = useCallback(() => {
    setMergeDecisions(new Map());
    setMessage({ type: 'success', text: t('configDiff.resetMessage') });
  }, [t]);

  // Clear both loaded files and all merge decisions to start over
  const handleClearAll = useCallback(() => {
    setLeftFile(null);
    setRightFile(null);
    setMergeDecisions(new Map());
    setMessage(null);
  }, []);

  // Export merged content
  const handleExport = useCallback(() => {
    if (!mergedContent) {
      return;
    }

    const blob = new Blob([mergedContent], { type: 'text/yaml' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;

    // Generate filename from source files
    const baseName = leftFile?.name.replace(/\.(yaml|yml)$/i, '') || 'config';
    link.download = `${baseName}-merged.yaml`;

    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);

    setMessage({
      type: 'success',
      text: t('configDiff.exportSuccessMessage'),
    });
  }, [mergedContent, leftFile, t]);

  // Show preview modal
  const handlePreview = useCallback(() => {
    setShowPreview(true);
  }, []);

  // Check if both files are loaded
  const hasFiles = leftFile !== null && rightFile !== null;

  return (
    <div className="stack-xl">
      {/* Header section */}
      <Card>
        <div className="stack-lg">
          {/* Page-level "Compare & Merge" title + description live in
           * PageHeader (rendered by App.tsx via pageRegistry.title /
           * .description). Duplicating them inside the Card creates a
           * strict-mode heading conflict (PageHeader h1 + Card h2 both
           * matched getByRole('heading', { name: /compare & merge/i })).
           * The Card now opens straight into its actions; the changes
           * counter remains on the right when files are present. */}
          {hasFiles && (
            <div className="flex items-center justify-end gap-compact">
              <CategoryChip
                label={t('configDiff.changesCount', {
                  count: diffBlocks.filter((b) => b.type !== 'unchanged').length,
                })}
              />
            </div>
          )}

          {/* Status message */}
          {message && (
            <div
              className={`flex items-center gap-compact rounded-lg pad-sm ${
                message.type === 'success'
                  ? 'border border-status-success/30 bg-status-success/10 text-status-success-strong'
                  : 'border border-status-error/30 bg-status-error/10 text-status-error-strong'
              }`}
              role="alert"
              data-testid="config-diff-message"
            >
              {message.type === 'success' ? (
                <FileCheck className={iconSizes.md} />
              ) : (
                <AlertCircle className={iconSizes.md} />
              )}
              <span>{message.text}</span>
              <Button
                variant="ghost"
                size="sm"
                iconOnly
                className="ml-auto"
                onClick={() => setMessage(null)}
                aria-label={t('configDiff.dismissMessage')}
                icon={<X className={iconSizes.md} />}
              />
            </div>
          )}
        </div>
      </Card>

      {/* File upload section */}
      <div className="grid gap-spacious lg:grid-cols-2">
        <Card>
          <div className="stack-lg">
            <div className="flex-between">
              <H2 className="text-lg" data-testid="diff-panel-original-title">
                {t('configDiff.originalFileTitle')}
              </H2>
              {leftFile && <CategoryChip label={t('configDiff.sourceTag')} />}
            </div>
            <FileUploadZone
              label={t('configDiff.uploadOriginalLabel')}
              inputTestId="config-diff-original"
              file={leftFile}
              onFileUpload={handleLeftFileUpload}
              onClear={() => {
                setLeftFile(null);
                setMergeDecisions(new Map());
              }}
            />
          </div>
        </Card>

        <Card>
          <div className="stack-lg">
            <div className="flex-between">
              <H2 className="text-lg" data-testid="diff-panel-modified-title">
                {t('configDiff.modifiedFileTitle')}
              </H2>
              {rightFile && <StatusPill tone="success" label={t('configDiff.changesTag')} />}
            </div>
            <FileUploadZone
              label={t('configDiff.uploadModifiedLabel')}
              inputTestId="config-diff-modified"
              file={rightFile}
              onFileUpload={handleRightFileUpload}
              onClear={() => {
                setRightFile(null);
                setMergeDecisions(new Map());
              }}
            />
          </div>
        </Card>
      </div>

      {/* Diff viewer section */}
      {hasFiles && (
        <>
          <Card>
            <div className="stack-lg">
              <H2 className="flex items-center gap-compact">
                <GitCompare className={`${iconSizes.lg} text-status-info`} />
                {t('configDiff.sideBySideComparison')}
              </H2>
              <DiffViewer
                leftContent={leftFile.content}
                rightContent={rightFile.content}
                leftLabel={leftFile.name}
                rightLabel={rightFile.name}
                mergeDecisions={mergeDecisions}
                onMergeDecision={handleMergeDecision}
                showMergeControls={true}
              />
            </div>
          </Card>

          {/* Merge controls */}
          <MergeControls
            diffBlocks={diffBlocks}
            mergeDecisions={mergeDecisions}
            onAcceptAllLeft={handleAcceptAllLeft}
            onAcceptAllRight={handleAcceptAllRight}
            onReset={handleReset}
            onClearAll={handleClearAll}
            onExport={handleExport}
            onPreview={handlePreview}
            leftLabel={leftFile.name}
            rightLabel={rightFile.name}
          />

          {/* Server-side overlay merge (CLI parity) */}
          <Card>
            <div className="stack">
              <div className="flex items-start justify-between gap-comfortable">
                <div>
                  <H2 className="mb-tight flex items-center gap-compact text-lg">
                    <Layers className={`${iconSizes.lg} text-brand-accent`} />
                    {t('configDiff.serverSideMergeTitle')}
                  </H2>
                  <P className="text-sm text-text-muted">
                    <Trans
                      i18nKey="configDiff.serverSideMergeDescription"
                      ns="pages"
                      components={{ code: <code /> }}
                    />
                  </P>
                </div>
                <ActionButton
                  variant="primary"
                  action="edit"
                  data-testid="config-diff-server-merge"
                  onClick={async () => {
                    if (permission.disabled) return;
                    if (!(leftFile && rightFile)) return;
                    try {
                      const result = await apiMergeConfigs({
                        base: leftFile.content,
                        overlay: rightFile.content,
                      });
                      const blob = new Blob([result.merged], { type: 'application/x-yaml' });
                      const url = URL.createObjectURL(blob);
                      const link = document.createElement('a');
                      link.href = url;
                      const baseName = leftFile.name.replace(/\.(yaml|yml)$/i, '');
                      link.download = `${baseName}-overlay-merged.yaml`;
                      link.click();
                      URL.revokeObjectURL(url);
                      const summary = t('configDiff.serverMergeSuccessMessage', {
                        baseDevices: result.baseDevices,
                        overlayDevices: result.overlayDevices,
                        mergedDevices: result.mergedDevices,
                      });
                      const entries = result.replaced
                        .map(({ section, name }) => `${section} ${name}`.trim())
                        .join(', ');
                      setMessage({
                        type: 'success',
                        text: entries
                          ? `${summary}. ${t('configDiff.serverMergeReplacedMessage', { entries })}`
                          : summary,
                      });
                    } catch (err) {
                      const findings = isApiError(err)
                        ? err.details.map((detail) => detail.issue)
                        : [];
                      setMessage({
                        type: 'error',
                        text: t('configDiff.serverMergeFailedMessage', {
                          error: [(err as Error).message, ...findings].join(' '),
                        }),
                      });
                    }
                  }}
                >
                  {t('configDiff.runServerMergeButton')}
                </ActionButton>
              </div>
            </div>
          </Card>
        </>
      )}

      {/* Empty state when no files */}
      {!hasFiles && (
        <Card>
          <div className="text-center">
            <GitCompare className={`mx-auto ${iconSizes['3xl']} text-text-disabled`} />
            <H2 className="mt-content mb-2">{t('configDiff.readyToCompareTitle')}</H2>
            <P className="text-text-muted max-w-md mx-auto">
              {t('configDiff.emptyStateDescription')}
            </P>
            <div className="flex flex-wrap justify-center gap-comfortable mt-6">
              <div className="flex items-center gap-compact">
                <div className="w-3 h-3 rounded bg-status-success" />
                <SmallText className="text-text-muted">{t('configDiff.additionsLabel')}</SmallText>
              </div>
              <div className="flex items-center gap-compact">
                <div className="w-3 h-3 rounded bg-status-error" />
                <SmallText className="text-text-muted">{t('configDiff.deletionsLabel')}</SmallText>
              </div>
              <div className="flex items-center gap-compact">
                <div className="w-3 h-3 rounded bg-status-warning" />
                <SmallText className="text-text-muted">
                  {t('configDiff.modificationsLabel')}
                </SmallText>
              </div>
            </div>
          </div>
        </Card>
      )}

      {/* Preview modal */}
      {showPreview && (
        <MergePreviewModal
          content={mergedContent}
          onClose={() => setShowPreview(false)}
          onExport={handleExport}
        />
      )}
    </div>
  );
}

import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { useActionPermission } from '../contexts/ScopeContext';
