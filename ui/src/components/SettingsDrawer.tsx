// Copyright (c) 2025 Mustard Seed Networks. All rights reserved.

/**
 * SettingsDrawer Component
 *
 * Main configuration panel for NIAC.
 *
 * Features:
 * - Appearance settings (theme, language)
 * - Account: the administrator's password, authenticator app and sign-out
 * - Daemon connection (backend address and live connection state)
 * - Interfaces: the approved host interfaces, managed by an administrator
 * - About/version information and updates
 *
 * The frame is the shared RightDrawer and the sections are SettingsTabs.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { RightDrawer } from '@mustardseednetworks/ui-shared/RightDrawer';
import { SegmentedControl } from '@mustardseednetworks/ui-shared/SegmentedControl';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { SettingsTabs } from '@mustardseednetworks/ui-shared/SettingsTabs';
import type { Theme } from '@mustardseednetworks/ui-shared/themeStore';
import type { ConnectionState } from '@mustardseednetworks/ui-shared/useConnectionStatus';
import {
  ChevronRight,
  Info,
  KeyRound,
  Monitor,
  Moon,
  Network,
  Palette,
  Server,
  Sun,
} from 'lucide-react';
import type { ReactElement, ReactNode } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useScope } from '../contexts/ScopeContext';
import { useTheme } from '../hooks/useTheme';
import { languages } from '../i18n';
import { layout } from '../styles/themeLayout';
import { cn } from '../styles/themeUtils';
import { ActionFailure } from '../ui/ActionFailure';
import { ConnectionStatus } from '../ui/ConnectionStatus';
import { AccountSettings } from './AccountSettings';
import { ApiTokenNotice } from './ApiTokenNotice';
import { AttachmentPoliciesSettings } from './AttachmentPoliciesSettings';
import { HealthSettings } from './HealthSettings';
import { LibraryBackupSettings } from './LibraryBackupSettings';
import { RestartNiac } from './RestartNiac';
import { TrustCertificate } from './TrustCertificate';
import { UpdateSettings } from './UpdateSettings';

interface SettingsDrawerProps {
  connectionStatus: ConnectionState;
  /** Why the daemon cannot be reached, when it cannot. */
  connectionError: ActionErrorValue | null;
  onRecheckConnection: () => void;
  isOpen: boolean;
  onClose: () => void;
  version?: string;
}

type SettingsTab = 'appearance' | 'account' | 'daemon' | 'interfaces' | 'about';

interface TabConfig {
  id: SettingsTab;
  icon: ReactNode;
}

// Tab labels resolved per-render via the t() function below; declaring
// the static config without `label` keeps the array immutable and lets
// the i18n hook supply the locale-aware label.
const TABS: TabConfig[] = [
  { id: 'appearance', icon: <Palette className="w-4 h-4" /> },
  { id: 'account', icon: <KeyRound className="w-4 h-4" /> },
  { id: 'daemon', icon: <Server className="w-4 h-4" /> },
  { id: 'interfaces', icon: <Network className="w-4 h-4" /> },
  { id: 'about', icon: <Info className="w-4 h-4" /> },
];

