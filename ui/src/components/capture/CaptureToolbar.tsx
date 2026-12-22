import { Button } from '@mustardseednetworks/ui-shared/Button';
import { cx } from '@mustardseednetworks/ui-shared/cx';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import {
  ChevronDown,
  ChevronFirst,
  ChevronLast,
  ChevronsDownUp,
  ChevronsUpDown,
  ChevronUp,
  Paintbrush,
  Palette,
} from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../../constants/sizes';
import { TIME_DISPLAY_MODES, type TimeDisplayMode } from '../../utils/time-display';
import { isMacPlatform, shortcutLabels } from './shortcuts';

interface CaptureToolbarProps {
  /** The page's own controls (pause, clear, save…), first as in Wireshark. */
  pageControls?: ReactNode;
  displayedCount: number;
  selectedIndex: number;
  followable: boolean;
  colorize: boolean;
  timeMode: TimeDisplayMode;
  onMove: (index: number) => void;
  onExpandAll: () => void;
  onCollapseAll: () => void;
  onToggleColorize: () => void;
  onColoringRules: () => void;
  onFollow: () => void;
  onExport: () => void;
  onTimeMode: (mode: TimeDisplayMode) => void;
}

const Separator = () => <span className="mx-1 h-5 w-px bg-surface-border" aria-hidden="true" />;

/** Wireshark's main toolbar, minus the capture controls the page owns. */
export function CaptureToolbar({
  pageControls,
  displayedCount,
  selectedIndex,
  followable,
  colorize,
  timeMode,
  onMove,
  onExpandAll,
  onCollapseAll,
  onToggleColorize,
  onColoringRules,
  onFollow,
  onExport,
  onTimeMode,
}: CaptureToolbarProps) {
  const { t } = useTranslation('pages');
  const none = displayedCount === 0;
  const keys = shortcutLabels(isMacPlatform());
  const timeLabels: Record<TimeDisplayMode, string> = {
    relative: t('capture.time.relative'),
    previousCaptured: t('capture.time.previousCaptured'),
    previousDisplayed: t('capture.time.previousDisplayed'),
    timeOfDay: t('capture.time.timeOfDay'),
    dateTime: t('capture.time.dateTime'),
    utcDateTime: t('capture.time.utcDateTime'),
    epoch: t('capture.time.epoch'),
  };
  const iconButton = (label: string, icon: ReactNode, onClick: () => void, disabled = false) => (
    <Tooltip text={label}>
      <Button
        variant="ghost"
        size="sm"
        iconOnly
        icon={icon}
        aria-label={label}
        onClick={onClick}
        disabled={disabled}
      />
    </Tooltip>
  );

  return (
    <div
      className="flex flex-wrap items-center gap-1 rounded border border-surface-border bg-surface-raised px-1 py-1"
      role="toolbar"
      aria-label={t('capture.toolbar.label')}
    >
      {pageControls}
      {pageControls && <Separator />}
      {iconButton(
        t('capture.toolbar.first'),
        <ChevronFirst className={iconSizes.md} />,
        () => onMove(0),
        none,
      )}
      {iconButton(
        t('capture.toolbar.previous', { keys: keys.previous }),
        <ChevronUp className={iconSizes.md} />,
        () => onMove(selectedIndex - 1),
        selectedIndex <= 0,
      )}
      {iconButton(
        t('capture.toolbar.next', { keys: keys.next }),
        <ChevronDown className={iconSizes.md} />,
        () => onMove(selectedIndex + 1),
        none || selectedIndex >= displayedCount - 1,
      )}
      {iconButton(
        t('capture.toolbar.last'),
        <ChevronLast className={iconSizes.md} />,
        () => onMove(displayedCount - 1),
        none,
      )}
      <Separator />
      {iconButton(
        t('capture.toolbar.expandAll', { keys: keys.expandAll }),
        <ChevronsUpDown className={iconSizes.md} />,
        onExpandAll,
        selectedIndex < 0,
      )}
      {iconButton(
        t('capture.toolbar.collapseAll', { keys: keys.collapseAll }),
        <ChevronsDownUp className={iconSizes.md} />,
        onCollapseAll,
        selectedIndex < 0,
      )}
      <Separator />
      <Tooltip text={t('capture.toolbar.colorize')}>
        <Button
          variant="ghost"
          size="sm"
          iconOnly
          icon={<Paintbrush className={cx(iconSizes.md, colorize && 'text-brand-primary')} />}
          aria-label={t('capture.toolbar.colorize')}
          aria-pressed={colorize}
          onClick={onToggleColorize}
        />
      </Tooltip>
      {iconButton(
        t('capture.toolbar.coloringRules'),
        <Palette className={iconSizes.md} />,
        onColoringRules,
      )}
      <Tooltip text={t('capture.toolbar.followTitle', { keys: keys.follow })}>
        <Button variant="ghost" size="sm" onClick={onFollow} disabled={!followable}>
          {t('capture.toolbar.follow')}
        </Button>
      </Tooltip>
      <Tooltip text={t('capture.toolbar.exportTitle')}>
        <Button variant="ghost" size="sm" onClick={onExport} disabled={none}>
          {t('capture.toolbar.export')}
        </Button>
      </Tooltip>
      <div className="ml-auto flex items-center gap-1 text-xs text-text-muted">
        <label htmlFor="time-format">{t('capture.toolbar.timeFormat')}</label>
        <Select
          id="time-format"
          size="sm"
          value={timeMode}
          onChange={(event) => onTimeMode(event.target.value as TimeDisplayMode)}
          data-testid="time-format"
        >
          {TIME_DISPLAY_MODES.map((mode) => (
            <option key={mode} value={mode}>
              {timeLabels[mode]}
            </option>
          ))}
        </Select>
      </div>
    </div>
  );
}
