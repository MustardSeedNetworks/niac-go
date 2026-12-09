import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { AttachmentMode, AttachmentPolicy } from '../../api/fabric-types';
import type { ActionErrorValue } from '../../shared/ActionError';
import { Button } from '../../shared/Button';
import { Modal } from '../../shared/Modal';
import { ActionFailure } from '../../ui/ActionFailure';
import { useDialogLabels } from '../../ui/dialogLabels';
import { StepUpPasswordField } from '../../ui/StepUpPasswordField';

interface ApproveInterfaceDialogProps {
  open: boolean;
  interfaceName: string;
  approving: boolean;
  /** Why the last approval was refused; shown inside the dialog. */
  error: ActionErrorValue | null;
  /** The approval and the administrator's password that confirms it (ADR 0010). */
  onApprove: (policy: AttachmentPolicy, password: string) => void;
  onCancel: () => void;
}

const inputClass =
  'rounded border border-surface-border bg-bg-elevated px-3 py-row text-sm text-text-primary';

/** VLANs as the operator types them: "200" or "200,201"; null when any is invalid. */
function parseVlans(text: string): number[] | null {
  const vlans = text
    .split(',')
    .map((item) => item.trim())
    .filter((item) => item !== '')
    .map(Number);
  if (vlans.length === 0) return null;
  if (vlans.some((vlan) => !Number.isInteger(vlan) || vlan < 1 || vlan > 4094)) return null;
  return [...new Set(vlans)].sort((a, b) => a - b);
}

/**
 * The administrator's one-time approval of an interface no attachment policy
 * names yet. Direct is the default; a scenario that needs a tagged or access
 * port picks the mode and its VLANs here. The daemon records the approval in
 * its policy file, so it is asked once per interface, not once per start.
 * Approving changes the host, so the dialog asks for the password again.
 */
export function ApproveInterfaceDialog({
  open,
  interfaceName,
  approving,
  error,
  onApprove,
  onCancel,
}: ApproveInterfaceDialogProps) {
  const { t } = useTranslation('pages');
  const dialogLabels = useDialogLabels();
  const [mode, setMode] = useState<AttachmentMode>('direct');
  const [vlanText, setVlanText] = useState('200');
  const [password, setPassword] = useState('');
  const vlans = mode === 'direct' ? [] : parseVlans(vlanText);
  const vlanInvalid = vlans === null || (mode === 'access' && vlans.length !== 1);

  const confirmDisabled = password === '' || (vlanInvalid && mode !== 'direct');
  // The password never outlives the attempt it confirms: it is cleared on
  // every submit and on cancel, so a dialog reopened in an unattended browser
  // asks for it again.
  const confirm = () => {
    if (confirmDisabled || approving) return;
    const entered = password;
    setPassword('');
    if (mode === 'direct') {
      onApprove({ interface: interfaceName, mode }, entered);
      return;
    }
    if (vlans === null) return;
    onApprove(
      mode === 'access'
        ? { interface: interfaceName, mode, accessVlan: vlans[0] }
        : { interface: interfaceName, mode, allowedVlans: vlans },
      entered,
    );
  };
  const cancel = () => {
    setPassword('');
    onCancel();
  };

  return (
    <Modal
      open={open}
      onClose={cancel}
      title={t('runtime.approveInterface.title')}
      closeLabel={dialogLabels.closeLabel}
      busy={approving}
      closeOnBackdrop={false}
      data-testid="approve-interface-dialog"
      footer={
        <>
          <Button onClick={cancel} disabled={approving} data-autofocus="">
            {dialogLabels.cancelLabel}
          </Button>
          <Button
            variant="primary"
            onClick={confirm}
            loading={approving}
            disabled={confirmDisabled}
            data-testid="approve-interface-confirm"
          >
            {t('runtime.approveInterface.confirm')}
          </Button>
        </>
      }
    >
      <div className="stack">
        <p>{t('runtime.approveInterface.question', { interface: interfaceName })}</p>
        <label className="grid gap-compact text-xs text-text-muted">
          {t('runtime.approveInterface.modeLabel')}
          <select
            data-testid="approve-interface-mode"
            value={mode}
            onChange={(event) => setMode(event.target.value as AttachmentMode)}
            className={inputClass}
          >
            <option value="direct">{t('newSimWizard.preflight.directMode')}</option>
            <option value="access">{t('newSimWizard.preflight.accessMode')}</option>
            <option value="trunk">{t('newSimWizard.preflight.trunkMode')}</option>
          </select>
        </label>
        {mode !== 'direct' && (
          <label className="grid gap-compact text-xs text-text-muted">
            {mode === 'access'
              ? t('runtime.approveInterface.accessVlanLabel')
              : t('runtime.approveInterface.trunkVlansLabel')}
            <input
              data-testid="approve-interface-vlans"
              value={vlanText}
              onChange={(event) => setVlanText(event.target.value)}
              aria-invalid={vlanInvalid}
              className={inputClass}
            />
            {vlanInvalid && (
              <span className="text-status-error-strong">
                {mode === 'access'
                  ? t('runtime.approveInterface.accessVlanInvalid')
                  : t('runtime.approveInterface.trunkVlansInvalid')}
              </span>
            )}
          </label>
        )}
        <StepUpPasswordField
          value={password}
          onChange={setPassword}
          disabled={approving}
          onSubmit={confirm}
        />
        <ActionFailure error={error} data-testid="approve-interface-error" />
      </div>
    </Modal>
  );
}