export function SettingsDrawer({
  connectionStatus,
  connectionError,
  onRecheckConnection,
  isOpen,
  onClose,
  version = '0.0.0',
}: SettingsDrawerProps): ReactElement {
  const { t } = useTranslation('settings');
  const { isAdmin, signedIn } = useScope();
  const [activeTab, setActiveTab] = useState<SettingsTab>('appearance');
  // Account settings belong to a signed-in person; an API token has none.
  const tabs = TABS.filter((tab) => tab.id !== 'account' || signedIn);

  return (
    <RightDrawer
      open={isOpen}
      onClose={onClose}
      title={t('drawer.title')}
      closeLabel={t('drawer.closeAriaLabel')}
      data-testid="settings-drawer"
    >
      <SettingsTabs
        tabs={tabs.map((tab) => ({ id: tab.id, label: t(`tabs.${tab.id}`), icon: tab.icon }))}
        value={activeTab}
        onChange={(id) => {
          const tab = tabs.find((candidate) => candidate.id === id);
          if (tab) setActiveTab(tab.id);
        }}
        label={t('drawer.tabsLabel')}
      >
        <div className="stack-xl">
          {isAdmin && <ApiTokenNotice />}
          {activeTab === 'appearance' && <AppearanceSection />}
          {activeTab === 'account' && signedIn && <AccountSettings />}
          {activeTab === 'daemon' && (
            <>
              <DaemonSection
                status={connectionStatus}
                error={connectionError}
                onRecheck={onRecheckConnection}
              />
              <HealthSection />
              <LibraryBackupSection />
              <TrustCertificateSection />
              <RestartSection />
            </>
          )}
          {activeTab === 'interfaces' && <AttachmentPoliciesSettings />}
          {activeTab === 'about' && <AboutSection version={version} />}
        </div>
      </SettingsTabs>
    </RightDrawer>
  );
}

// =============================================================================
// Section Components
// =============================================================================

interface SectionProps {
  title: string;
  description?: string;
  children: ReactNode;
}

const Section = ({ title, description, children }: SectionProps): ReactElement => (
  <div className="stack">
    <div>
      <h3 className="text-sm font-semibold text-text-primary">{title}</h3>
      {description && <p className="text-xs text-text-muted mt-0.5">{description}</p>}
    </div>
    <div className="stack-sm">{children}</div>
  </div>
);

interface SettingRowProps {
  label: string;
  description?: string;
  children: ReactNode;
}

const SettingRow = ({ label, description, children }: SettingRowProps): ReactElement => (
  <div className="flex-between gap-comfortable py-row px-3 bg-surface-hover rounded-lg">
    <div className="flex-1 min-w-0">
      <div className="text-sm text-text-primary">{label}</div>
      {description && <div className="text-xs text-text-muted truncate">{description}</div>}
    </div>
    <div className="flex-shrink-0">{children}</div>
  </div>
);

// =============================================================================
// Appearance Section
// =============================================================================

function AppearanceSection(): ReactElement {
  const { t, i18n } = useTranslation('settings');
  // 'en-US' from the browser detector resolves to the supported 'en'.
  const activeLanguage = languages.find(
    (language) => language.code === i18n.language.split('-')[0],
  )?.code;
  const { theme, setTheme } = useTheme();

  const options: Array<{ value: Theme; label: string; icon: ReactNode }> = [
    { value: 'system', label: t('appearance.system'), icon: <Monitor className="h-4 w-4" /> },
    { value: 'light', label: t('appearance.light'), icon: <Sun className="h-4 w-4" /> },
    { value: 'dark', label: t('appearance.dark'), icon: <Moon className="h-4 w-4" /> },
  ];

  return (
    <Section title={t('appearance.sectionTitle')} description={t('appearance.sectionDescription')}>
      <SegmentedControl
        options={options}
        value={theme}
        onChange={(value) => {
          const option = options.find((candidate) => candidate.value === value);
          if (option) setTheme(option.value);
        }}
        label={t('appearance.sectionTitle')}
      />
      <p className="text-xs text-text-muted">{t('appearance.persistenceNote')}</p>
      <FormField label={t('appearance.language')} hint={t('appearance.languageDescription')}>
        {(control) => (
          <Select
            {...control}
            value={activeLanguage ?? 'en'}
            options={languages.map((language) => ({
              value: language.code,
              label: language.nativeLabel,
            }))}
            onValueChange={(value) => void i18n.changeLanguage(value)}
            data-testid="language-select"
          />
        )}
      </FormField>
    </Section>
  );
}

// =============================================================================
// Daemon Section
// =============================================================================

