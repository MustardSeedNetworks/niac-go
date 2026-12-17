import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { type ReactElement, useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type ActionErrorWire, toActionError } from '../api/actionError';
import {
  approveAttachment,
  changeAttachment,
  fetchAttachmentPolicies,
  fetchInterfaces,
  removeAttachment,
} from '../api/client';
import type {
  ApprovedAttachment,
  AttachmentApprovalResponse,
  AttachmentPolicy,
} from '../api/fabric-types';
import { stepUpRefusal } from '../api/stepUp';
import { useScope } from '../contexts/ScopeContext';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { StepUpPasswordField } from '../ui/StepUpPasswordField';
import { bindingLabel } from './simulation/InterfacePicker';
import { ApproveInterfaceDialog } from './wizard/ApproveInterfaceDialog';

/** The policy-file entry the CLI and the daemon's messages use: en10=access:200. */
const entryOf = (policy: AttachmentPolicy) => `${policy.interface}=${bindingLabel(policy)}`;

/** What one dialog is open for; null when none is. */
type Editing =
  | { kind: 'approve'; interfaces: string[] }
  | { kind: 'change'; policy: ApprovedAttachment }
  | { kind: 'remove'; policy: ApprovedAttachment }
  | null;

/**
 * Settings > Interfaces (D-NIAC-79, owner §28/§29): every approved host
 * interface, and for an administrator the actions that change them: approve
 * one, change one to another mode, remove one. Each asks for the password
 * again (ADR 0010) and applies at once, so nobody needs a terminal or a
 * restart. An approval from the daemon's --attachment-policy flags is shown
 * without actions, since only its command line changes it.
 */
