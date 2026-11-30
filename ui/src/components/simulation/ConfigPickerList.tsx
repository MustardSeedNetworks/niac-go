import { Check, FolderOpen, HardDrive, RefreshCw, Star } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { ApiError, TimeoutError } from '../../api/errors';
import { iconSizes } from '../../constants/sizes';
import { Button } from '../../shared/Button';
import { CategoryChip } from '../../shared/CategoryChip';
import { Tooltip } from '../../shared/Tooltip';
import { ApiErrorMessage } from '../../ui/ApiErrorMessage';
import { SmallText } from '../../ui/Typography';
import type { ConfigItem, ViewMode } from './ConfigPicker.types';

interface SharedItemProps {
  item: ConfigItem;
  selected: boolean;
  favorited: boolean;
  onSelect: (item: ConfigItem) => void;
  onToggleFavorite: (key: string) => void;
  onClearLocal: () => void;
  onDuplicate: (name: string) => void;
  duplicating: boolean;
  canDuplicate: boolean;
}

const isExample = (item: ConfigItem): boolean =>
  item.kind === 'saved' && item.config.source === 'example';

export interface ConfigSections {
  local: ConfigItem[];
  favorites: ConfigItem[];
  all: ConfigItem[];
}

/**
 * NetworkListError says the network list did not load: what the daemon or
 * the browser reported, the request id to find it in the daemon log, and a
 * retry. It stands in for the list, so a failure is never mistaken for an
 * empty library.
 */
function NetworkListError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const message =
    error instanceof TimeoutError
      ? t('configPicker.loadTimedOut')
      : error instanceof Error
        ? error.message
        : String(error);
  const apiError = error instanceof ApiError ? error : null;
  return (
    <div
      className="stack-sm rounded-lg border border-status-error/30 bg-status-error/10 pad-sm"
      data-testid="config-picker-load-error"
    >
      <SmallText className="font-semibold text-status-error-strong">
        {t('configPicker.loadFailed')}
      </SmallText>
      <ApiErrorMessage message={message} details={apiError?.details} />
      {apiError?.requestId && (
        <SmallText className="font-mono text-text-muted" data-testid="config-picker-request-id">
          {t('configPicker.requestId', { id: apiError.requestId })}
        </SmallText>
      )}
      <SmallText className="text-text-muted">{t('configPicker.loadFailedNextStep')}</SmallText>
      <div>
        <Button
          variant="ghost"
          size="sm"
          onClick={onRetry}
          icon={<RefreshCw className={iconSizes.sm} />}
          data-testid="config-picker-retry"
        >
          {tCommon('buttons.retry')}
        </Button>
      </div>
    </div>
  );
}

/**
 * ConfigsList renders the network list as up to three zones:
 *   1. Local upload (only when the user has picked a file on this page)
 *   2. Favorites   (only when there are starred entries — hidden during search)
 *   3. All         (everything else, or all matches when searching)
 *
 * Each zone gets a small heading with a count so the list stays scannable
 * even when there are dozens of saved networks.
 */
