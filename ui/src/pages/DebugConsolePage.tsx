import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { ChevronDown, ChevronUp, Settings2 } from 'lucide-react';
import { useCallback, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { LogEntry, LogLevel, Protocol } from '../api/types';
import { DebugLevelControl } from '../components/debug/DebugLevelControl';
import { LogFilters } from '../components/LogFilters';
import { LogViewer } from '../components/LogViewer';
import { iconSizes } from '../constants/sizes';
import { useScope } from '../contexts/ScopeContext';
import { useLogStream } from '../hooks/useEventSource';
import { useToast } from '../hooks/useToast';
import { useDialogLabels } from '../ui/dialogLabels';

// Maximum number of logs to buffer
const MAX_LOG_BUFFER = 1000;

// Generate a unique ID for each log entry
function generateLogId(): string {
  return `${Date.now()}-${Math.random().toString(36).substring(2, 11)}`;
}

// Map incoming SSE data to LogEntry format
function mapToLogEntry(data: unknown): LogEntry | null {
  if (!data || typeof data !== 'object') {
    return null;
  }

  const rawLog = data as Record<string, unknown>;

  // Handle different log formats from the SSE stream
  const level = (rawLog.level as string)?.toUpperCase() as LogLevel;
  const validLevels: LogLevel[] = ['ERROR', 'WARN', 'INFO', 'DEBUG'];

  return {
    id: (rawLog.id as string) || generateLogId(),
    timestamp: (rawLog.timestamp as string) || new Date().toISOString(),
    level: validLevels.includes(level) ? level : 'INFO',
    protocol: (rawLog.protocol as Protocol) || (rawLog.source as string) || 'SYSTEM',
    message: (rawLog.message as string) || JSON.stringify(rawLog),
    source: rawLog.sourceIp as string | undefined,
    details: rawLog.details as Record<string, unknown> | undefined,
  };
}

/** The service log is an administrator's; anyone else is told so. */
export function DebugConsolePage() {
  const { t } = useTranslation('pages');
  const { isAdmin, loading, error } = useScope();

  if (isAdmin) return <LogConsole />;
  return (
    <Card>
      <h2 className="heading-2 text-text-primary">{t('debug.title')}</h2>
      {!loading && (
        <p className="text-sm text-text-muted" data-testid="debug-admin-only">
          {error ?? t('debug.adminOnly')}
        </p>
      )}
    </Card>
  );
}

function LogConsole() {
  const dialogLabels = useDialogLabels();
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const { addToast } = useToast();
  // Only toast on a drop after a real connection was established — the
  // initial "still connecting" window on mount isn't a disconnect.
  const hasConnectedRef = useRef(false);
  // Log storage and filters
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [levelFilter, setLevelFilter] = useState<LogLevel | 'All'>('All');
  const [protocolFilter, setProtocolFilter] = useState<Protocol | 'All'>('All');
  const [searchQuery, setSearchQuery] = useState('');
  const [autoScroll, setAutoScroll] = useState(true);
  const [paused, setPaused] = useState(false);
  const [showDebugSettings, setShowDebugSettings] = useState(false);
  const [showClearConfirm, setShowClearConfirm] = useState(false);

  // Handle incoming log messages
  const handleMessage = useCallback(
    (data: unknown) => {
      // Skip adding logs when paused
      if (paused) {
        return;
      }

      const logEntry = mapToLogEntry(data);
      if (logEntry) {
        setLogs((prevLogs) => {
          const newLogs = [...prevLogs, logEntry];
          // Trim to max buffer size
          if (newLogs.length > MAX_LOG_BUFFER) {
            return newLogs.slice(-MAX_LOG_BUFFER);
          }
          return newLogs;
        });
      }
    },
    [paused],
  );

  // Toggle pause state
  const handlePauseToggle = useCallback(() => {
    setPaused((prev) => !prev);
  }, []);

  // Fires when the stream drops after having connected at least once — the
  // browser's EventSource auto-reconnects, so this is informational only.
  const handleDisconnect = useCallback(() => {
    if (!hasConnectedRef.current) {
      return;
    }
    addToast({
      type: 'warning',
      title: tCommon('toast.streamDisconnectedTitle'),
      message: tCommon('toast.streamDisconnectedMessage'),
    });
  }, [addToast, tCommon]);

  const handleConnect = useCallback(() => {
    hasConnectedRef.current = true;
  }, []);

  // SSE connection for log streaming (auto-reconnects)
  const { connected, reconnect } = useLogStream({
    onMessage: handleMessage,
    onConnect: handleConnect,
    onDisconnect: handleDisconnect,
  });

  // Filter logs based on current filters
  const filteredLogs = useMemo(() => {
    return logs.filter((log) => {
      // Level filter
      if (levelFilter !== 'All' && log.level !== levelFilter) {
        return false;
      }

      // Protocol filter
      if (protocolFilter !== 'All' && log.protocol !== protocolFilter) {
        return false;
      }

      // Search filter
      if (searchQuery.trim()) {
        const query = searchQuery.toLowerCase();
        const matchesMessage = log.message.toLowerCase().includes(query);
        const matchesProtocol = log.protocol.toLowerCase().includes(query);
        const matchesSource = log.source?.toLowerCase().includes(query);
        if (!(matchesMessage || matchesProtocol || matchesSource)) {
          return false;
        }
      }

      return true;
    });
  }, [logs, levelFilter, protocolFilter, searchQuery]);

  // Export logs to file
  const handleExport = useCallback(() => {
    const content = filteredLogs
      .map((log) => {
        const timestamp = new Date(log.timestamp).toISOString();
        return `[${timestamp}] [${log.level}] [${log.protocol}] ${log.message}`;
      })
      .join('\n');

    const blob = new Blob([content], { type: 'text/plain' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `niac-debug-${new Date().toISOString().replace(/[:.]/g, '-')}.log`;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);
  }, [filteredLogs]);

  // Request confirmation before clearing all buffered logs
  const handleClear = useCallback(() => {
    setShowClearConfirm(true);
  }, []);

  // Clear all logs once the user confirms
  const confirmClear = useCallback(() => {
    setShowClearConfirm(false);
    setLogs([]);
  }, []);

  // Connection status display
  const connectionStatus = useMemo(() => {
    if (paused) {
      return {
        label: t('debug.statusPaused'),
        tone: 'warning' as const,
      };
    }
    if (connected) {
      return {
        label: t('debug.statusLive'),
        tone: 'success' as const,
      };
    }
    // SSE auto-reconnects, so disconnected state is brief
    return {
      label: t('debug.statusConnecting'),
      tone: 'warning' as const,
    };
  }, [connected, paused, t]);

  return (
    <div className="stack-xl">
      {/* Main Console Card */}
      <Card>
        <div className="stack-lg">
          {/* Header with Connection Status */}
          <div className="flex flex-wrap items-center justify-between gap-default">
            <h2 className="heading-2 text-text-primary">{t('debug.title')}</h2>
            <div className="flex flex-wrap items-center gap-default">
              {/* Debug Settings Toggle */}
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setShowDebugSettings(!showDebugSettings)}
                icon={<Settings2 className={iconSizes.md} />}
                aria-expanded={showDebugSettings}
                aria-controls="debug-settings-panel"
                data-testid="debug-level-toggle"
              >
                {t('debug.debugLevelButton')}
                {showDebugSettings ? (
                  <ChevronUp className={iconSizes.md} aria-hidden="true" />
                ) : (
                  <ChevronDown className={iconSizes.md} aria-hidden="true" />
                )}
              </Button>
              {/* Connection status: plain text while the stream is live or
                  paused; Reconnect, with its reason, only once it has dropped. */}
              {connected || paused ? (
                <span role="status" data-testid="debug-connection-status">
                  <StatusPill tone={connectionStatus.tone} label={connectionStatus.label} />
                </span>
              ) : (
                <Tooltip text={t('debug.clickToReconnectTitle')}>
                  <Button
                    variant="secondary"
                    size="sm"
                    data-testid="debug-connection-status"
                    onClick={reconnect}
                  >
                    {t('debug.reconnectLabel')}
                  </Button>
                </Tooltip>
              )}
            </div>
          </div>

          {/* Filters */}
          <LogFilters
            levelFilter={levelFilter}
            protocolFilter={protocolFilter}
            searchQuery={searchQuery}
            autoScroll={autoScroll}
            logCount={logs.length}
            paused={paused}
            onLevelChange={setLevelFilter}
            onProtocolChange={setProtocolFilter}
            onSearchChange={setSearchQuery}
            onAutoScrollChange={setAutoScroll}
            onPauseToggle={handlePauseToggle}
            onExport={handleExport}
            onClear={handleClear}
          />

          {/* Filter Status */}
          {(levelFilter !== 'All' || protocolFilter !== 'All' || searchQuery) && (
            <div className="flex flex-wrap items-center gap-compact text-sm text-text-muted">
              <span>
                {t('debug.showingCount', {
                  filtered: filteredLogs.length,
                  total: logs.length,
                })}
              </span>
              {levelFilter !== 'All' && (
                <CategoryChip label={t('debug.levelTag', { level: levelFilter })} />
              )}
              {protocolFilter !== 'All' && (
                <CategoryChip label={t('debug.protocolTag', { protocol: protocolFilter })} />
              )}
              {searchQuery && <CategoryChip label={t('debug.searchTag', { query: searchQuery })} />}
              <Button
                variant="link"
                size="sm"
                onClick={() => {
                  setLevelFilter('All');
                  setProtocolFilter('All');
                  setSearchQuery('');
                }}
              >
                {t('debug.clearFiltersButton')}
              </Button>
            </div>
          )}

          {/* Log Viewer */}
          <LogViewer logs={filteredLogs} searchQuery={searchQuery} autoScroll={autoScroll} />

          {/* Footer Info */}
          <div className="flex-between text-xs text-text-muted">
            <span>
              {t('debug.bufferStatus', { value: logs.length, max: MAX_LOG_BUFFER })}
              {logs.length >= MAX_LOG_BUFFER && ` ${t('debug.bufferOldestRemoved')}`}
            </span>
            <span>{t('debug.sseEndpointLabel')}</span>
          </div>
        </div>
      </Card>

      {/* Global debug-level control */}
      {showDebugSettings && (
        <div id="debug-settings-panel">
          <Card>
            <div className="stack-lg">
              <DebugLevelControl />
            </div>
          </Card>
        </div>
      )}

      {/* Clear logs confirmation modal */}
      <ConfirmDialog
        {...dialogLabels}
        open={showClearConfirm}
        onConfirm={confirmClear}
        onCancel={() => setShowClearConfirm(false)}
        title={t('debug.clearAllLogsTitle')}
        message={t('debug.clearAllLogsMessage')}
        confirmLabel={t('debug.clearButton')}
      />
    </div>
  );
}
