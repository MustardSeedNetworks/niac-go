import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button, ButtonLink } from '@mustardseednetworks/ui-shared/Button';
import { Card, CardRow } from '@mustardseednetworks/ui-shared/Card';
import { CopyButton } from '@mustardseednetworks/ui-shared/CopyButton';
import { Skeleton } from '@mustardseednetworks/ui-shared/Skeleton';
import { useQueryClient } from '@tanstack/react-query';
import { FileCog } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { parseDocument } from 'yaml';
import { fetchConfig, updateConfig, updateDevice } from '../api/client';
import { isApiError } from '../api/errors';
import { findingLine } from '../api/findingText';
import type { LibraryFileEntry } from '../api/library-client';
import type { DeviceSummary } from '../api/types';
import { YamlEditor } from '../components/config/YamlEditor';
import { DeviceTable } from '../components/DeviceTable';
import { UnsavedChangesModal } from '../components/device-editor/UnsavedChangesModal';
import {
  type UnsavedChangesGuard,
  useUnsavedChangesGuard,
} from '../components/device-editor/useUnsavedChangesGuard';
import { SourceBadge } from '../components/library/SourceBadge';
import { TableSection } from '../components/TableSection';
import { POLL_INTERVALS } from '../constants/polling';
import { useAppContext } from '../contexts/AppContext';
import { useActionFailure } from '../hooks/useActionFailure';
import { useCopyLabels } from '../hooks/useCopy';
import { type Edits, useEdits } from '../hooks/useEdits';
import {
  useConfigResource,
  useDevicesResource,
  useLibraryResource,
} from '../hooks/usePageResources';
import { ActionButton } from '../ui/ActionButton';
import { ActionFailure } from '../ui/ActionFailure';
import { linkTo } from '../ui/linkTo';
import { SmallText } from '../ui/Typography';
import { type DeviceFragment, findDeviceFragment } from '../utils/device-fragment';
import { formatBytes, formatTime } from '../utils/format';

/** The YAML in the editor, with the version of the config it was read from. */
interface EditedDocument {
  text: string;
  revision: string;
}

const sameDocument = (a: EditedDocument, b: EditedDocument) =>
  a.text === b.text && a.revision === b.revision;

/**
 * Devices Page - list + detail over the loaded config.
 *
 * The list and the editor used to be two cards that did not talk to each
 * other: selecting a device meant nothing, and the only way to change one was
 * to find it by eye in the whole-config YAML. Selecting a device now opens
 * that device's own block in the detail pane; saving splices it back into the
 * config, which is still what the daemon accepts. Clearing the selection
 * returns the pane to whole-config editing, which is the only way to reach
 * anything that is not a device.
 */
export function DevicesPage() {
  const [selected, setSelected] = useState<string | null>(null);
  const { sessionId } = useAppContext();
  const config = useConfigResource(sessionId);
  // The device's own block, located in the loaded config. Null whenever the
  // pane is showing the whole config — either because nothing is selected, or
  // because the selected device has no block the parser can find, in which
  // case the pane says so rather than editing something else.
  const fragment = useMemo(
    () => (config.data && selected ? findDeviceFragment(config.data.content, selected) : null),
    [config.data, selected],
  );
  const edits = useEdits(
    useMemo(
      () => ({
        text: fragment ? fragment.text : (config.data?.content ?? ''),
        revision: config.data?.revision ?? '',
      }),
      [config.data, fragment],
    ),
    sameDocument,
  );
  const guard = useUnsavedChangesGuard(edits.dirty);
  const select = (name: string | null) => {
    if (name !== selected) guard.requestAction(() => setSelected(name));
  };

  return (
    <div className="grid grid-cols-1 gap-spacious xl:grid-cols-2">
      <DeviceListCard selected={selected} onSelect={select} />
      {/* Selection changes only after the guard has saved or discarded edits, so
          what the pane says about the last document goes with it. */}
      <ConfigEditorCard
        key={selected}
        selected={selected}
        onClearSelection={() => select(null)}
        config={config}
        fragment={fragment}
        edits={edits}
        guard={guard}
      />
    </div>
  );
}

/**
 * Device List Card - Shows devices from current config
 */
