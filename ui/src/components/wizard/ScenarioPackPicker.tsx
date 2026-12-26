import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Boxes } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { fetchScenarioPacks, type ScenarioPack } from '../../api/scenario-client';
import { iconSizes } from '../../constants/sizes';
import { useApiResource } from '../../hooks/useApiResource';
import { SmallText } from '../../ui/Typography';

// packAccessPoints counts the radios a pack generates. It is derived here
// rather than read from the manifest because the manifest pins the parity
// contract -- device, network and link totals -- not a census by role.
const packAccessPoints = (pack: ScenarioPack): number =>
  pack.request.sites.length *
  pack.request.counts.accessSwitches *
  pack.request.counts.accessPointsPerAccess;

interface ScenarioPackPickerProps {
  selectedPackId: string | null;
  onSelectPack: (pack: ScenarioPack) => void;
}

function ScenarioPackPickerContent({ selectedPackId, onSelectPack }: ScenarioPackPickerProps) {
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const {
    data: packs,
    loading,
    error,
    refetch,
  } = useApiResource(fetchScenarioPacks, ['scenario-packs']);

  const renderPacks = (purpose: 'presentation' | 'stress') =>
    packs
      ?.filter((pack) => pack.mapPurpose === purpose)
      .map((pack) => (
        // raw-control: a selectable card: no shared control renders a block of text as a toggle.
        <button
          key={pack.id}
          type="button"
          data-testid={`scenario-pack-${pack.id}`}
          data-wizard-source="pack"
          aria-pressed={selectedPackId === pack.id}
          className={`min-h-11 rounded-lg border p-4 text-left transition-colors focus:outline-none focus:ring-2 focus:ring-brand-primary ${
            selectedPackId === pack.id
              ? 'border-brand-accent bg-brand-primary/15'
              : 'border-surface-border bg-surface-base/50 hover:bg-surface-hover'
          }`}
          onClick={() => onSelectPack(pack)}
        >
          <span className="block font-medium text-text-primary">
            {t(`newSimWizard.fleet.packMetadata.${pack.id}.name`, { defaultValue: pack.name })}
          </span>
          <SmallText className="mt-tight block text-text-muted">
            {t(`newSimWizard.fleet.packMetadata.${pack.id}.description`, {
              defaultValue: pack.description,
            })}
          </SmallText>
          <SmallText className="mt-tight block text-brand-primary-strong">
            {t('newSimWizard.fleet.packSummary', {
              accessPoints: packAccessPoints(pack),
              devices: pack.manifest.deviceCount,
              links: pack.manifest.linkCount,
              sites: pack.request.sites.length,
              version: pack.version,
            })}
          </SmallText>
        </button>
      ));

  return (
    <div className="stack-sm">
      <div className="flex items-start gap-default">
        <Boxes className={`${iconSizes.lg} text-brand-accent`} />
        <div>
          <p className="text-sm font-medium text-text-primary">
            {t('newSimWizard.fleet.packsTitle')}
          </p>
          <SmallText className="text-text-muted">{t('newSimWizard.fleet.packsHelp')}</SmallText>
        </div>
      </div>
      {loading && (
        <SmallText className="text-text-muted">{t('newSimWizard.fleet.packsLoading')}</SmallText>
      )}
      {error && (
        <div className="flex items-center gap-default" role="alert">
          <SmallText className="text-status-error">{t('newSimWizard.fleet.packsError')}</SmallText>
          <Button variant="secondary" size="sm" onClick={() => void refetch()}>
            {tCommon('buttons.retry')}
          </Button>
        </div>
      )}
      {packs && (
        <div className="stack-default">
          <section className="stack-sm" aria-labelledby="presentation-map-packs">
            <p id="presentation-map-packs" className="text-sm font-medium text-text-primary">
              {t('newSimWizard.fleet.presentationPacksTitle')}
            </p>
            <div className="grid gap-default md:grid-cols-2 xl:grid-cols-3">
              {renderPacks('presentation')}
            </div>
          </section>
          <section className="stack-sm" aria-labelledby="stress-map-packs">
            <div>
              <p id="stress-map-packs" className="text-sm font-medium text-text-primary">
                {t('newSimWizard.fleet.stressPacksTitle')}
              </p>
              <SmallText className="text-text-muted">
                {t('newSimWizard.fleet.stressPacksHelp')}
              </SmallText>
            </div>
            <div className="grid gap-default md:grid-cols-2 xl:grid-cols-3">
              {renderPacks('stress')}
            </div>
          </section>
        </div>
      )}
    </div>
  );
}

export function ScenarioPackPicker(props: ScenarioPackPickerProps) {
  return <ScenarioPackPickerContent {...props} />;
}
