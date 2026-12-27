import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { AlertCircle, CheckCircle2, Filter, X } from 'lucide-react';
import { memo, useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { clearCaptureFilter, getCaptureFilter, setCaptureFilter } from '../api/capture';
import { isApiError } from '../api/errors';
import { findingsInPageLanguage } from '../api/findingText';
import { iconSizes } from '../constants/sizes';
import { useEdits } from '../hooks/useEdits';
import { ActionButton } from '../ui/ActionButton';
import { SmallText } from '../ui/Typography';
import { getErrorMessage } from '../utils/format';
import { GlossaryPopover } from './GlossaryPopover';

/**
 * Extract the server-reported reason a BPF filter was rejected. When the
 * API attaches a structured detail (the real libpcap compile error), use
 * it instead of the generic top-level message so the operator sees why
 * their expression failed, not just that it did.
 */
function getFilterRejectionReason(err: unknown, fallback: string): string {
  if (isApiError(err)) {
    const finding = findingsInPageLanguage(err.details).find(({ field }) => field === 'filter');
    if (finding) {
      return finding.reason;
    }
  }

  return getErrorMessage(err) || fallback;
}

/** Common BPF filter presets. */
const BPF_PRESETS = [
  { labelKey: 'packets.bpfFilter.presetTcp', filter: 'tcp' },
  { labelKey: 'packets.bpfFilter.presetUdp', filter: 'udp' },
  { labelKey: 'packets.bpfFilter.presetPort80', filter: 'port 80' },
  { labelKey: 'packets.bpfFilter.presetPort443', filter: 'port 443' },
  { labelKey: 'packets.bpfFilter.presetNotArp', filter: 'not arp' },
  { labelKey: 'packets.bpfFilter.presetIcmp', filter: 'icmp' },
] as const;

/**
 * BPF Capture Filter Bar
 *
 * Allows setting a BPF filter on the live capture engine.
 * Shows the active filter and provides presets for common filters.
 */
export const BpfFilterBar = memo(function BpfFilterBar() {
  const permission = useActionPermission('edit');
  const { t } = useTranslation('common');
  const { t: tPages } = useTranslation('pages');
  const [activeFilter, setActiveFilter] = useState('');
  const { value: input, change, saved, discard } = useEdits(activeFilter, Object.is);
  const [isActive, setIsActive] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);

  // Fetch current filter state on mount
  useEffect(() => {
    let cancelled = false;

    async function fetchState() {
      try {
        const state = await getCaptureFilter();
        if (!cancelled) {
          setActiveFilter(state.filter);
          setIsActive(state.active);
        }
      } catch (error) {
        // The bar still works without the current filter (the server may not be running).
        warnOnce('capture-filter-load', error);
      }
    }

    fetchState();

    return () => {
      cancelled = true;
    };
  }, []);

  // Apply the filter
  const handleApply = useCallback(async () => {
    if (permission.disabled) return;
    const trimmed = input.trim();
    if (!trimmed) return;

    setIsLoading(true);
    setError(null);

    try {
      const result = await setCaptureFilter(trimmed);
      setActiveFilter(result.filter);
      saved(input, result.filter);
      setIsActive(result.active);
    } catch (err) {
      setError(getFilterRejectionReason(err, tPages('packets.bpfFilter.invalidFilterError')));
    } finally {
      setIsLoading(false);
    }
  }, [input, saved, tPages, permission.disabled]);

  // Clear the filter
  const handleClear = useCallback(async () => {
    if (permission.disabled) return;
    setIsLoading(true);
    setError(null);

    try {
      await clearCaptureFilter();
      setActiveFilter('');
      setIsActive(false);
      discard();
    } catch (err) {
      setError(getErrorMessage(err) || tPages('packets.bpfFilter.clearFilterError'));
    } finally {
      setIsLoading(false);
    }
  }, [discard, tPages, permission.disabled]);

  // Apply preset
  const handlePreset = useCallback(
    (filter: string) => {
      change(() => filter);
      setError(null);
    },
    [change],
  );

  // Submit on Enter
  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent<HTMLInputElement>) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        handleApply();
      }
    },
    [handleApply],
  );

  return (
    <div className="stack-sm">
      <SmallText className="text-text-muted px-1">{t('filters.captureFilterCaption')}</SmallText>
      <div className="flex items-center gap-compact">
        {/* Filter icon and active indicator */}
        <div className="flex items-center gap-1.5 flex-shrink-0">
          <Filter className={`${iconSizes.md} text-text-muted`} />
          {isActive && <CheckCircle2 className="h-3.5 w-3.5 text-status-success" />}
          <GlossaryPopover term="bpf" />
        </div>

        {/* Input */}
        <Input
          type="text"
          value={input}
          onChange={(e) => {
            const next = e.target.value;
            change(() => next);
            setError(null);
          }}
          onKeyDown={handleKeyDown}
          placeholder={tPages('packets.bpfFilter.inputPlaceholder')}
          data-testid="capture-filter-input"
          className="flex-1 font-mono"
          aria-invalid={error ? true : undefined}
          aria-label={tPages('packets.bpfFilter.inputPlaceholder')}
          disabled={isLoading}
        />

        {/* Apply button */}
        <ActionButton
          action="edit"
          variant="ghost"
          size="sm"
          onClick={handleApply}
          disabled={isLoading || !input.trim()}
        >
          {t('buttons.apply')}
        </ActionButton>

        {/* Clear button */}
        {isActive && (
          <ActionButton
            action="edit"
            variant="ghost"
            size="sm"
            onClick={handleClear}
            disabled={isLoading}
            icon={<X className="h-3.5 w-3.5" />}
          >
            {t('buttons.clear')}
          </ActionButton>
        )}
      </div>

      {/* Error message */}
      {error && (
        <div className="flex items-center gap-1.5 px-1">
          <AlertCircle className={`${iconSizes.sm} text-status-error flex-shrink-0`} />
          <SmallText className="text-status-error">{error}</SmallText>
        </div>
      )}

      {/* Active filter indicator */}
      {isActive && activeFilter && (
        <div className="flex items-center gap-1.5 px-1">
          <SmallText className="text-status-success">
            {tPages('packets.bpfFilter.activeLabel')}{' '}
            <span className="font-mono">{activeFilter}</span>
          </SmallText>
        </div>
      )}

      {/* Presets */}
      <div className="flex flex-wrap gap-1.5 px-1">
        {BPF_PRESETS.map((preset) => (
          <Button
            key={preset.filter}
            variant="secondary"
            size="xs"
            onClick={() => handlePreset(preset.filter)}
          >
            {tPages(preset.labelKey)}
          </Button>
        ))}
      </div>
    </div>
  );
});

import { useActionPermission } from '../contexts/ScopeContext';
import { warnOnce } from '../utils/diagnostics';