export function AttachmentPoliciesSettings(): ReactElement {
  const { t } = useTranslation('settings');
  const { isAdmin } = useScope();
  const [policies, setPolicies] = useState<ApprovedAttachment[] | null>(null);
  const [loadError, setLoadError] = useState<ActionErrorWire | null>(null);
  const [editing, setEditing] = useState<Editing>(null);
  const [dialogKey, setDialogKey] = useState(0);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<ActionErrorWire | null>(null);
  const [password, setPassword] = useState('');

  const load = useCallback(() => {
    setLoadError(null);
    fetchAttachmentPolicies()
      .then((response) => setPolicies(response.policies ?? []))
      .catch((err: unknown) => setLoadError(toActionError(err)));
  }, []);
  useEffect(load, [load]);

  const open = (next: Exclude<Editing, null>) => {
    setActionError(null);
    setPassword('');
    setDialogKey((key) => key + 1);
    setEditing(next);
  };
  const close = () => {
    setPassword('');
    setEditing(null);
  };

  const openApprove = async () => {
    try {
      const { interfaces } = await fetchInterfaces();
      open({
        kind: 'approve',
        interfaces: interfaces.filter((iface) => iface.present).map((iface) => iface.name),
      });
    } catch (err) {
      setLoadError(toActionError(err));
    }
  };

  // Every action answers with the approved set as it now stands.
  const run = async (action: () => Promise<AttachmentApprovalResponse>) => {
    setBusy(true);
    setActionError(null);
    try {
      const response = await action();
      setPolicies(response.policies ?? []);
      setEditing(null);
    } catch (err) {
      setActionError(toActionError(err));
    } finally {
      setBusy(false);
    }
  };

  const describe = (policy: AttachmentPolicy): string => {
    switch (policy.mode) {
      case 'access':
        return t('interfaces.modeAccess', { vlan: policy.accessVlan });
      case 'trunk':
        return t('interfaces.modeTrunk', { vlans: (policy.allowedVlans ?? []).join(', ') });
      case 'direct':
        return t('interfaces.modeDirect');
    }
  };

  return (
    <div className="stack" data-testid="attachment-policies">
      <div>
        <h3 className="text-sm font-semibold text-text-primary">{t('interfaces.title')}</h3>
        <p className="text-xs text-text-muted mt-0.5">{t('interfaces.description')}</p>
      </div>
      <ActionFailure error={loadError} onRetry={load} data-testid="attachment-policies-error" />
      {policies?.length === 0 && (
        <p className="text-sm text-text-muted" data-testid="attachment-policies-empty">
          {t('interfaces.empty')}
        </p>
      )}
      {policies && policies.length > 0 && (
        <ul className="stack-sm" aria-label={t('interfaces.title')}>
          {policies.map((policy) => (
            <li
              key={entryOf(policy)}
              className="flex-between gap-comfortable py-row px-3 bg-surface-hover rounded-lg"
              data-testid={`attachment-policy-${entryOf(policy)}`}
            >
              <div className="min-w-0">
                <div className="text-sm text-text-primary font-mono">{policy.interface}</div>
                <div className="text-xs text-text-muted">{describe(policy)}</div>
                {policy.fromFlag && (
                  <div className="text-xs text-text-muted" title={t('interfaces.fromFlagHint')}>
                    {t('interfaces.fromFlag')}
                  </div>
                )}
              </div>
              {isAdmin && !policy.fromFlag && (
                <div className="flex gap-compact flex-shrink-0">
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => open({ kind: 'change', policy })}
                    data-testid={`attachment-policy-change-${entryOf(policy)}`}
                  >
                    {t('interfaces.change')}
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => open({ kind: 'remove', policy })}
                    data-testid={`attachment-policy-remove-${entryOf(policy)}`}
                  >
                    {t('interfaces.remove')}
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      {isAdmin ? (
        <div>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => void openApprove()}
            disabled={policies === null}
            data-testid="attachment-policy-approve"
          >
            {t('interfaces.approve')}
          </Button>
        </div>
      ) : (
        <p className="text-xs text-text-muted" data-testid="attachment-policies-admin-only">
          {t('interfaces.adminOnly')}
        </p>
      )}

      {editing?.kind === 'approve' && (
        <ApproveInterfaceDialog
          key={dialogKey}
          open
          purpose="approve"
          interfaceName={editing.interfaces[0] ?? ''}
          interfaceOptions={editing.interfaces}
          initialMode="direct"
          initialVlan={200}
          currentApprovals={[]}
          approving={busy}
          error={actionError}
          onApprove={(policy, entered) =>
            void run(() =>
              approveAttachment(
                // An interface already approved another way: the operator
                // chose this, so it replaces what it contradicts.
                policies?.some((held) => held.interface === policy.interface)
                  ? { ...policy, replace: true }
                  : policy,
                entered,
              ),
            )
          }
          onCancel={close}
        />
      )}
      {editing?.kind === 'change' && (
        <ApproveInterfaceDialog
          key={dialogKey}
          open
          purpose="change"
          interfaceName={editing.policy.interface}
          initialMode={editing.policy.mode}
          initialVlan={editing.policy.accessVlan ?? editing.policy.allowedVlans?.[0] ?? 200}
          currentApprovals={[entryOf(editing.policy)]}
          approving={busy}
          error={actionError}
          onApprove={(to, entered) =>
            void run(() => changeAttachment({ from: editing.policy, to }, entered))
          }
          onCancel={close}
        />
      )}
      {editing?.kind === 'remove' && (
        <RemoveApprovalDialog
          policy={editing.policy}
          entry={entryOf(editing.policy)}
          password={password}
          onPasswordChange={setPassword}
          busy={busy}
          error={actionError}
          onConfirm={() => {
            if (password === '' || busy) return;
            const entered = password;
            setPassword('');
            void run(() => removeAttachment(editing.policy, entered));
          }}
          onCancel={close}
        />
      )}
    </div>
  );
}

interface RemoveApprovalDialogProps {
  policy: AttachmentPolicy;
  entry: string;
  password: string;
  onPasswordChange: (value: string) => void;
  busy: boolean;
  error: ActionErrorWire | null;
  onConfirm: () => void;
  onCancel: () => void;
}

function RemoveApprovalDialog({
  policy,
  entry,
  password,
  onPasswordChange,
  busy,
  error,
  onConfirm,
  onCancel,
}: RemoveApprovalDialogProps): ReactElement {
  const { t } = useTranslation('settings');
  const dialogLabels = useDialogLabels();
  return (
    <Modal
      open
      onClose={onCancel}
      title={t('interfaces.removeTitle')}
      closeLabel={dialogLabels.closeLabel}
      busy={busy}
      closeOnBackdrop={false}
      data-testid="remove-approval-dialog"
      footer={
        <>
          <Button onClick={onCancel} disabled={busy} data-autofocus="">
            {dialogLabels.cancelLabel}
          </Button>
          <Button
            variant="destructive"
            onClick={onConfirm}
            loading={busy}
            disabled={password === ''}
            data-testid="remove-approval-confirm"
          >
            {t('interfaces.removeConfirm')}
          </Button>
        </>
      }
    >
      <div className="stack">
        <p>{t('interfaces.removeQuestion', { interface: policy.interface, policy: entry })}</p>
        <StepUpPasswordField
          error={stepUpRefusal(error)}
          value={password}
          onChange={onPasswordChange}
          disabled={busy}
          onSubmit={onConfirm}
        />
        <ActionFailure
          error={stepUpRefusal(error) === undefined ? error : null}
          data-testid="remove-approval-error"
        />
      </div>
    </Modal>
  );
}
