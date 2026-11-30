import { FileUp, LayoutGrid, List, Search } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { importConfig } from '../../api/client';
import { duplicateLibraryNetwork, fetchLibraryNetworks } from '../../api/library-client';
import type { LibraryNetwork } from '../../api/types';
import { iconSizes } from '../../constants/sizes';
import { useActionPermission } from '../../contexts/ScopeContext';
import { useFavorites } from '../../hooks/useFavorites';
import { Tooltip } from '../../shared/Tooltip';
import { SmallText } from '../../ui/Typography';
import {
  type ConfigItem,
  type ConfigPickerProps,
  FAVORITES_STORAGE_KEY,
  readPref,
  VIEW_PREF_KEY,
  type ViewMode,
  writePref,
} from './ConfigPicker.types';
import { ViewToggle } from './ConfigPickerControls';
import { ConfigsList } from './ConfigPickerList';

export type { ConfigPickerProps } from './ConfigPicker.types';

/**
 * ConfigPicker is the single network-picker for the Simulation page.
 * Library networks (the shipped examples and the user's own) are one
 * flat list; the user only sees "favorites" vs "everything else", with a
 * one-shot local upload pinned above both when present. Subcomponents:
 *
 *   ConfigPicker.types.ts     — ConfigItem, props, persisted-pref helpers
 *   ConfigPickerControls.tsx  — grid/list view toggle
 *   ConfigPickerList.tsx      — card grid + compact list presenters
 */
