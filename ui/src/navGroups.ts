import type { AppNavGroup } from '@mustardseednetworks/ui-shared/AppNav';
import { productIcons } from '@mustardseednetworks/ui-shared/productIcons';
import {
  Database,
  FileBox,
  FileScan,
  GitCompare,
  Layers,
  PlugZap,
  ScanSearch,
  ShieldCheck,
  Terminal,
  Wand2,
  Wrench,
  Zap,
} from 'lucide-react';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * useNavGroups returns the left sidebar's grouped route list, with
 * group labels and item labels resolved from the active locale.
 *
 * Ordered by what an operator reaches for, so the whole list fits a laptop
 * screen without scrolling (owner 2026-12-10, who could not find Topology
 * below the fold):
 *
 *   1. Run     — start, watch and stop a scenario.
 *   2. Inspect — what is on the wire, and faults to put on it.
 *   3. Build and library — authoring and the content library, folded away
 *      until opened (or until one of its pages is the current one).
 *
 * Sidebar labels are deliberately shorter than the corresponding page
 * header titles in pageRegistry; both source from the same pages.*
 * namespace so translators only see one canonical label per route.
 */
export function useNavGroups(): AppNavGroup[] {
  const { t } = useTranslation('pages');
  return useMemo(
    () => [
      {
        id: 'run',
        label: t('groups.run'),
        items: [
          { path: '/', label: t('dashboard.label'), icon: productIcons.dashboard },
          { path: '/runtime', label: t('runtime.label'), icon: PlugZap },
          { path: '/topology', label: t('topology.label'), icon: productIcons.topology },
          { path: '/devices', label: t('devices.label'), icon: productIcons.devices },
          { path: '/alerts', label: t('alerts.label'), icon: productIcons.alerts },
        ],
      },
      {
        id: 'inspect',
        label: t('groups.inspect'),
        items: [
          { path: '/packets', label: t('packets.label'), icon: ScanSearch },
          { path: '/debug', label: t('debug.label'), icon: Terminal },
          { path: '/segments', label: t('segments.label'), icon: Layers },
          { path: '/traffic', label: t('traffic.label'), icon: Zap },
        ],
      },
      {
        id: 'build',
        label: t('groups.build'),
        collapsible: true,
        items: [
          { path: '/new-simulation', label: t('newSimWizard.label'), icon: Wand2 },
          { path: '/device-config', label: t('deviceLibrary.label'), icon: Wrench },
          { path: '/library/walks', label: t('libraryWalks.label'), icon: Database },
          {
            path: '/library/pcaps',
            label: t('libraryPcaps.label', { format: 'PCAP' }),
            icon: FileBox,
          },
          { path: '/config-diff', label: t('configDiff.label'), icon: GitCompare },
          {
            path: '/walk-validator',
            label: t('walkValidator.label', { protocol: 'SNMP' }),
            icon: ShieldCheck,
          },
          { path: '/walk-analyzer', label: t('walkAnalyzer.label'), icon: FileScan },
        ],
      },
    ],
    [t],
  );
}
