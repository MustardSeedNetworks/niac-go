import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import { useTranslation } from 'react-i18next';
import { fetchSessionClients } from '../../api/client';
import type { ObservedClient, SimulationStatus } from '../../api/types';
import { TableSection } from '../../components/TableSection';
import { POLL_INTERVALS } from '../../constants/polling';
import { useApiResource } from '../../hooks/useApiResource';
import { useFormatRelativeTime } from '../../utils/format';
import { AttachedClientMove } from './AttachedClientMove';
import { sessionPool } from './sessionPool';

interface AttachedClientsCardProps {
  sessionId: string;
  fabric?: SimulationStatus['fabric'];
}

/**
 * Who is plugged into the running scenario, and where. Each row is a MAC the
 * session saw on the wire, placed on the pool port the runtime assigned it,
 * so two testers on one scenario read as two cables into two ports.
 */
export function AttachedClientsCard({ sessionId, fabric }: AttachedClientsCardProps) {
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const formatRelative = useFormatRelativeTime();
  const {
    data: clients,
    error,
    refetch,
  } = useApiResource(() => fetchSessionClients(sessionId), ['clients', sessionId], {
    intervalMs: POLL_INTERVALS.medium,
  });

  const pool = sessionPool(fabric);
  const notPlaced = t('runtime.clients.notPlaced');
  const labels = useTableLabels<ObservedClient>({
    loading: tCommon('table.loading', { subject: t('runtime.clients.title').toLowerCase() }),
  });
  const columns: DataTableColumn<ObservedClient>[] = [
    {
      key: 'mac',
      header: t('runtime.clients.mac'),
      sortValue: (client) => client.mac,
      cell: (client) => <span className="font-mono text-xs text-text-primary">{client.mac}</span>,
    },
    {
      key: 'ip',
      header: t('runtime.clients.ip'),
      cell: (client) => (
        <span className="font-mono text-xs text-text-muted">
          {client.ip || tCommon('format.dash')}
        </span>
      ),
    },
    {
      key: 'device',
      header: t('runtime.clients.device'),
      sortValue: (client) => client.device ?? '',
      cell: (client) => (
        <span data-testid="attached-client-device">{client.device || notPlaced}</span>
      ),
    },
    {
      key: 'port',
      header: t('runtime.clients.port'),
      cell: (client) => (
        <span data-testid="attached-client-port">{client.interface || notPlaced}</span>
      ),
    },
    {
      key: 'vlan',
      header: t('runtime.fabric.physicalVlan'),
      cell: (client) => (
        <span className="text-text-muted">{client.vlan ?? t('runtime.fabric.untagged')}</span>
      ),
    },
    {
      key: 'lastSeen',
      header: t('runtime.clients.lastSeen'),
      cell: (client) => <span className="text-text-muted">{formatRelative(client.lastSeen)}</span>,
    },
  ];

  return (
    <TableSection
      title={t('runtime.clients.title')}
      description={t('runtime.clients.help')}
      data-testid="attached-clients"
    >
      {error ? (
        <Alert tone="error">{t('runtime.clients.loadError', { error: error.message })}</Alert>
      ) : (
        <>
          <TesterLead clients={clients ?? []} />
          <DataTable
            rows={clients ?? []}
            columns={columns}
            getRowKey={(client) => client.mac}
            caption={t('runtime.clients.title')}
            labels={labels}
            loading={clients === null}
            empty={<EmptyState title={t('runtime.clients.empty')} />}
          />
          {pool && clients && clients.length > 0 && (
            <AttachedClientMove
              sessionId={sessionId}
              pool={pool}
              clients={clients}
              onMoved={refetch}
            />
          )}
        </>
      )}
    </TableSection>
  );
}

/**
 * The line an operator looks for first: where their tester landed. It names
 * the client heard from most recently, and how many others there are.
 */
function TesterLead({ clients }: { clients: ObservedClient[] }) {
  const { t } = useTranslation('pages');
  const latest = clients.reduce<ObservedClient | null>(
    (newest, client) => (newest === null || client.lastSeen > newest.lastSeen ? client : newest),
    null,
  );
  if (!latest) return null;
  const where =
    latest.device && latest.interface
      ? t('runtime.clients.leadPort', {
          mac: latest.mac,
          device: latest.device,
          port: latest.interface,
        })
      : t('runtime.clients.leadNetwork', { mac: latest.mac });
  return (
    <p className="font-semibold text-text-primary" data-testid="attached-clients-lead">
      {where}
      {clients.length > 1 && ` ${t('runtime.clients.leadOthers', { count: clients.length - 1 })}`}
    </p>
  );
}
