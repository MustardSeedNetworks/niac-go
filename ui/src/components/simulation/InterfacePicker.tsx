import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { Network } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { AttachmentPolicy } from '../../api/fabric-types';
import type { NetworkInterface } from '../../api/types';
import { iconSizes } from '../../constants/sizes';
import { SmallText } from '../../ui/Typography';

interface InterfacePickerProps {
  interfaces: NetworkInterface[];
  loading: boolean;
  value: string;
  onChange: (event: React.ChangeEvent<HTMLSelectElement>) => void;
  /** The caller may approve an interface no policy names (admin scope). */
  canApprove: boolean;
}

/** A policy's binding in the policy-file syntax: direct, access:200, trunk:200,201. */
export function bindingLabel(policy: AttachmentPolicy): string {
  switch (policy.mode) {
    case 'access':
      return `access:${policy.accessVlan ?? ''}`;
    case 'trunk':
      return `trunk:${(policy.allowedVlans ?? []).join(',')}`;
    case 'direct':
      return 'direct';
  }
}

/**
 * The interface choice for a start, saying for each interface whether the
 * attachment policy approves it and whether it can carry traffic now, and for
 * the chosen one what to do about it. The daemon lists approved interfaces
 * first, then every other interface on the host. Nothing is disabled: an
 * administrator approves an unapproved interface when starting on it, and
 * anyone else is told it needs an administrator's approval.
 */
export function InterfacePicker({
  interfaces,
  loading,
  value,
  onChange,
  canApprove,
}: InterfacePickerProps) {
  const { t } = useTranslation('pages');
  const status = (iface: NetworkInterface): string => {
    const approved = iface.approved.map(bindingLabel).join(', ');
    if (!iface.present) return t('runtime.interfaceStatus.missing', { approved });
    if (!iface.up) return t('runtime.interfaceStatus.down');
    if (!iface.link) return t('runtime.interfaceStatus.noLink');
    if (iface.approved.length > 0) return t('runtime.interfaceStatus.approved', { approved });
    return canApprove
      ? t('runtime.interfaceStatus.notApproved')
      : t('runtime.interfaceStatus.needsAdminApproval');
  };
  const selected = interfaces.find((iface) => iface.name === value);
  const hint = selected ? selectedHint(selected) : null;

  function selectedHint(iface: NetworkInterface): string | null {
    if (!iface.present) return t('runtime.interfaceHint.missing', { name: iface.name });
    if (!iface.up || !iface.link) return t('runtime.interfaceHint.down', { name: iface.name });
    if (iface.approved.length === 0)
      return canApprove
        ? t('runtime.interfaceHint.notApproved', { name: iface.name })
        : t('runtime.interfaceHint.needsAdminApproval', { name: iface.name });
    return null;
  }

  return (
    <div className="min-w-[14rem]">
      <label htmlFor="rc-interface" className="block text-xs text-text-muted">
        {t('runtime.interfaceLabel')}
      </label>
      <div className="relative">
        <Network
          className={`absolute left-3 top-1/2 -translate-y-1/2 ${iconSizes.md} text-text-muted`}
        />
        <Tooltip text={t('runtime.interfaceTitle')}>
          <select
            id="rc-interface"
            data-testid="runtime-interface"
            value={value}
            onChange={onChange}
            disabled={loading || interfaces.length === 0}
            className="w-full rounded border border-surface-border bg-bg-elevated py-row pl-10 pr-3 text-sm text-text-primary focus:border-brand-accent focus:outline-none disabled:cursor-not-allowed disabled:opacity-50"
          >
            {loading && <option value="">{t('runtime.interfaceLoadingOption')}</option>}
            {!loading && interfaces.length === 0 && (
              <option value="">{t('runtime.noUsableInterfaces')}</option>
            )}
            {!loading && interfaces.length > 0 && (
              <option value="">{t('runtime.interfaceSelectPrompt')}</option>
            )}
            {interfaces.map((iface) => {
              // An IPv4 address is the one an operator recognises; a bare
              // link-local IPv6 address names nothing they can act on.
              const ipv4 = iface.addresses.find((address) => !address.includes(':'));
              return (
                <option key={iface.name} value={iface.name} data-testid={`interface-${iface.name}`}>
                  {iface.name}
                  {iface.kind === 'wireless' ? ` · ${t('runtime.interfaceWireless')}` : ''}
                  {ipv4 ? ` (${ipv4})` : ''} — {status(iface)}
                </option>
              );
            })}
          </select>
        </Tooltip>
      </div>
      {hint && (
        <SmallText
          className="mt-tight block text-status-warning-strong"
          data-testid="runtime-interface-hint"
        >
          {hint}
        </SmallText>
      )}
    </div>
  );
}