export function ConfigsList({
  sections,
  loading,
  loadError,
  onRetry,
  viewMode,
  isSelected,
  isFavorite,
  onSelect,
  onToggleFavorite,
  onClearLocal,
  onDuplicate,
  duplicating,
  canDuplicate,
  searching,
}: {
  sections: ConfigSections;
  loading: boolean;
  /** Why the network list did not load, or null when it did. */
  loadError: unknown;
  onRetry: () => void;
  viewMode: ViewMode;
  isSelected: (item: ConfigItem) => boolean;
  isFavorite: (key: string) => boolean;
  onSelect: (item: ConfigItem) => void;
  onToggleFavorite: (key: string) => void;
  onClearLocal: () => void;
  onDuplicate: (name: string) => void;
  /** Name of the example being copied right now, if any. */
  duplicating: string | null;
  canDuplicate: boolean;
  searching: boolean;
}) {
  const { t } = useTranslation('pages');

  if (loading) {
    return (
      <SmallText className="text-text-muted" data-testid="config-picker-loading">
        {t('configPicker.loadingNetworks')}
      </SmallText>
    );
  }

  const failed = loadError !== null;
  const total = sections.local.length + sections.favorites.length + sections.all.length;
  if (total === 0 && !failed) {
    return (
      <SmallText className="text-text-muted" data-testid="config-picker-empty">
        {searching ? t('configPicker.noMatches') : t('configPicker.noNetworks')}
      </SmallText>
    );
  }

  const renderSection = (label: string, items: ConfigItem[]) => {
    if (items.length === 0) return null;
    return (
      <section className="stack-sm" key={label}>
        <header className="flex items-baseline gap-compact">
          <h3 className="text-xs font-semibold uppercase tracking-wider text-text-muted">
            {label}
          </h3>
          <span className="text-xs text-text-muted">· {items.length}</span>
        </header>
        {viewMode === 'grid' ? (
          <div className="grid grid-cols-1 gap-default sm:grid-cols-2 xl:grid-cols-3">
            {items.map((item) => (
              <ConfigCard
                key={item.key}
                item={item}
                selected={isSelected(item)}
                favorited={isFavorite(item.key)}
                onSelect={onSelect}
                onToggleFavorite={onToggleFavorite}
                onClearLocal={onClearLocal}
                onDuplicate={onDuplicate}
                duplicating={duplicating === item.name}
                canDuplicate={canDuplicate && duplicating === null}
              />
            ))}
          </div>
        ) : (
          <ul className="divide-y divide-knob/5 overflow-hidden rounded-lg border border-surface-border bg-bg-base/40">
            {items.map((item) => (
              <ConfigRow
                key={item.key}
                item={item}
                selected={isSelected(item)}
                favorited={isFavorite(item.key)}
                onSelect={onSelect}
                onToggleFavorite={onToggleFavorite}
                onClearLocal={onClearLocal}
                onDuplicate={onDuplicate}
                duplicating={duplicating === item.name}
                canDuplicate={canDuplicate && duplicating === null}
              />
            ))}
          </ul>
        )}
      </section>
    );
  };

  // A local upload still renders beside a failed list: it does not come from
  // the library, and it is the way to run something while the list is down.
  return (
    <div className="max-h-[480px] stack-lg overflow-y-auto pr-1">
      {failed && <NetworkListError error={loadError} onRetry={onRetry} />}
      {renderSection(t('configPicker.localUploadSection'), sections.local)}
      {!searching && renderSection(t('configPicker.favoritesSection'), sections.favorites)}
      {renderSection(
        searching ? t('configPicker.resultsSection') : t('configPicker.allNetworksSection'),
        sections.all,
      )}
    </div>
  );
}

function FavoriteStar({
  itemKey,
  favorited,
  onToggle,
  compact,
}: {
  itemKey: string;
  favorited: boolean;
  onToggle: (key: string) => void;
  compact?: boolean;
}) {
  const { t } = useTranslation('pages');
  const label = favorited
    ? t('configPicker.removeFromFavorites')
    : t('configPicker.addToFavorites');
  return (
    <Tooltip text={label}>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          onToggle(itemKey);
        }}
        aria-pressed={favorited}
        aria-label={label}
        className={`rounded p-1 transition-colors ${
          favorited
            ? 'text-status-warning hover:text-status-warning'
            : 'text-text-muted hover:text-status-warning'
        } ${compact ? '' : 'hover:bg-surface-hover'}`}
      >
        <Star
          className={compact ? iconSizes.sm : iconSizes.md}
          fill={favorited ? 'currentColor' : 'none'}
        />
      </button>
    </Tooltip>
  );
}

function ExampleBadge({ name }: { name: string }) {
  const { t } = useTranslation('pages');
  return (
    <Tooltip text={t('configPicker.exampleTitle')}>
      {(description) => (
        <span {...description} data-testid={`config-example-badge-${name}`}>
          <CategoryChip label={t('configPicker.exampleTag')} />
        </span>
      )}
    </Tooltip>
  );
}

function DuplicateButton({
  name,
  busy,
  disabled,
  onDuplicate,
}: {
  name: string;
  busy: boolean;
  disabled: boolean;
  onDuplicate: (name: string) => void;
}) {
  const { t } = useTranslation('pages');
  return (
    <Tooltip text={t('configPicker.duplicateTitle', { name })}>
      <button
        type="button"
        data-testid={`config-duplicate-${name}`}
        disabled={disabled}
        onClick={(e) => {
          e.stopPropagation();
          onDuplicate(name);
        }}
        className="rounded border border-surface-border bg-bg-surface/60 px-cell py-compact-md text-xs font-medium text-text-primary hover:bg-surface-hover disabled:cursor-not-allowed disabled:opacity-50"
      >
        {busy ? t('configPicker.duplicating') : t('configPicker.duplicateButton')}
      </button>
    </Tooltip>
  );
}

