import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { AlertCircle, Check, ChevronDown, ChevronRight, Copy, Terminal } from 'lucide-react';
import { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { LogEntry, LogLevel } from '../api/types';
import { iconSizes } from '../constants/sizes';
import { warnOnce } from '../utils/diagnostics';
import { copyToClipboard } from '../utils/file';
import { activeLocale } from '../utils/format';

/**
 * LogViewer Component
 *
 * Renders a scrollable list of log entries with level-based coloring,
 * search highlighting, expandable details, and copy-to-clipboard.
 * Supports auto-scroll to keep the latest entries visible.
 */
export interface LogViewerProps {
  logs: LogEntry[];
  searchQuery: string;
  autoScroll: boolean;
}

type LogLevelKey = Lowercase<LogLevel>;

const toLogLevelKey = (level: LogLevel): LogLevelKey => level.toLowerCase() as LogLevelKey;

// Level-based color classes for styling log entries
const LEVEL_COLORS: Record<
  LogLevelKey,
  { bg: string; text: string; border: string; accent: string }
> = {
  error: {
    bg: 'bg-status-error/10',
    text: 'text-status-error-strong',
    border: 'border-status-error/30',
    accent: 'bg-status-error',
  },
  warn: {
    bg: 'bg-status-warning/10',
    text: 'text-status-warning-strong',
    border: 'border-status-warning/30',
    accent: 'bg-status-warning',
  },
  info: {
    bg: 'bg-surface-hover',
    text: 'text-text-primary',
    border: 'border-surface-border',
    accent: 'bg-status-info',
  },
  debug: {
    bg: 'bg-bg-muted/10',
    text: 'text-text-muted',
    border: 'border-border-muted/20',
    accent: 'bg-bg-muted',
  },
};

// Level badge colors
const LEVEL_BADGE_COLORS: Record<LogLevelKey, string> = {
  error: 'bg-status-error/20 text-status-error-strong border-status-error/30',
  warn: 'bg-status-warning/20 text-status-warning-strong border-status-warning/30',
  info: 'bg-status-info/20 text-status-info-strong border-status-info/30',
  debug: 'bg-bg-muted/20 text-text-muted border-border-muted/30',
};

// Format timestamp for display
function formatTimestamp(timestamp: string): string {
  try {
    const date = new Date(timestamp);
    return date.toLocaleTimeString(activeLocale(), {
      hour12: false,
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  } catch {
    return timestamp;
  }
}

// Format full timestamp for details view
function formatFullTimestamp(timestamp: string): string {
  try {
    const date = new Date(timestamp);
    return date.toLocaleString(activeLocale(), {
      year: 'numeric',
      month: 'short',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
    });
  } catch {
    return timestamp;
  }
}

/**
 * Highlight matching substrings within text.
 *
 * Escapes regex special characters in the query, splits the text on matches,
 * and wraps matched portions in a `<mark>` element. Returns the original
 * text unchanged if the query is empty or the regex fails.
 */
function highlightText(text: string, query: string): React.ReactNode {
  if (!query.trim()) {
    return text;
  }

  try {
    const regex = new RegExp(`(${query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')})`, 'gi');
    const parts = text.split(regex);

    let offset = 0;
    return parts.map((part) => {
      const key = `${offset}-${part}`;
      offset += part.length;
      if (part.toLowerCase() === query.toLowerCase()) {
        return (
          <mark
            key={key}
            className="bg-status-warning/20 text-status-warning-strong rounded px-0.5"
          >
            {part}
          </mark>
        );
      }
      return (
        <span key={key} className="whitespace-pre-wrap">
          {part}
        </span>
      );
    });
  } catch {
    return text;
  }
}

// Format JSON details for display
function formatDetails(details: Record<string, unknown>): string {
  return JSON.stringify(details, null, 2);
}

// Individual log entry component
const LogEntryRow = memo(function LogEntryRow({
  log,
  searchQuery,
}: {
  log: LogEntry;
  searchQuery: string;
}) {
  const { t } = useTranslation('pages');
  const [expanded, setExpanded] = useState(false);
  const [copied, setCopied] = useState(false);

  const levelKey = toLogLevelKey(log.level);
  const colors = LEVEL_COLORS[levelKey] || LEVEL_COLORS.info;
  const badgeColor = LEVEL_BADGE_COLORS[levelKey] || LEVEL_BADGE_COLORS.info;

  const hasDetails = log.details && Object.keys(log.details).length > 0;

  // A row leaves the list as new logs push it out, often inside two seconds.
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(timer);
  }, [copied]);

  const copyLog = useCallback(async () => {
    const fullLog = `[${log.timestamp}] [${log.level}] [${log.protocol}] ${log.message}${log.details ? `\n${formatDetails(log.details)}` : ''}`;
    try {
      await copyToClipboard(fullLog);
    } catch (error) {
      // A refused clipboard (permission, insecure context) leaves the line
      // selectable by hand; "copied" would claim otherwise.
      warnOnce('log-copy', error);
      return;
    }
    setCopied(true);
  }, [log]);

  const handleCopy = useCallback(
    (e: React.MouseEvent) => {
      e.stopPropagation();
      void copyLog();
    },
    [copyLog],
  );

  const toggleExpand = useCallback(() => {
    if (hasDetails) {
      setExpanded((prev) => !prev);
    }
  }, [hasDetails]);

  const handleRowKeyDown = useCallback(
    (event: React.KeyboardEvent<HTMLButtonElement>) => {
      if (!hasDetails) {
        return;
      }
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        toggleExpand();
      }
    },
    [hasDetails, toggleExpand],
  );

  return (
    <div className={`border-b ${colors.border} transition-colors`}>
      {/* Main log row */}
      <div
        className={`flex items-start gap-compact px-3 py-row font-mono text-sm ${colors.bg} hover:bg-surface-hover transition-colors`}
      >
        {/* A whole log row is the disclosure target, which a shared Button cannot lay out. */}
        <button
          type="button"
          onClick={toggleExpand}
          onKeyDown={handleRowKeyDown}
          disabled={!hasDetails}
          aria-expanded={hasDetails ? expanded : undefined}
          className={`flex items-start gap-compact flex-1 text-left ${hasDetails ? 'cursor-pointer' : 'cursor-default'}`}
        >
          {/* Expand indicator */}
          <span
            className={`shrink-0 mt-0.5 ${hasDetails ? 'text-text-muted' : 'text-transparent'}`}
          >
            {expanded ? (
              <ChevronDown className={iconSizes.md} />
            ) : (
              <ChevronRight className={iconSizes.md} />
            )}
          </span>

          {/* Level indicator bar */}
          <span className={`shrink-0 w-1 h-5 rounded-full ${colors.accent}`} />

          {/* Timestamp */}
          <span className="shrink-0 text-text-muted tabular-nums">
            {formatTimestamp(log.timestamp)}
          </span>

          {/* Level Badge */}
          <span
            className={`shrink-0 rounded border px-1.5 py-0.5 text-xs font-semibold uppercase ${badgeColor}`}
          >
            {log.level}
          </span>

          {/* Protocol Badge */}
          <span className="shrink-0 rounded border border-brand-primary/30 bg-brand-primary/20 px-1.5 py-0.5 text-xs font-semibold text-brand-primary-strong">
            {log.protocol}
          </span>

          {/* Message */}
          <span className={`flex-1 break-all ${colors.text}`}>
            {highlightText(log.message, searchQuery)}
          </span>

          {/* Source (if available) */}
          {log.source && (
            <span className="shrink-0 text-text-muted text-xs font-mono">{log.source}</span>
          )}
        </button>

        {/* Copy button */}
        <Tooltip text={t('debug.copyLogEntry')}>
          <Button
            variant="ghost"
            size="xs"
            iconOnly
            onClick={handleCopy}
            aria-label={t('debug.copyLogEntry')}
            icon={
              copied ? (
                <Check className={`${iconSizes.sm} text-status-success`} />
              ) : (
                <Copy className={iconSizes.sm} />
              )
            }
          />
        </Tooltip>
      </div>

      {/* Expanded details */}
      {expanded && hasDetails && (
        <div className={`px-3 py-row-lg ${colors.bg} border-t ${colors.border}`}>
          <div className="ml-spacious stack-sm">
            {/* Metadata row */}
            <div className="flex flex-wrap gap-comfortable text-xs text-text-muted">
              <span>
                <strong className="text-text-muted">{t('debug.timeLabel')}</strong>{' '}
                {formatFullTimestamp(log.timestamp)}
              </span>
              {log.source && (
                <span>
                  <strong className="text-text-muted">{t('debug.sourceLabel')}</strong> {log.source}
                </span>
              )}
              <span>
                <strong className="text-text-muted">{t('debug.idLabel')}</strong> {log.id}
              </span>
            </div>

            {/* Details JSON */}
            <div className="rounded-lg border border-surface-border bg-bg-base/70 overflow-hidden">
              <div className="flex-between px-3 py-compact-md bg-bg-surface/50 border-b border-surface-border">
                <span className="text-xs font-medium text-text-muted">
                  {t('debug.detailsLabel')}
                </span>
                <Tooltip text={t('debug.copyDetailsJson')}>
                  <Button
                    variant="ghost"
                    size="xs"
                    iconOnly
                    onClick={async (e) => {
                      e.stopPropagation();
                      if (!log.details) return;
                      try {
                        await copyToClipboard(formatDetails(log.details));
                      } catch (error) {
                        warnOnce('log-copy', error);
                      }
                    }}
                    aria-label={t('debug.copyDetailsJson')}
                    icon={<Copy className={iconSizes.xs} />}
                  />
                </Tooltip>
              </div>
              <pre className="pad-sm text-xs font-mono text-text-secondary whitespace-pre-wrap break-words">
                {formatDetails(log.details ?? {})}
              </pre>
            </div>
          </div>
        </div>
      )}
    </div>
  );
});