function DaemonSection({
  status,
  error,
  onRecheck,
}: {
  status: ConnectionState;
  error: ActionErrorValue | null;
  onRecheck: () => void;
}): ReactElement {
  const { t } = useTranslation('settings');
  return (
    <Section title={t('daemon.connectionTitle')} description={t('daemon.connectionDescription')}>
      <SettingRow label={t('daemon.backendUrl')} description={t('daemon.backendUrlDescription')}>
        <code className="text-xs text-brand-primary-strong bg-brand-primary/10 px-cell py-compact rounded">
          {window.location.origin}
        </code>
      </SettingRow>
      <SettingRow
        label={t('daemon.connectionLabel')}
        description={t('daemon.websocketDescription')}
      >
        <ConnectionStatus status={status} />
      </SettingRow>
      <ActionFailure
        error={status === 'disconnected' ? error : null}
        onRetry={onRecheck}
        data-testid="daemon-connection-error"
      />
    </Section>
  );
}

function HealthSection(): ReactElement {
  const { t } = useTranslation('settings');
  return (
    <Section title={t('health.title')}>
      <HealthSettings />
    </Section>
  );
}

function LibraryBackupSection(): ReactElement {
  const { t } = useTranslation('settings');
  return (
    <Section title={t('backup.title')}>
      <LibraryBackupSettings />
    </Section>
  );
}

function TrustCertificateSection(): ReactElement {
  const { t } = useTranslation('common');
  return (
    <Section title={t('trustCertificate.title')}>
      <TrustCertificate />
    </Section>
  );
}

function RestartSection(): ReactElement {
  const { t } = useTranslation('common');
  return (
    <Section title={t('restart.title')}>
      <RestartNiac />
    </Section>
  );
}

// =============================================================================
// About Section
// =============================================================================

interface AboutSectionProps {
  version: string;
}

function AboutSection({ version }: AboutSectionProps): ReactElement {
  const { t } = useTranslation('settings');
  return (
    <>
      <Section title={t('about.applicationTitle')}>
        <div className="stack">
          <div>
            <h4 className="text-lg font-bold text-text-primary">NIAC</h4>
            <p className="text-sm text-text-muted">{t('about.subtitle')}</p>
          </div>
          <div className="grid grid-cols-2 gap-compact pt-2 border-t border-surface-border">
            <InfoItem label={t('about.version')} value={version} />
            <InfoItem label={t('about.build')} value={t('about.production')} />
            <InfoItem label="React" value={__REACT_VERSION__} />
            <InfoItem label="TypeScript" value={__TYPESCRIPT_VERSION__} />
          </div>
        </div>
      </Section>

      <Section title={t('updates.title')}>
        <UpdateSettings />
      </Section>

      <Section title={t('about.legalTitle')}>
        <div className="stack-sm text-xs text-text-muted">
          <p>{t('about.copyright', { year: new Date().getFullYear() })}</p>
          <p>{t('about.proprietaryNotice')}</p>
        </div>
      </Section>

      <Section title={t('about.linksTitle')}>
        <div className="stack-sm">
          <a
            href="https://github.com/mustardseednetworks"
            target="_blank"
            rel="noopener noreferrer"
            className={cn(
              layout.flex.between,
              'w-full py-row px-3 bg-surface-hover rounded-lg',
              'hover:bg-surface-hover transition-colors',
            )}
          >
            <span className="text-sm text-text-primary">{t('about.github')}</span>
            <ChevronRight className="w-4 h-4 text-text-muted" />
          </a>
          <a
            href="https://mustardseednetworks.com"
            target="_blank"
            rel="noopener noreferrer"
            className={cn(
              layout.flex.between,
              'w-full py-row px-3 bg-surface-hover rounded-lg',
              'hover:bg-surface-hover transition-colors',
            )}
          >
            <span className="text-sm text-text-primary">{t('about.website')}</span>
            <ChevronRight className="w-4 h-4 text-text-muted" />
          </a>
        </div>
      </Section>
    </>
  );
}

interface InfoItemProps {
  label: string;
  value: string;
}

function InfoItem({ label, value }: InfoItemProps): ReactElement {
  return (
    <div>
      <div className="text-xs text-text-muted">{label}</div>
      <div className="text-sm text-text-primary font-mono">{value}</div>
    </div>
  );
}

export default SettingsDrawer;