function ConfigCard({
  item,
  selected,
  favorited,
  onSelect,
  onToggleFavorite,
  onClearLocal,
  onDuplicate,
  duplicating,
  canDuplicate,
}: SharedItemProps) {
  const { t } = useTranslation('pages');
  const Icon = item.kind === 'saved' ? FolderOpen : HardDrive;
  const tint =
    item.kind === 'saved'
      ? 'bg-status-success/15 text-status-success-strong border-status-success/30'
      : 'bg-status-info/15 text-status-info-strong border-status-info/30';

  return (
    <div
      data-testid={`config-item-${item.key}`}
      className={`flex flex-col gap-default rounded-lg border pad-sm transition-colors ${
        selected
          ? 'border-brand-accent/50 bg-brand-primary/10'
          : 'border-surface-border bg-bg-base/40 hover:border-brand-primary/30'
      }`}
    >
      <div className="flex items-start justify-between gap-compact">
        <div className={`rounded-md border pad-xs ${tint}`}>
          <Icon className={iconSizes.lg} />
        </div>
        {item.kind !== 'local' && (
          <FavoriteStar itemKey={item.key} favorited={favorited} onToggle={onToggleFavorite} />
        )}
      </div>
      <div>
        <div className="font-semibold text-text-primary">{item.name}</div>
        <SmallText className="mt-0.5 line-clamp-2 text-text-muted">
          {item.description || t('configPicker.noDescription')}
        </SmallText>
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        {item.kind !== 'local' && (
          <CategoryChip label={t('configPicker.deviceCount', { count: item.deviceCount })} />
        )}
        {isExample(item) && <ExampleBadge name={item.name} />}
      </div>
      <div className="flex gap-compact">
        {selected ? (
          <div className="flex flex-1 items-center justify-center gap-1.5 rounded bg-brand-primary/20 px-cell py-compact-md text-xs font-medium text-brand-primary-strong ring-1 ring-brand-accent/60">
            <Check className={iconSizes.sm} />
            <span>{t('configPicker.selectedLabel')}</span>
          </div>
        ) : (
          <Tooltip text={t('configPicker.selectNetworkTitle')}>
            <button
              type="button"
              onClick={() => onSelect(item)}
              className="flex-1 rounded bg-brand-primary/10 px-cell py-compact-md text-xs font-medium text-brand-primary-strong ring-1 ring-brand-accent/40 hover:bg-brand-primary/20"
            >
              {t('configPicker.selectButton')}
            </button>
          </Tooltip>
        )}
        {isExample(item) && (
          <DuplicateButton
            name={item.name}
            busy={duplicating}
            disabled={!canDuplicate}
            onDuplicate={onDuplicate}
          />
        )}
        {item.kind === 'local' && (
          <Tooltip text={t('configPicker.dropLocalFileTitle')}>
            <button
              type="button"
              onClick={onClearLocal}
              className="rounded border border-status-error/30 bg-status-error/10 px-cell py-compact-md text-xs font-medium text-status-error-strong hover:bg-status-error/20"
            >
              {t('configPicker.clearButton')}
            </button>
          </Tooltip>
        )}
      </div>
    </div>
  );
}

function ConfigRow({
  item,
  selected,
  favorited,
  onSelect,
  onToggleFavorite,
  onClearLocal,
  onDuplicate,
  duplicating,
  canDuplicate,
}: SharedItemProps) {
  const { t } = useTranslation('pages');
  return (
    <li
      data-testid={`config-item-${item.key}`}
      className={`flex items-center gap-default px-3 py-row transition-colors ${
        selected ? 'bg-brand-primary/10' : 'hover:bg-surface-hover'
      }`}
    >
      {item.kind !== 'local' && (
        <FavoriteStar
          itemKey={item.key}
          favorited={favorited}
          onToggle={onToggleFavorite}
          compact
        />
      )}
      <Tooltip text={t('configPicker.selectItemTitle', { name: item.name })}>
        <button type="button" onClick={() => onSelect(item)} className="flex-1 text-left">
          <div className="flex items-center gap-compact">
            <span className="font-medium text-text-primary">{item.name}</span>
            {item.kind !== 'local' && (
              <CategoryChip label={t('configPicker.deviceCount', { count: item.deviceCount })} />
            )}
            {item.kind === 'local' && <CategoryChip label={t('configPicker.localTag')} />}
            {isExample(item) && <ExampleBadge name={item.name} />}
          </div>
          {item.description && (
            <SmallText
              className={`mt-0.5 line-clamp-1 text-text-muted ${
                item.kind === 'saved' ? 'font-mono text-[11px] text-text-muted' : ''
              }`}
            >
              {item.description}
            </SmallText>
          )}
        </button>
      </Tooltip>
      {isExample(item) && (
        <DuplicateButton
          name={item.name}
          busy={duplicating}
          disabled={!canDuplicate}
          onDuplicate={onDuplicate}
        />
      )}
      {item.kind === 'local' && (
        <Tooltip text={t('configPicker.dropLocalFileTitle')}>
          <button
            type="button"
            onClick={onClearLocal}
            className="text-xs font-medium text-status-error hover:text-status-error"
          >
            {t('configPicker.clearButton')}
          </button>
        </Tooltip>
      )}
    </li>
  );
}
