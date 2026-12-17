import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { Download, FileSearch, Info, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { fetchPcapAnalysis, uploadPcapWithProgress } from '../api/client';
import { isApiError } from '../api/errors';
import type { CapturePacket } from '../api/packet-types';
import type { PcapAnalysisResult, PcapPacket } from '../api/types';
import { ConversationList } from '../components/ConversationList';
import { CaptureWorkspace } from '../components/capture/CaptureWorkspace';
import { GlossaryPopover } from '../components/GlossaryPopover';
import { PcapStats } from '../components/pcap/PcapStats';
import { PcapUploader } from '../components/pcap/PcapUploader';
import { iconSizes } from '../constants/sizes';
import { useActionFailure } from '../hooks/useActionFailure';
import { ActionFailure } from '../ui/ActionFailure';
import { H2, SmallText } from '../ui/Typography';
import { fileToBase64 } from '../utils/file';
import { exportDissectionsJson } from './packets/useCaptureExport';

/**
 * The analyzer's rows as capture packets: Wireshark's No. is the file order
 * and frame.time_relative counts from the first frame in the file.
 */
function toCapturePackets(packets: PcapPacket[]): CapturePacket[] {
  const first = Date.parse(packets[0]?.timestamp ?? '');
  return packets.map((packet) => {
    const arrival = Date.parse(packet.timestamp);
    return {
      id: packet.id,
      number: packet.number,
      timestamp: packet.timestamp,
      relativeTime: Number.isNaN(arrival) || Number.isNaN(first) ? 0 : (arrival - first) / 1000,
      protocol: packet.protocol,
      length: packet.length,
      info: packet.info,
      rawData: packet.rawData ?? '',
      tree: packet.tree ?? [],
      sourceIp: packet.sourceIp,
      destIp: packet.destIp,
      sourcePort: packet.sourcePort,
      destPort: packet.destPort,
    };
  });
}

/**
 * PCAP Analyzer Page
 *
 * Full-featured PCAP file analyzer with:
 * - Drag-and-drop file upload
 * - Packet list with filtering
 * - Packet details and hex dump viewer
 * - Summary statistics and protocol breakdown
 */
export function PcapAnalyzerPage() {
  const { t } = useTranslation('common');
  const { t: tPages } = useTranslation('pages');

  // File and analysis state
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [analysisResult, setAnalysisResult] = useState<PcapAnalysisResult | null>(null);
  const [isAnalyzing, setIsAnalyzing] = useState(false);
  // Field-scoped: the uploader's own rejected-file reason (bad type/size).
  // Stays inline next to the uploader, unlike the toast-surfaced analyze
  // failure below.
  const [validationError, setValidationError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [uploadProgress, setUploadProgress] = useState<number | null>(null);
  // Why the daemon refused or failed the analysis; kept until another file is chosen.
  const analyzeFailure = useActionFailure([selectedFile]);

  // Held for the life of one upload so the operator — or a navigation away
  // from the page — can abort a capture that is still on the wire. The
  // daemon holds analyses in memory and writes nothing until the whole body
  // has arrived, so an aborted upload leaves it with nothing to clean up.
  const uploadController = useRef<AbortController | null>(null);
  useEffect(() => () => uploadController.current?.abort(), []);

  const handleCancelUpload = useCallback(() => {
    uploadController.current?.abort();
  }, []);

  // View mode state
  const [viewMode, setViewMode] = useState<'packets' | 'stats' | 'conversations'>('packets');
  // Set when a conversation is chosen, so the packet list opens filtered to it.
  const [conversationFilter, setConversationFilter] = useState<string | undefined>(undefined);

  // Handle file selection
  const handleFileSelect = useCallback((file: File | null) => {
    setSelectedFile(file);
    setAnalysisResult(null);
    setValidationError(null);
    setSuccess(null);
    setConversationFilter(undefined);
  }, []);

  // Handle rejected file (invalid type/size) — surface the reason instead of failing silently
  const handleValidationError = useCallback((message: string) => {
    setSelectedFile(null);
    setSuccess(null);
    setValidationError(message);
  }, []);

  // Handle analysis
  const handleAnalyze = useCallback(async () => {
    if (!selectedFile) {
      return;
    }

    setIsAnalyzing(true);
    analyzeFailure.clear();
    setValidationError(null);
    setSuccess(null);
    setUploadProgress(0);
    uploadController.current = new AbortController();

    try {
      // Convert file to base64 and upload to backend
      const base64Data = await fileToBase64(selectedFile);
      const uploadResponse = await uploadPcapWithProgress(
        { filename: selectedFile.name, data: base64Data },
        setUploadProgress,
        uploadController.current.signal,
      );

      if (!uploadResponse.success) {
        throw new Error(uploadResponse.message || tPages('libraryPcaps.analyzer.uploadFailed'));
      }

      // Fetch the analysis result
      const result = await fetchPcapAnalysis(uploadResponse.analysisId);

      setAnalysisResult(result);
      setSuccess(tPages('libraryPcaps.analyzer.analyzeSuccess', { count: result.packets.length }));
    } catch (err) {
      // A cancel is the operator's own decision, not a failure: leave the
      // page exactly as it was, with the file still selected to retry.
      if ((err as Error).name === 'AbortError') {
        return;
      }
      // The server enforces its own upload size cap (independent of the
      // client-side MAX_FILE_SIZE check) — surface that specific failure
      // as a friendly, actionable inline message instead of a generic
      // toast, since the fix is "pick a smaller file."
      if (isApiError(err) && (err.status === 413 || err.field === 'body')) {
        // The daemon's message names its limit.
        setValidationError(err.message);
      } else {
        analyzeFailure.fail(err);
      }
    } finally {
      uploadController.current = null;
      setIsAnalyzing(false);
      setUploadProgress(null);
    }
  }, [selectedFile, analyzeFailure.clear, analyzeFailure.fail, tPages]);

  // Handle clear
  const handleClear = useCallback(() => {
    setSelectedFile(null);
    setAnalysisResult(null);
    setValidationError(null);
    setSuccess(null);
    setConversationFilter(undefined);
  }, []);

  // Export packets as JSON
  const handleExport = useCallback(() => {
    if (!analysisResult) {
      return;
    }

    const exportData = JSON.stringify(analysisResult, null, 2);
    const blob = new Blob([exportData], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `pcap-analysis-${new Date().toISOString().slice(0, 19).replace(/[:.]/g, '-')}.json`;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);
  }, [analysisResult]);

  // Handle conversation selection - switch to packets view with filter
  const handleSelectConversation = useCallback((filter: string) => {
    setConversationFilter(filter);
    setViewMode('packets');
  }, []);

  const packets = useMemo(() => toCapturePackets(analysisResult?.packets ?? []), [analysisResult]);

  return (
    <div className="stack-xl">
      {/* Upload Section */}
      {!analysisResult && (
        <ActionFailure error={analyzeFailure.error} data-testid="pcap-analyze-error" />
      )}
      {!analysisResult && (
        <PcapUploader
          onFileSelect={handleFileSelect}
          onAnalyze={handleAnalyze}
          onValidationError={handleValidationError}
          isAnalyzing={isAnalyzing}
          selectedFile={selectedFile}
          error={validationError}
          success={success}
          uploadProgress={uploadProgress}
          onCancelUpload={handleCancelUpload}
        />
      )}

      {/* Results Section */}
      {analysisResult && (
        <>
          {/* Controls Header */}
          <Card>
            <div>
              <div className="flex flex-col gap-comfortable sm:flex-row sm:items-center sm:justify-between">
                {/* Title and file info */}
                <div className="flex items-center gap-comfortable">
                  <H2 className="flex items-center gap-compact">
                    <FileSearch className={`${iconSizes.lg} text-brand-accent`} />
                    {tPages('libraryPcaps.analyzer.pageHeading')}
                    <GlossaryPopover term="pcap" />
                  </H2>
                  <StatusPill
                    tone="success"
                    label={tPages('libraryPcaps.analyzer.packetsCountTag', {
                      count: analysisResult.packets.length,
                    })}
                  />
                  {analysisResult.truncated && (
                    <StatusPill
                      tone="warning"
                      label={tPages('libraryPcaps.analyzer.truncatedNotice', {
                        shown: analysisResult.packets.length,
                      })}
                    />
                  )}
                </div>

                {/* Control buttons */}
                <div className="flex flex-wrap items-center gap-compact">
                  {/* View Mode Toggle */}
                  <div className="flex rounded-lg border border-surface-border bg-bg-base/50 p-1">
                    <Tooltip text={tPages('libraryPcaps.analyzer.tabPacketsTitle')}>
                      <button
                        type="button"
                        onClick={() => setViewMode('packets')}
                        className={`px-3 py-compact-md text-sm rounded-md transition-colors ${
                          viewMode === 'packets'
                            ? 'bg-brand-primary text-text-primary'
                            : 'text-text-muted hover:text-text-primary'
                        }`}
                      >
                        {tPages('libraryPcaps.analyzer.tabPackets')}
                      </button>
                    </Tooltip>
                    <Tooltip text={tPages('libraryPcaps.analyzer.tabStatsTitle')}>
                      <button
                        type="button"
                        onClick={() => setViewMode('stats')}
                        className={`px-3 py-compact-md text-sm rounded-md transition-colors ${
                          viewMode === 'stats'
                            ? 'bg-brand-primary text-text-primary'
                            : 'text-text-muted hover:text-text-primary'
                        }`}
                      >
                        {tPages('libraryPcaps.analyzer.tabStats')}
                      </button>
                    </Tooltip>
                    <Tooltip text={tPages('libraryPcaps.analyzer.tabConversationsTitle')}>
                      <button
                        type="button"
                        onClick={() => setViewMode('conversations')}
                        className={`px-3 py-compact-md text-sm rounded-md transition-colors ${
                          viewMode === 'conversations'
                            ? 'bg-brand-primary text-text-primary'
                            : 'text-text-muted hover:text-text-primary'
                        }`}
                      >
                        {tPages('libraryPcaps.analyzer.tabConversations')}
                      </button>
                    </Tooltip>
                  </div>

                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={handleExport}
                    icon={<Download className={iconSizes.md} />}
                  >
                    {t('buttons.export')}
                  </Button>

                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={handleClear}
                    icon={<Trash2 className={iconSizes.md} />}
                  >
                    {t('buttons.clear')}
                  </Button>
                </div>
              </div>
            </div>
          </Card>

          {/* Packets View */}
          {viewMode === 'packets' && (
            <CaptureWorkspace
              packets={packets}
              externalFilter={conversationFilter}
              exportDisplayed={exportDissectionsJson}
              notice={
                analysisResult.treesTruncated ? (
                  <Alert tone="warning">
                    {tPages('capture.treesTruncated', {
                      count: packets.filter((p) => p.tree.length > 0).length,
                    })}
                  </Alert>
                ) : undefined
              }
              empty={
                <EmptyState
                  title={tPages('capture.empty.fileTitle')}
                  hint={tPages('capture.empty.fileHint')}
                />
              }
            />
          )}

          {/* Statistics View */}
          {viewMode === 'stats' && (
            <PcapStats
              stats={analysisResult.stats}
              filename={analysisResult.filename}
              fileSize={analysisResult.fileSize}
            />
          )}

          {/* Conversations View */}
          {viewMode === 'conversations' && (
            <ConversationList packets={packets} onSelectConversation={handleSelectConversation} />
          )}
        </>
      )}

      {/* Info Banner when no file is loaded */}
      {!(analysisResult || selectedFile) && (
        <Card>
          <div>
            <div className="flex items-start gap-default">
              <Info className={`${iconSizes.lg} text-status-info flex-shrink-0 mt-0.5`} />
              <div>
                <p className="font-medium text-text-primary">
                  {tPages('libraryPcaps.analyzer.aboutTitle')}
                </p>
                <SmallText className="text-text-muted">
                  {tPages('libraryPcaps.analyzer.aboutDescription')}
                </SmallText>
                <div className="mt-heading flex flex-wrap gap-compact">
                  <CategoryChip label={tPages('libraryPcaps.analyzer.supportsPcap')} />
                  <CategoryChip label={tPages('libraryPcaps.analyzer.supportsPcapng')} />
                  <CategoryChip label={tPages('libraryPcaps.analyzer.maxSizeTag')} />
                </div>
              </div>
            </div>
          </div>
        </Card>
      )}
    </div>
  );
}

export default PcapAnalyzerPage;
