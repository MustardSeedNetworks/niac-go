import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ActionErrorWire } from '../../api/actionError';
import type { AttachmentMode, AttachmentPolicy } from '../../api/fabric-types';
import { stepUpRefusal } from '../../api/stepUp';
import { ActionFailure } from '../../ui/ActionFailure';
import { useDialogLabels } from '../../ui/dialogLabels';
import { StepUpPasswordField } from '../../ui/StepUpPasswordField';

/**
 * What the dialog is for: approving at start on the Simulation page (the
 * default), approving an interface from Settings, or changing one approval in
 * Settings, where currentApprovals is the approval being changed.
 */
export type ApprovalPurpose = 'start' | 'approve' | 'change';

interface ApproveInterfaceDialogProps {
  open: boolean;
  interfaceName: string;
  /** Interfaces to choose from; without it the interface is fixed. */
  interfaceOptions?: readonly string[];
  purpose?: ApprovalPurpose;
  /** The binding picked on the page, which the dialog starts on. */
  initialMode: AttachmentMode;
  initialVlan: number;
  /** The interface's approvals now (en10=direct); empty for a first approval. */
  currentApprovals: readonly string[];
  approving: boolean;
  /** Why the last approval was refused; shown inside the dialog. */
  error: ActionErrorWire | null;
  /** The approval and the administrator's password that confirms it (ADR 0010). */
  onApprove: (policy: AttachmentPolicy, password: string) => void;
  onCancel: () => void;
}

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
 * The administrator's approval of a binding no attachment policy approves yet:
 * a new interface, or another mode or VLAN on one already approved, which
 * replaces what it contradicts. It starts on the binding picked on the page. The daemon records the approval in
 * its policy file, so it is asked once per interface, not once per start.
 * Approving changes the host, so the dialog asks for the password again.
 */
export function ApproveInterfaceDialog({
  open,
  interfaceName,
  interfaceOptions,
  purpose = 'start',
  initialMode,
  initialVlan,
  currentApprovals,
  approving,
  error,
  onApprove,
  onCancel,
}: ApproveInterfaceDialogProps) {
  const { t } = useTranslation('pages');
  const dialogLabels = useDialogLabels();
  const [iface, setIface] = useState(interfaceName);
  const [mode, setMode] = useState<AttachmentMode>(initialMode);
  const [vlanText, setVlanText] = useState(String(initialVlan));
  const [password, setPassword] = useState('');
  const vlans = mode === 'direct' ? [] : parseVlans(vlanText);
  const vlanInvalid = vlans === null || (mode === 'access' && vlans.length !== 1);

  const confirmDisabled = password === '' || iface === '' || (vlanInvalid && mode !== 'direct');
  // The password never outlives the attempt it confirms: it is cleared on
  // every submit and on cancel, so a dialog reopened in an unattended browser
  // asks for it again.
  const confirm = () => {
    if (confirmDisabled || approving) return;
    const entered = password;
    setPassword('');
    if (mode === 'direct') {
      onApprove({ interface: iface, mode }, entered);
      return;
    }
    if (vlans === null) return;
    onApprove(
      mode === 'access'
        ? { interface: iface, mode, accessVlan: vlans[0] }
        : { interface: iface, mode, allowedVlans: vlans },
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
      title={
        purpose === 'change'
          ? t('runtime.approveInterface.titleChange', { interface: iface })
          : t('runtime.approveInterface.title')
      }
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
            {purpose === 'start' && t('runtime.approveInterface.confirm')}
            {purpose === 'approve' && t('runtime.approveInterface.confirmApprove')}
            {purpose === 'change' && t('runtime.approveInterface.confirmChange')}
          </Button>
        </>
      }
    >
      <div className="stack">
        {interfaceOptions && (
          <FormField label={t('runtime.approveInterface.interfaceLabel')}>
            {(control) => (
              <Select
                {...control}
                data-testid="approve-interface-name"
                value={iface}
                onChange={(event) => setIface(event.target.value)}
              >
                {interfaceOptions.map((name) => (
                  <option key={name} value={name}>
                    {name}
                  </option>
                ))}
              </Select>
            )}
          </FormField>
        )}
        {purpose === 'change' ? (
          <p data-testid="approve-interface-replaces">
            {t('runtime.approveInterface.changes', {
              interface: iface,
              current: currentApprovals.join(', '),
            })}
          </p>
        ) : (
          <>
            <p>{t('runtime.approveInterface.question', { interface: iface })}</p>
            {currentApprovals.length > 0 && (
              <p className="text-status-warning-strong" data-testid="approve-interface-replaces">
                {t('runtime.approveInterface.replaces', {
                  interface: iface,
                  current: currentApprovals.join(', '),
                })}
              </p>
            )}
          </>
        )}
        <FormField label={t('runtime.approveInterface.modeLabel')}>
          {(control) => (
            <Select
              {...control}
              data-testid="approve-interface-mode"
              value={mode}
              onChange={(event) => setMode(event.target.value as AttachmentMode)}
            >
              <option value="direct">{t('newSimWizard.preflight.directMode')}</option>
              <option value="access">{t('newSimWizard.preflight.accessMode')}</option>
              <option value="trunk">{t('newSimWizard.preflight.trunkMode')}</option>
            </Select>
          )}
        </FormField>
        {mode !== 'direct' && (
          <FormField
            label={
              mode === 'access'
                ? t('runtime.approveInterface.accessVlanLabel')
                : t('runtime.approveInterface.trunkVlansLabel')
            }
            error={
              vlanInvalid
                ? mode === 'access'
                  ? t('runtime.approveInterface.accessVlanInvalid')
                  : t('runtime.approveInterface.trunkVlansInvalid')
                : undefined
            }
          >
            {(control) => (
              <Input
                {...control}
                data-testid="approve-interface-vlans"
                value={vlanText}
                onChange={(event) => setVlanText(event.target.value)}
              />
            )}
          </FormField>
        )}
        <StepUpPasswordField
          error={stepUpRefusal(error)}
          value={password}
          onChange={setPassword}
          disabled={approving}
          onSubmit={confirm}
        />
        <ActionFailure
          error={stepUpRefusal(error) === undefined ? error : null}
          data-testid="approve-interface-error"
        />
      </div>
    </Modal>
  );
}
