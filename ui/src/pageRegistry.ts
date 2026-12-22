import { lazyPage } from '@mustardseednetworks/ui-shared/lazyPage';
import type { LucideIcon } from 'lucide-react';
import {
  Activity,
  BellRing,
  Database,
  FileBox,
  FileScan,
  GitCompare,
  Layers,
  Network,
  PlugZap,
  ScanSearch,
  Server,
  ShieldCheck,
  Terminal,
  Wand2,
  Wrench,
  Zap,
} from 'lucide-react';
import { type ComponentType, useMemo } from 'react';
import { useTranslation } from 'react-i18next';

// Lazy loaded pages.
// Kept here next to the registry so the route list, the lazy-import,
// and the per-page metadata stay in one place — adding a new page
// means editing exactly one file.
const DashboardPage = lazyPage(() => import('./pages/DashboardPage').then((m) => m.DashboardPage));
const RuntimeControlPage = lazyPage(() =>
  import('./pages/RuntimeControlPage').then((m) => m.RuntimeControlPage),
);
const NewSimulationWizardPage = lazyPage(() =>
  import('./pages/NewSimulationWizardPage').then((m) => m.NewSimulationWizardPage),
);
const DevicesPage = lazyPage(() => import('./pages/DevicesPage').then((m) => m.DevicesPage));
const SegmentsPage = lazyPage(() => import('./pages/SegmentsPage').then((m) => m.SegmentsPage));
const TopologyPage = lazyPage(() => import('./pages/TopologyPage').then((m) => m.TopologyPage));
const ConfigDiffPage = lazyPage(() =>
  import('./pages/ConfigDiffPage').then((m) => m.ConfigDiffPage),
);
const DeviceEditorPage = lazyPage(() =>
  import('./pages/DeviceEditorPage').then((m) => m.DeviceEditorPage),
);
const DeviceListPage = lazyPage(() =>
  import('./pages/DeviceListPage').then((m) => m.DeviceListPage),
);
const AlertsPage = lazyPage(() => import('./pages/AlertsPage').then((m) => m.AlertsPage));
const DebugConsolePage = lazyPage(() =>
  import('./pages/DebugConsolePage').then((m) => m.DebugConsolePage),
);
const PacketInspectorPage = lazyPage(() =>
  import('./pages/PacketInspectorPage').then((m) => m.PacketInspectorPage),
);
const TrafficInjectionPage = lazyPage(() =>
  import('./pages/TrafficInjectionPage').then((m) => m.TrafficInjectionPage),
);
const WalkValidatorPage = lazyPage(() =>
  import('./pages/WalkValidatorPage').then((m) => m.WalkValidatorPage),
);
const WalkAnalyzerPage = lazyPage(() =>
  import('./pages/WalkAnalyzerPage').then((m) => m.WalkAnalyzerPage),
);
const LibraryWalksPage = lazyPage(() =>
  import('./pages/LibraryFilesPage').then((m) => m.LibraryWalksPage),
);
const LibraryPcapsPage = lazyPage(() =>
  import('./pages/LibraryFilesPage').then((m) => m.LibraryPcapsPage),
);

/**
 * PageConfig is one entry in the application's route table, resolved
 * at render time via usePages() — `label/title/description` are
 * translations of the corresponding pages.{i18nKey}.* keys.
 */
export type PageConfig = {
  path: string;
  label: string;
  /** Kicker above the title naming the product domain. Every page has one. */
  eyebrow: string;
  title: string;
  description: string;
  icon: LucideIcon;
  component: ComponentType;
  badge?: string;
};

/**
 * PageI18nKey is the closed set of pages.* namespaces that carry a
 * matching {label,title,description} triple. Kept strict so adding a
 * new route forces a corresponding locale entry.
 */
type PageI18nKey =
  | 'dashboard'
  | 'runtime'
  | 'newSimWizard'
  | 'devices'
  | 'segments'
  | 'deviceLibrary'
  | 'topology'
  | 'alerts'
  | 'traffic'
  | 'debug'
  | 'packets'
  | 'configDiff'
  | 'walkValidator'
  | 'walkAnalyzer'
  | 'libraryWalks'
  | 'libraryPcaps';

/**
 * PageInterpolation names the variables page strings use. A closed shape,
 * not Record<string, string>: i18next's strict interpolation types reject an
 * index signature, and a misspelled variable fails to compile.
 */
type PageInterpolation = Partial<Record<'format' | 'protocol' | 'protocols', string>>;

