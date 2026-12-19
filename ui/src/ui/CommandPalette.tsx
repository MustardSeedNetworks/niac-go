import {
  type CommandPaletteProps,
  CommandPalette as SharedCommandPalette,
} from '@mustardseednetworks/ui-shared/CommandPalette';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { warnOnce } from '../utils/diagnostics';

type NiacCommandPaletteProps = Omit<CommandPaletteProps, 'labels' | 'navigate' | 'onNavigateError'>;

function reportNavigateError(error: unknown, path: string): void {
  warnOnce(`command-palette-navigate:${path}`, error);
}

/** The shared palette on niac's router, with its translated labels. */
export function CommandPalette(props: NiacCommandPaletteProps) {
  const { t } = useTranslation('common');
  const navigate = useNavigate();
  return (
    <SharedCommandPalette
      {...props}
      navigate={navigate}
      onNavigateError={reportNavigateError}
      labels={{
        dialog: t('commandPalette.dialogLabel'),
        close: t('commandPalette.closeAriaLabel'),
        placeholder: t('commandPalette.inputPlaceholder'),
        escape: t('commandPalette.escKey'),
        empty: t('commandPalette.noMatches'),
        actions: t('commandPalette.actionsHeading'),
        openSettings: t('commandPalette.openSettings'),
        openHelp: t('commandPalette.openHelp'),
        switchToLight: t('accessibility.switchToLightMode'),
        switchToDark: t('accessibility.switchToDarkMode'),
      }}
    />
  );
}