function DeviceListCard({
  selected,
  onSelect,
}: {
  selected: string | null;
  onSelect: (name: string) => void;
}) {
  const { t } = useTranslation('pages');
  const { sessionId } = useAppContext();
  const { data: devices, loading, error } = useDevicesResource(sessionId);

  return (
    <TableSection
      title={t('devices.title')}
      description={t('devices.subtitle')}
      data-testid="devices-card"
    >
      {loading && !devices ? (
        <div role="status" aria-label={t('devices.title')}>
          <Skeleton className="h-40 w-full" />
        </div>
      ) : error ? (
        <Alert tone="error">{error.message}</Alert>
      ) : (
        <>
          <LeftOutRows devices={devices ?? []} />
          <DeviceTable
            devices={devices ?? []}
            selectedName={selected}
            onSelect={(device) => onSelect(device.name)}
          />
          <div>
            <ButtonLink variant="primary" renderLink={linkTo('/device-config')}>
              {t('devices.editInLibrary')}
            </ButtonLink>
          </div>
        </>
      )}
    </TableSection>
  );
}

const LEFT_OUT_SHOWN = 5;

/** Names the devices whose walk holds rows that nothing answers. */
function LeftOutRows({ devices }: { devices: DeviceSummary[] }) {
  const { t } = useTranslation('pages');
  const found = devices.flatMap(({ name, walkRowsLeftOut: lost }) =>
    lost ? [{ name, lost }] : [],
  );
  if (found.length === 0) return null;
  return (
    <Alert
      tone="warning"
      title={t('devices.walkRowsLeftOut.title')}
      data-testid="walk-rows-left-out"
    >
      <ul>
        {found.slice(0, LEFT_OUT_SHOWN).map(({ name, lost }) => (
          <li key={name} className="break-words">
            {t('devices.walkRowsLeftOut.device', {
              name,
              count: lost.rows,
              line: lost.line,
              object: lost.object || '—',
            })}
          </li>
        ))}
      </ul>
      {found.length > LEFT_OUT_SHOWN && (
        <p>{t('devices.walkRowsLeftOut.more', { count: found.length - LEFT_OUT_SHOWN })}</p>
      )}
    </Alert>
  );
}

/**
 * fragmentProblem names why a device fragment cannot be saved, as an i18n key
 * suffix, or null when it is fine. Parsing here rather than letting the splice
 * run means a malformed edit is refused whole, instead of being written into
 * the config for the daemon to reject after it has already replaced the file.
 */
function fragmentProblem(
  text: string,
): 'deviceFragmentInvalid' | 'deviceFragmentNameMissing' | null {
  const doc = parseDocument(text);
  if (doc.errors.length > 0) {
    return 'deviceFragmentInvalid';
  }
  const name = doc.get('name');
  if (typeof name !== 'string' || name.trim() === '') {
    return 'deviceFragmentNameMissing';
  }
  return null;
}

/**
 * Config Editor Card - YAML configuration editor
 */
