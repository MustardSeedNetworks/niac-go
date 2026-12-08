import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { pinSessionClient } from '../../api/client';
import type { AttachmentPort, CompiledAttachment, ObservedClient } from '../../api/types';
import { selectClassName } from '../../components/device-editor/types';
import { useActionFailure } from '../../hooks/useActionFailure';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { SmallText } from '../../ui/Typography';

interface AttachedClientMoveProps {
  sessionId: string;
  pool: CompiledAttachment;
  clients: readonly ObservedClient[];
  /** Offer only the clients on this device; every client still holds its port. */
  device?: string;
  onMoved: () => void;
}

const portKey = (device: string, iface: string) => `${device}|${iface}`;

/**
 * The ports a client can move to: every pool port nobody else holds. Another
 * observed client's port and another MAC's pin are both taken; the client's
 * own port is left out because moving there changes nothing.
 */
const freePorts = (
  pool: CompiledAttachment,
  clients: readonly ObservedClient[],
  mac: string,
): AttachmentPort[] => {
  const taken = new Set<string>();
  for (const client of clients) {
    if (client.device && client.interface) taken.add(portKey(client.device, client.interface));
  }
  for (const pin of pool.pins ?? []) {
    if (pin.mac !== mac) taken.add(portKey(pin.device, pin.interface));
  }
  return (pool.ports ?? []).filter((port) => !taken.has(portKey(port.device, port.interface)));
};

/** Pins one attached client to another port of the session's pool. */
export function AttachedClientMove({
  sessionId,
  pool,
  clients,
  device,
  onMoved,
}: AttachedClientMoveProps) {
  const { t } = useTranslation('pages');
  const movable = device ? clients.filter((client) => client.device === device) : clients;
  const [mac, setMac] = useState(movable[0]?.mac ?? '');
  const [port, setPort] = useState('');
  const [moving, setMoving] = useState(false);
  const [moved, setMoved] = useState<string | null>(null);
  // Why the daemon refused the move; kept until another client or port is chosen.
  const failure = useActionFailure([mac, port]);

  // The selected client can expire out of the list between polls.
  const selectedMac = movable.some((client) => client.mac === mac) ? mac : (movable[0]?.mac ?? '');
  const ports = freePorts(pool, clients, selectedMac);
  const target = ports.find((candidate) => portKey(candidate.device, candidate.interface) === port);

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (!target) return;
    setMoving(true);
    setMoved(null);
    failure.clear();
    try {
      await pinSessionClient(sessionId, {
        mac: selectedMac,
        device: target.device,
        interface: target.interface,
      });
      setMoved(
        t('runtime.clients.move.moved', {
          mac: selectedMac,
          device: target.device,
          port: target.interface,
        }),
      );
      setPort('');
      onMoved();
    } catch (caught) {
      failure.fail(caught);
    } finally {
      setMoving(false);
    }
  };

  return (
    <form className="stack-sm" onSubmit={handleSubmit} data-testid="attached-client-move">
      <SmallText>{t('runtime.clients.move.help')}</SmallText>
      <div className="flex flex-wrap items-end gap-default">
        <div className="min-w-[12rem]">
          <label htmlFor="attached-client-move-mac" className="block text-xs text-text-muted">
            {t('runtime.clients.move.client')}
          </label>
          <select
            id="attached-client-move-mac"
            data-testid="attached-client-move-mac"
            className={`${selectClassName} font-mono`}
            value={selectedMac}
            onChange={(event) => {
              setMac(event.target.value);
              setPort('');
            }}
          >
            {movable.map((client) => (
              <option key={client.mac} value={client.mac}>
                {client.mac}
              </option>
            ))}
          </select>
        </div>
        <div className="min-w-[16rem]">
          <label htmlFor="attached-client-move-port" className="block text-xs text-text-muted">
            {t('runtime.clients.move.port')}
          </label>
          <select
            id="attached-client-move-port"
            data-testid="attached-client-move-port"
            className={selectClassName}
            value={target ? port : ''}
            onChange={(event) => setPort(event.target.value)}
            disabled={ports.length === 0}
          >
            <option value="">
              {ports.length === 0
                ? t('runtime.clients.move.noFreePort')
                : t('runtime.clients.move.choosePort')}
            </option>
            {ports.map((candidate) => (
              <option
                key={portKey(candidate.device, candidate.interface)}
                value={portKey(candidate.device, candidate.interface)}
              >
                {candidate.device} {candidate.interface}
              </option>
            ))}
          </select>
        </div>
        <ActionButton
          variant="primary"
          action="start"
          size="sm"
          type="submit"
          disabled={!target || moving}
          loading={moving}
          data-testid="attached-client-move-submit"
        >
          {t('runtime.clients.move.submit')}
        </ActionButton>
      </div>
      {moved && (
        <SmallText className="text-status-success" role="status">
          {moved}
        </SmallText>
      )}
      <ActionFailure error={failure.error} data-testid="attached-client-move-error" />
    </form>
  );
}
