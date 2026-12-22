import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { SearchInput } from '@mustardseednetworks/ui-shared/SearchInput';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Download, Pause, Play, Trash2 } from 'lucide-react';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';
import type { LogLevel, Protocol } from '../api/types';
import { iconSizes } from '../constants/sizes';
import { SmallText } from '../ui/Typography';

const LOG_LEVELS: Array<LogLevel | 'All'> = ['All', 'ERROR', 'WARN', 'INFO', 'DEBUG'];

const PROTOCOLS: Array<Protocol | 'All'> = [
  'All',
  'ARP',
  'ICMP',
  'DNS',
  'TCP',
  'UDP',
  'SNMP',
  'DHCP',
  'LLDP',
  'CDP',
  'HTTP',
  'HTTPS',
  'SSH',
  'TELNET',
];

export interface LogFiltersProps {
  levelFilter: LogLevel | 'All';
  protocolFilter: Protocol | 'All';
  searchQuery: string;
  autoScroll: boolean;
  logCount: number;
  paused?: boolean;
  onLevelChange: (level: LogLevel | 'All') => void;
  onProtocolChange: (protocol: Protocol | 'All') => void;
  onSearchChange: (query: string) => void;
  onAutoScrollChange: (enabled: boolean) => void;
  onPauseToggle?: () => void;
  onExport: () => void;
  onClear: () => void;
}

export const LogFilters = memo(function LogFilters({
  levelFilter,
  protocolFilter,
  searchQuery,
  autoScroll,
  logCount,
  paused = false,
  onLevelChange,
  onProtocolChange,
  onSearchChange,
  onAutoScrollChange,
  onPauseToggle,
  onExport,
  onClear,
}: LogFiltersProps) {
  const { t } = useTranslation('common');
  const { t: tPages } = useTranslation('pages');
  return (
    <div className="stack">
      {/* Filter Controls Row */}
      <div className="flex flex-wrap items-center gap-comfortable">
        {/* Level Filter */}
        <div className="flex items-center gap-compact">
          <label htmlFor="level-filter" className="text-sm text-text-muted">
            {tPages('debug.levelFilterLabel')}
          </label>
          <Select
            id="level-filter"
            size="sm"
            value={levelFilter}
            onValueChange={(level) => onLevelChange(level as LogLevel | 'All')}
            aria-label={tPages('debug.filterByLevelAriaLabel')}
          >
            {LOG_LEVELS.map((level) => (
              <option key={level} value={level}>
                {level}
              </option>
            ))}
          </Select>
        </div>

        {/* Protocol Filter */}
        <div className="flex items-center gap-compact">
          <label htmlFor="protocol-filter" className="text-sm text-text-muted">
            {tPages('debug.protocolFilterLabel')}
          </label>
          <Select
            id="protocol-filter"
            size="sm"
            value={protocolFilter}
            onValueChange={(protocol) => onProtocolChange(protocol as Protocol | 'All')}
            aria-label={tPages('debug.filterByProtocolAriaLabel')}
          >
            {PROTOCOLS.map((protocol) => (
              <option key={protocol} value={protocol}>
                {protocol}
              </option>
            ))}
          </Select>
        </div>

        {/* Search Input */}
        <div className="flex flex-1 items-center gap-compact">
          <SearchInput
            size="sm"
            value={searchQuery}
            onValueChange={onSearchChange}
            label={tPages('debug.searchLogsAriaLabel')}
            clearLabel={t('accessibility.clearSearch')}
            placeholder={tPages('debug.filterLogsPlaceholder')}
            className="flex-1"
          />
        </div>
      </div>

      {/* Action Controls Row */}
      <div className="flex flex-wrap items-center justify-between gap-comfortable">
        <div className="flex items-center gap-comfortable">
          {/* Auto-scroll Toggle */}
          <Checkbox
            checked={autoScroll}
            onChange={onAutoScrollChange}
            label={tPages('debug.autoScrollLabel')}
          />

          {/* Log Count */}
          <SmallText className="text-text-muted">
            {t('plurals.logCount', { count: logCount })}
          </SmallText>
        </div>

        {/* Action Buttons */}
        <div className="flex items-center gap-compact">
          {/* The log stream's pause/resume is this page's primary action:
                always the primary, in both states. It used to be primary
                only while paused, and repainted green by an ad-hoc class
                override — so the console had no primary at all while
                running. */}
          {onPauseToggle && (
            <Button
              variant="primary"
              size="sm"
              onClick={onPauseToggle}
              icon={paused ? <Play className={iconSizes.md} /> : <Pause className={iconSizes.md} />}
              aria-label={
                paused
                  ? tPages('debug.resumeLogStreamAriaLabel')
                  : tPages('debug.pauseLogStreamAriaLabel')
              }
            >
              {paused ? tPages('debug.resumeButton') : tPages('debug.pauseButton')}
            </Button>
          )}
          <Button
            variant="secondary"
            size="sm"
            onClick={onExport}
            icon={<Download className={iconSizes.md} />}
            aria-label={tPages('debug.exportLogsAriaLabel')}
          >
            {tPages('debug.exportButton')}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={onClear}
            icon={<Trash2 className="h-4 w-4" />}
            aria-label={tPages('debug.clearAllLogsAriaLabel')}
          >
            {tPages('debug.clearButton')}
          </Button>
        </div>
      </div>
    </div>
  );
});