/**
 * PageDef is the static, language-agnostic definition stored in
 * pageRegistry. The matching translation lives at pages.{i18nKey}.{label,
 * title,description} in internal/i18n/locales/{en,es}/pages.json.
 */
type PageDef = {
  path: string;
  i18nKey: PageI18nKey;
  interpolation?: PageInterpolation;
  icon: LucideIcon;
  component: ComponentType;
  badge?: string;
};

/**
 * DeviceEditorPageRef is exported so dynamic routes in App.tsx
 * (/device-config/new and /device-config/:hostname) can reuse the
 * lazy import without re-declaring it.
 */
export const DeviceEditorPageRef = DeviceEditorPage;

/**
 * staticPages holds the route table — paths, components, icons.
 * Labels/titles/descriptions are resolved at render time by usePages()
 * via the pages.{i18nKey}.* locale keys; each page's help prose lives in
 * data/page-help.ts, keyed by the same path.
 */
const staticPages: PageDef[] = [
  {
    path: '/',
    i18nKey: 'dashboard',
    icon: Activity,
    component: DashboardPage,
  },
  {
    path: '/runtime',
    i18nKey: 'runtime',
    icon: PlugZap,
    component: RuntimeControlPage,
  },
  {
    path: '/new-simulation',
    i18nKey: 'newSimWizard',
    icon: Wand2,
    component: NewSimulationWizardPage,
  },
  {
    path: '/devices',
    i18nKey: 'devices',
    icon: Server,
    component: DevicesPage,
  },
  {
    path: '/segments',
    i18nKey: 'segments',
    icon: Layers,
    component: SegmentsPage,
  },
  {
    path: '/device-config',
    i18nKey: 'deviceLibrary',
    icon: Wrench,
    component: DeviceListPage,
  },
  {
    path: '/topology',
    i18nKey: 'topology',
    interpolation: { protocols: 'CDP/LLDP/EDP/FDP' },
    icon: Network,
    component: TopologyPage,
  },
  {
    path: '/alerts',
    i18nKey: 'alerts',
    icon: BellRing,
    component: AlertsPage,
  },
  {
    path: '/traffic',
    i18nKey: 'traffic',
    interpolation: { format: 'PCAP' },
    icon: Zap,
    component: TrafficInjectionPage,
  },
  {
    path: '/debug',
    i18nKey: 'debug',
    icon: Terminal,
    component: DebugConsolePage,
  },
  {
    path: '/packets',
    i18nKey: 'packets',
    interpolation: { format: 'PCAP' },
    icon: ScanSearch,
    component: PacketInspectorPage,
  },
  {
    path: '/config-diff',
    i18nKey: 'configDiff',
    interpolation: { format: 'YAML' },
    icon: GitCompare,
    component: ConfigDiffPage,
  },
  {
    path: '/walk-validator',
    i18nKey: 'walkValidator',
    interpolation: { protocol: 'SNMP' },
    icon: ShieldCheck,
    component: WalkValidatorPage,
  },
  {
    path: '/walk-analyzer',
    i18nKey: 'walkAnalyzer',
    icon: FileScan,
    component: WalkAnalyzerPage,
  },
  {
    path: '/library/walks',
    i18nKey: 'libraryWalks',
    interpolation: { protocol: 'SNMP' },
    icon: Database,
    component: LibraryWalksPage,
  },
  {
    path: '/library/pcaps',
    i18nKey: 'libraryPcaps',
    interpolation: { format: 'PCAP' },
    icon: FileBox,
    component: LibraryPcapsPage,
  },
];

/**
 * usePages returns the full route table with label/title/description
 * resolved against the active locale. Replaces the prior `pages` export
 * so consumers no longer ship hardcoded English in their JSX.
 *
 * The translation keys live at pages.{i18nKey}.{label,title,description}.
 * usePages does not depend on any runtime state, but is a hook so
 * react-i18next's languageChanged event re-renders consumers.
 */
export function usePages(): PageConfig[] {
  const { t } = useTranslation('pages');
  return useMemo(
    () =>
      staticPages.map((p) => {
        const vars = p.interpolation ?? {};
        return {
          path: p.path,
          label: t(`${p.i18nKey}.label`, vars),
          eyebrow: t(`${p.i18nKey}.eyebrow`, vars),
          title: t(`${p.i18nKey}.title`, vars),
          description: t(`${p.i18nKey}.description`, vars),
          icon: p.icon,
          component: p.component,
          badge: p.badge,
        };
      }),
    [t],
  );
}