export const LogViewer = memo(function LogViewer({
  logs,
  searchQuery,
  autoScroll,
}: LogViewerProps) {
  const { t } = useTranslation('pages');
  const endRef = useRef<HTMLDivElement>(null);

  // Scroll to bottom when new logs arrive and auto-scroll is enabled
  useEffect(() => {
    if (autoScroll && endRef.current) {
      endRef.current.scrollIntoView({ behavior: 'smooth' });
    }
  }, [autoScroll]);

  // Memoize the rendered logs to prevent unnecessary re-renders
  const renderedLogs = useMemo(
    () => logs.map((log) => <LogEntryRow key={log.id} log={log} searchQuery={searchQuery} />),
    [logs, searchQuery],
  );

  // Calculate log statistics
  const stats = useMemo(
    () =>
      logs.reduce(
        (acc, log) => {
          acc[log.level] = (acc[log.level] || 0) + 1;
          return acc;
        },
        {} as Record<string, number>,
      ),
    [logs],
  );

  // The empty state keeps the list's footprint: the first streamed line must
  // not push the debug-level controls below it out from under the pointer.
  return (
    <div className="stack-sm">
      {/* Log Level Stats Bar */}
      <div className="flex h-6 items-center gap-comfortable text-xs">
        {Object.entries(stats).map(([level, count]) => {
          const colors = LEVEL_COLORS[toLogLevelKey(level as LogLevel)];
          const isError = level === 'ERROR';
          return (
            <div
              key={level}
              className={`flex items-center gap-1.5 px-cell py-compact rounded ${colors?.bg || 'bg-bg-muted/10'}`}
            >
              {isError && count > 0 && (
                <AlertCircle className={`${iconSizes.xs} text-status-error`} />
              )}
              <span className={`${colors?.accent || 'bg-bg-muted'} h-2 w-2 rounded-full`} />
              <span className={`font-medium ${colors?.text || 'text-text-muted'}`}>{level}</span>
              <span className="text-text-muted">{count}</span>
            </div>
          );
        })}
      </div>

      {logs.length === 0 ? (
        <div className="flex h-[500px] items-center justify-center rounded-lg border border-surface-border bg-bg-base/50">
          <div className="text-center stack">
            <div
              className={`mx-auto ${iconSizes['3xl']} rounded-full bg-bg-elevated/50 flex-center`}
            >
              <Terminal className={`${iconSizes.xl} text-text-disabled`} />
            </div>
            <div>
              <p className="text-text-muted font-medium">{t('debug.noLogsToDisplay')}</p>
              <p className="mt-tight text-sm text-text-muted">{t('debug.noLogsHint')}</p>
            </div>
          </div>
        </div>
      ) : (
        <div
          className="h-[500px] overflow-y-auto rounded-lg border border-surface-border bg-bg-base/70 scrollbar-thin scrollbar-track-surface-base scrollbar-thumb-surface-border"
          role="log"
          aria-label={t('debug.logOutputAriaLabel')}
          aria-live="polite"
        >
          {renderedLogs}
          <div ref={endRef} />
        </div>
      )}
    </div>
  );
});