function ConfigEditorCard({
  selected,
  onClearSelection,
  config,
  fragment,
  edits,
  guard,
}: {
  selected: string | null;
  onClearSelection: () => void;
  config: ReturnType<typeof useConfigResource>;
  fragment: DeviceFragment | null;
  edits: Edits<EditedDocument>;
  guard: UnsavedChangesGuard;
}) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const { sessionId } = useAppContext();
  const { data, loading, error } = config;
  const { dirty } = edits;
  const value = edits.value.text;
  // The walk list only populates a picker, so a failure is a toast rather than
  // a blocked editor -- but an empty picker and an unreachable library look the
  // same, and only one of them is the operator's problem.
  const { data: walkFiles } = useLibraryResource('walks', {
    intervalMs: POLL_INTERVALS.verySlow,
    errorToast: { title: t('devices.walkListFailed') },
  });
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  // Why the last save (or walk copy) failed, with the daemon's findings and
  // request ID; kept until the operator edits the text.
  const saveFailure = useActionFailure([value]);
  // Line reported by a structured YAML parse error (see internal/api
  // ErrorDetail.line), so the editor can highlight and scroll to it.
  const [errorLine, setErrorLine] = useState<number | null>(null);

  const fragmentMissing = selected !== null && data !== null && fragment === null;

  const handleChange = (newValue: string) => {
    edits.change(({ revision }) => ({ text: newValue, revision }));
    setStatus(null);
    setErrorLine(null);
  };

  const handleReset = () => {
    edits.discard();
    setStatus(null);
    setErrorLine(null);
  };

  // The pane holds one device out of the whole file, and only the file has a
  // revision here. When that moved on because something else in the file did,
  // this device's own text is unchanged and the edit still stands.
  const saveDevice = async (name: string) => {
    const { text: openedText, revision } = edits.base;
    try {
      return await updateDevice(name, value, revision);
    } catch (err) {
      if (!isApiError(err) || err.code !== 'conflict') throw err;
      const current = await fetchConfig();
      if (findDeviceFragment(current.content, name)?.text !== openedText) throw err;
      return await updateDevice(name, value, current.revision);
    }
  };

  const handleSave = async () => {
    if (!dirty || saving) {
      return !dirty;
    }
    if (fragment) {
      const problem = fragmentProblem(value);
      if (problem) {
        saveFailure.setError({ message: t(`devices.${problem}`) });
        return false;
      }
    }
    setSaving(true);
    setStatus(null);
    saveFailure.clear();
    setErrorLine(null);
    try {
      if (fragment && selected) {
        // #2173: a per-device edit goes to the device route, which stays at
        // read-write. Splicing the block into the whole document and PUTting
        // /api/v1/config would make routine device editing need an admin
        // token, because that endpoint replaces the entire topology.
        const saved = await saveDevice(selected);
        edits.saved(edits.value, { text: value, revision: saved.revision ?? '' });
        // The daemon reserialises the file, so the block it now holds is read back.
        await queryClient.invalidateQueries({ queryKey: ['config'], exact: true });
        await queryClient.invalidateQueries({ queryKey: ['config-devices'] });
        await queryClient.invalidateQueries({ queryKey: ['config-device'] });
      } else {
        const updated = await updateConfig({ content: value }, edits.base.revision);
        edits.saved(edits.value, { text: updated.content, revision: updated.revision });
        await queryClient.cancelQueries({ queryKey: ['config'], exact: true });
        queryClient.setQueryData(['config'], updated);
        await queryClient.invalidateQueries({ queryKey: ['config-devices'] });
        await queryClient.invalidateQueries({ queryKey: ['config-device'] });
      }
      setStatus(fragment ? t('devices.deviceSaved') : t('devices.configSaved'));
      return true;
    } catch (err) {
      setErrorLine(isApiError(err) ? findingLine(err.details[0]) : null);
      saveFailure.fail(err);
      // Reset then loads the version that is saved now.
      if (isApiError(err) && err.code === 'conflict') {
        await queryClient.invalidateQueries({ queryKey: ['config'], exact: true });
      }
      return false;
    } finally {
      setSaving(false);
    }
  };

  // No scenario running is a normal empty state, not an error worth
  // surfacing: render a clean prompt to go pick one. A run that stopped after
  // the status poll answers precondition (422) and reads the same way. A real
  // read failure (config_read_failed) still surfaces as an error.
  const noConfigLoaded = sessionId === null || (isApiError(error) && error.code === 'precondition');

  if (noConfigLoaded && !data) {
    return (
      <Card
        title={t('devices.yamlEditorTitle')}
        subtitle={t('devices.yamlEditorSubtitle')}
        icon={<FileCog className="h-5 w-5" />}
        status="success"
        statusLabel={tCommon('statusLabel.success')}
        empty={t('devices.noConfigMessage')}
        data-testid="config-editor-idle"
      />
    );
  }

  const editingDevice = fragment !== null;

  return (
    <>
      <UnsavedChangesModal
        open={guard.pending}
        error={saveFailure.error?.message}
        saving={saving}
        onCancel={guard.cancelNavigate}
        onDiscard={() => {
          edits.discard();
          guard.confirmNavigate();
        }}
        onSave={() => {
          void handleSave().then((saved) => {
            if (saved) guard.confirmNavigate();
          });
        }}
      />
      {dirty && error && (
        <p role="alert" className="text-status-error">
          {error.message}
        </p>
      )}
      <Card
        title={editingDevice ? t('devices.deviceEditorTitle') : t('devices.yamlEditorTitle')}
        subtitle={
          editingDevice ? t('devices.deviceEditorSubtitle') : t('devices.yamlEditorSubtitle')
        }
        icon={<FileCog className="h-5 w-5" />}
        status={dirty ? 'warning' : 'success'}
        statusLabel={dirty ? tCommon('statusLabel.warning') : tCommon('statusLabel.success')}
        loading={loading && !data}
        {...(!dirty && error ? { error: error.message } : {})}
        data-testid="config-editor-card"
      >
        {data ? (
          <>
            {editingDevice ? (
              <CardRow label={t('devices.selectedLabel')} value={selected ?? ''} mono />
            ) : (
              <>
                <CardRow label={tCommon('labels.path')} value={data.path} mono />
                <CardRow label={tCommon('labels.updatedAt')} value={formatTime(data.modifiedAt)} />
                <CardRow label={tCommon('labels.size')} value={formatBytes(data.sizeBytes)} />
              </>
            )}
            {fragmentMissing && (
              <SmallText className="mt-heading text-status-warning" data-testid="fragment-missing">
                {t('devices.deviceFragmentMissing')}
              </SmallText>
            )}
            <YamlEditor
              ariaLabel={t('devices.yamlEditorTitle')}
              className="mt-heading"
              height="18rem"
              value={value}
              onChange={handleChange}
              readOnly={loading || saving}
              errorLine={errorLine}
            />
            {status && <SmallText className="text-status-success">{status}</SmallText>}
            <ActionFailure error={saveFailure.error} data-testid="config-save-error" />
            <div className="flex flex-wrap gap-default mt-heading">
              <ActionButton
                variant="primary"
                action={fragment ? 'edit' : 'admin'}
                disabled={!dirty || saving}
                onClick={handleSave}
                // #2173: the same control saves either one device or the whole
                // document. A whole-document save is a topology replacement and
                // needs admin; a per-device save stays a routine operator edit.
                title={t('devices.saveReloadTitle')}
              >
                {saving ? t('devices.savingLabel') : t('devices.saveReloadButton')}
              </ActionButton>
              <Button variant="secondary" disabled={!dirty || saving} onClick={handleReset}>
                {t('devices.discardChangesButton')}
              </Button>
              {selected !== null && (
                <Button
                  variant="secondary"
                  onClick={onClearSelection}
                  data-testid="edit-whole-config"
                >
                  {t('devices.wholeConfigButton')}
                </Button>
              )}
            </div>
            <SmallText className="mt-inline text-text-muted">
              {t('devices.saveHelpTextPrefix')} <code>niac validate</code>
              {t('devices.saveHelpTextSuffix')}
            </SmallText>
            <WalkFileBrowser files={walkFiles ?? []} />
          </>
        ) : null}
      </Card>
    </>
  );
}

/**
 * Walk File Browser - Browse available SNMP walks
 */
function WalkFileBrowser({ files }: { files: LibraryFileEntry[] }) {
  const { t } = useTranslation('pages');
  const copyLabels = useCopyLabels(t('devices.copyNameButton'));
  if (files.length === 0) {
    return null;
  }
  return (
    <div className="stack-sm">
      <SmallText className="text-text-muted">{t('devices.availableSnmpWalks')}</SmallText>
      <div className="max-h-48 stack-xs overflow-y-auto rounded-xl border border-surface-border bg-surface-base/50 pad-xs text-sm text-text-secondary">
        {files.map((file) => (
          <div
            key={file.name}
            className="flex flex-wrap items-center justify-between gap-compact rounded-lg border border-surface-border bg-surface-raised/50 px-3 py-row"
          >
            <div>
              <p className="text-text-primary">{file.name}</p>
              <SourceBadge source={file.source} />
            </div>
            <div className="flex flex-wrap items-center gap-compact">
              <CopyButton text={file.name} labels={copyLabels} />
              <Link
                to="/device-config/new#snmp"
                className="text-sm text-brand-accent hover:underline whitespace-nowrap"
              >
                {t('devices.useInEditor')}
              </Link>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

export default DevicesPage;