export function ConfigPicker({
  selection,
  onSelectUserConfig,
  onUpload,
  uploadFile,
}: ConfigPickerProps) {
  const { t } = useTranslation('pages');
  const [userConfigs, setUserConfigs] = useState<LibraryNetwork[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [duplicating, setDuplicating] = useState<string | null>(null);
  const [duplicateNotice, setDuplicateNotice] = useState<
    { kind: 'saved'; name: string } | { kind: 'failed'; reason: string } | null
  >(null);
  const duplicatePermission = useActionPermission('edit');
  const [search, setSearch] = useState('');
  const [viewMode, setViewMode] = useState<ViewMode>(() => readPref(VIEW_PREF_KEY, 'grid'));
  const { isFavorite, toggleFavorite } = useFavorites(FAVORITES_STORAGE_KEY);

  // A failed list is reported as a failure, never as an empty library: the
  // operator cannot pick anything until it loads, so they need to know it
  // did not, and why (#3207).
  const loadNetworks = useCallback(async (isCancelled: () => boolean) => {
    setLoading(true);
    setLoadError(null);
    try {
      const networks = await fetchLibraryNetworks();
      if (!isCancelled()) setUserConfigs(networks);
    } catch (err) {
      if (!isCancelled()) setLoadError(err);
    } finally {
      if (!isCancelled()) setLoading(false);
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    void loadNetworks(() => cancelled);
    return () => {
      cancelled = true;
    };
  }, [loadNetworks]);

  // Build the unified list — local upload first (most recent action), then
  // the library networks.
  const items: ConfigItem[] = useMemo(() => {
    const list: ConfigItem[] = [];
    if (uploadFile) {
      list.push({
        kind: 'local',
        key: 'local:current',
        name: uploadFile.name,
        description: t('configPicker.localFileSize', {
          size: (uploadFile.size / 1024).toFixed(1),
        }),
        deviceCount: 0,
        file: uploadFile,
      });
    }
    for (const c of userConfigs) {
      list.push({
        kind: 'saved',
        key: `saved:${c.name}`,
        name: c.name,
        description: c.description || c.useCase || '',
        deviceCount: c.deviceCount,
        config: c,
      });
    }
    return list;
  }, [userConfigs, uploadFile, t]);

  /**
   * Searching narrows the list and keeps results alphabetical regardless
   * of star status — otherwise filtering would hide what the user typed
   * behind the favorites zone. Browsing (empty search) sorts favorites
   * first, then non-favorites, both alphabetical. The transient "local"
   * upload always pins to the very top, since it's the user's last
   * action.
   */
  const sections = useMemo(() => {
    const q = search.trim().toLowerCase();
    const matchesQuery = (item: ConfigItem) =>
      !q || [item.name, item.description].some((value) => value.toLowerCase().includes(q));

    const byName = (a: ConfigItem, b: ConfigItem) => a.name.localeCompare(b.name);

    const local = items.filter((i) => i.kind === 'local' && matchesQuery(i));
    const matched = items.filter((i) => i.kind !== 'local' && matchesQuery(i));

    if (q) {
      return { local, favorites: [], all: matched.sort(byName) };
    }

    const favorites = matched.filter((i) => isFavorite(i.key)).sort(byName);
    const all = matched.filter((i) => !isFavorite(i.key)).sort(byName);
    return { local, favorites, all };
  }, [items, isFavorite, search]);

  const updateViewMode = (mode: ViewMode) => {
    setViewMode(mode);
    writePref(VIEW_PREF_KEY, mode);
  };

  const handleSelectItem = (item: ConfigItem) => {
    if (item.kind === 'saved') onSelectUserConfig(item.config);
    // local items are already "selected" — RuntimeControlPage tracks them as
    // the upload file. Selecting again is a no-op.
  };

  // The daemon makes the copy, so a multi-megabyte pack never crosses the
  // browser. The list is read again afterwards so the copy appears, as the
  // operator's own network, beside the example it came from.
  const handleDuplicate = async (name: string) => {
    setDuplicating(name);
    setDuplicateNotice(null);
    try {
      const saved = await duplicateLibraryNetwork({ copyFrom: name });
      setUserConfigs(await fetchLibraryNetworks());
      setDuplicateNotice({ kind: 'saved', name: saved.name });
    } catch (err) {
      setDuplicateNotice({
        kind: 'failed',
        reason: err instanceof Error ? err.message : String(err),
      });
    } finally {
      setDuplicating(null);
    }
  };

  const handleClearLocal = () => {
    onUpload(null);
  };

  const isItemSelected = (item: ConfigItem): boolean => {
    if (item.kind === 'saved')
      return selection.source === 'userConfig' && selection.name === item.name;
    return selection.source === 'upload';
  };

  const [convertingDsl, setConvertingDsl] = useState(false);
  const conversionPermission = useActionPermission('admin');
  const [convertError, setConvertError] = useState<string | null>(null);

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0] ?? null;
    setConvertError(null);
    if (!file) {
      onUpload(null);
      return;
    }
    // Sniff the first 4 KB for the legacy Java-DSL signature:
    //   device <name> {
    // If we see it, transparently convert via /api/v1/config/import
    // and hand the user a YAML File they can run directly. Removes the
    // separate converter card from the user's mental model.
    const head = await file.slice(0, 4096).text();
    const isJavaDsl = /^\s*device\s+[\w.-]+\s*\{/m.test(head);
    if (!isJavaDsl) {
      onUpload(file);
      return;
    }
    if (conversionPermission.disabled) {
      setConvertError(conversionPermission.title);
      return;
    }
    setConvertingDsl(true);
    try {
      const text = await file.text();
      const result = await importConfig({ format: 'java-dsl', content: text });
      const yamlName = `${file.name.replace(/\.(cfg|conf|txt)$/i, '')}.yaml`;
      const yamlFile = new File([result.yaml], yamlName, { type: 'application/x-yaml' });
      onUpload(yamlFile);
    } catch (err) {
      setConvertError(
        err instanceof Error
          ? t('configPicker.javaDslConvertFailedWithReason', { reason: err.message })
          : t('configPicker.javaDslConvertFailed'),
      );
    } finally {
      setConvertingDsl(false);
    }
  };

  return (
    <div className="stack">
      {/* Upload + clear */}
      <div className="flex flex-wrap items-center gap-compact">
        <div className="flex-1" />
        <Tooltip text={t('configPicker.pickFromDiskTitle')}>
          {(description) => (
            <label
              htmlFor="config-upload"
              className={`relative flex items-center gap-1.5 rounded border border-surface-border bg-bg-surface/60 px-3 py-compact text-xs font-medium text-text-primary hover:bg-surface-hover focus-within:ring-2 focus-within:ring-brand-accent ${
                convertingDsl ? 'cursor-wait opacity-60' : 'cursor-pointer'
              }`}
            >
              <FileUp className={iconSizes.sm} />
              {convertingDsl
                ? t('configPicker.converting')
                : uploadFile
                  ? t('configPicker.replaceLocalFile')
                  : t('configPicker.uploadLocalFile')}
              <input
                {...description}
                id="config-upload"
                data-testid="config-upload"
                type="file"
                accept=".yaml,.yml,.cfg,.conf,.txt"
                onChange={handleFileChange}
                disabled={convertingDsl}
                className="absolute inset-0 w-full opacity-0 cursor-pointer"
              />
            </label>
          )}
        </Tooltip>
        {uploadFile && (
          <button
            type="button"
            onClick={handleClearLocal}
            className="text-xs font-medium text-status-error hover:text-status-error"
          >
            {t('configPicker.clearButton')}
          </button>
        )}
      </div>
      {convertError && (
        <SmallText className="text-status-error" role="alert">
          {convertError}
        </SmallText>
      )}

      {duplicateNotice?.kind === 'saved' && (
        <SmallText
          className="text-status-success"
          role="status"
          data-testid="config-duplicate-saved"
        >
          {t('configPicker.duplicateSaved', { name: duplicateNotice.name })}
        </SmallText>
      )}
      {duplicateNotice?.kind === 'failed' && (
        <SmallText className="text-status-error" role="alert" data-testid="config-duplicate-failed">
          {t('configPicker.duplicateFailed', { reason: duplicateNotice.reason })}
        </SmallText>
      )}

      {/* Search + view toggle */}
      <div className="flex flex-wrap items-center gap-compact">
        <div className="relative min-w-48 flex-1">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-text-muted" />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('configPicker.searchPlaceholder')}
            data-testid="config-picker-search"
            className="w-full rounded border border-surface-border bg-bg-surface/60 py-row pl-9 pr-3 text-sm text-text-primary placeholder:text-text-muted focus:border-brand-accent focus:outline-none"
          />
        </div>
        <fieldset
          className="flex rounded border border-surface-border bg-bg-surface/60 p-0.5"
          aria-label={t('configPicker.viewDensityLabel')}
        >
          <ViewToggle
            active={viewMode === 'grid'}
            onClick={() => updateViewMode('grid')}
            icon={<LayoutGrid className={iconSizes.md} />}
            label={t('configPicker.cardView')}
          />
          <ViewToggle
            active={viewMode === 'list'}
            onClick={() => updateViewMode('list')}
            icon={<List className={iconSizes.md} />}
            label={t('configPicker.compactList')}
          />
        </fieldset>
      </div>

      {/* Sectioned list — local upload pinned, then favorites, then everything else */}
      <ConfigsList
        sections={sections}
        loading={loading}
        loadError={loadError}
        onRetry={() => void loadNetworks(() => false)}
        viewMode={viewMode}
        isSelected={isItemSelected}
        isFavorite={isFavorite}
        onSelect={handleSelectItem}
        onToggleFavorite={toggleFavorite}
        onClearLocal={handleClearLocal}
        onDuplicate={(name) => void handleDuplicate(name)}
        duplicating={duplicating}
        canDuplicate={!duplicatePermission.disabled}
        searching={search.trim().length > 0}
      />
    </div>
  );
}
