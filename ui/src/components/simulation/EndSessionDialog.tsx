import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { UseActionFailure } from '../../hooks/useActionFailure';
import type { UnsavedChoice } from '../../hooks/useEndSession';
import { ActionFailure } from '../../ui/ActionFailure';
import { useDialogLabels } from '../../ui/dialogLabels';
import { SmallText } from '../../ui/Typography';

interface EndSessionDialogProps {
  /** Which way the session ends; the words follow it. */
  kind: 'stop' | 'forget';
  pending: { unsaved: boolean; changedSinceSaved: boolean } | null;
  /** The question for a scenario that is saved. */
  title: string;
  message: ReactNode;
  confirmLabel: string;
  ending: boolean;
  saveFailure: UseActionFailure;
  onConfirm: (choice?: UnsavedChoice) => Promise<void>;
  onCancel: () => void;
}

/**
 * EndSessionDialog — the confirmation before a session is stopped or forgotten.
 * It offers to save a scenario that would be lost with it.
 */
export function EndSessionDialog({
  kind,
  pending,
  title,
  message,
  confirmLabel,
  ending,
  saveFailure,
  onConfirm,
  onCancel,
}: EndSessionDialogProps) {
  const dialogLabels = useDialogLabels();
  if (pending?.unsaved) {
    return (
      <UnsavedScenarioDialog
        kind={kind}
        changedSinceSaved={pending.changedSinceSaved}
        ending={ending}
        saveFailure={saveFailure}
        onConfirm={onConfirm}
        onCancel={onCancel}
      />
    );
  }
  return (
    <ConfirmDialog
      {...dialogLabels}
      open={pending !== null}
      onConfirm={() => void onConfirm()}
      onCancel={onCancel}
      title={title}
      message={message}
      confirmLabel={confirmLabel}
    />
  );
}

type UnsavedScenarioDialogProps = Pick<
  EndSessionDialogProps,
  'kind' | 'ending' | 'saveFailure' | 'onConfirm' | 'onCancel'
> & { changedSinceSaved: boolean };

function UnsavedScenarioDialog({
  kind,
  changedSinceSaved,
  ending,
  saveFailure,
  onConfirm,
  onCancel,
}: UnsavedScenarioDialogProps) {
  const { t } = useTranslation('pages');
  const { cancelLabel, closeLabel } = useDialogLabels();
  const [name, setName] = useState('');
  const nameId = useId();
  const formId = useId();
  const saveAs = name.trim();
  const words =
    kind === 'stop'
      ? {
          title: t('runtime.unsaved.stop.title'),
          message: t('runtime.unsaved.stop.message'),
          save: t('runtime.unsaved.stop.save'),
          discard: t('runtime.unsaved.stop.discard'),
        }
      : {
          title: t('runtime.unsaved.forget.title'),
          message: t('runtime.unsaved.forget.message'),
          save: t('runtime.unsaved.forget.save'),
          discard: t('runtime.unsaved.forget.discard'),
        };
  return (
    <Modal
      open
      title={words.title}
      closeLabel={closeLabel}
      onClose={onCancel}
      busy={ending}
      closeOnBackdrop={false}
      size="lg"
      data-testid="unsaved-scenario-dialog"
      footer={
        <>
          <Button
            variant="secondary"
            disabled={ending}
            onClick={onCancel}
            data-testid="unsaved-scenario-cancel"
          >
            {cancelLabel}
          </Button>
          <Button
            variant="destructive"
            disabled={ending}
            onClick={() => void onConfirm('discard')}
            data-testid="unsaved-scenario-discard"
          >
            {words.discard}
          </Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={ending || saveAs === ''}
            data-testid="unsaved-scenario-save"
          >
            {words.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="stack"
        onSubmit={(event) => {
          event.preventDefault();
          if (!ending && saveAs !== '') void onConfirm({ saveAs });
        }}
      >
        <div>
          {changedSinceSaved && (
            <SmallText role="alert" className="text-status-warning-strong">
              {t('runtime.unsaved.changedSinceSaved')}
            </SmallText>
          )}
          <SmallText>{words.message}</SmallText>
        </div>
        <div>
          <label htmlFor={nameId} className="block text-sm font-medium text-text-secondary mb-2">
            {t('runtime.unsaved.nameLabel')}
          </label>
          <Input
            id={nameId}
            type="text"
            autoComplete="off"
            value={name}
            disabled={ending}
            onChange={(event) => setName(event.target.value)}
            data-testid="unsaved-scenario-name"
          />
        </div>
        <ActionFailure error={saveFailure.error} data-testid="unsaved-scenario-error" />
      </form>
    </Modal>
  );
}
