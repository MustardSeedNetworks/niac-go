import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { useTranslation } from 'react-i18next';
import type { WalkProfileReview } from '../../api/walk-profile-client';
import { ActionButton } from '../../ui/ActionButton';

interface Props {
  review: WalkProfileReview;
  setReview: (review: WalkProfileReview) => void;
  creating: boolean;
  createProfile: () => Promise<void>;
}

const deviceTypes = [
  'switch',
  'router',
  'firewall',
  'access-point',
  'host',
  'server',
  'voip-phone',
  'printer',
];

export function WalkProfileReviewForm({ review, setReview, creating, createProfile }: Props) {
  const { t } = useTranslation('pages');
  const update = (field: keyof WalkProfileReview['profile'], value: string) =>
    setReview({ ...review, profile: { ...review.profile, [field]: value } });
  const valid =
    /^[a-z][a-z0-9-]{1,47}$/.test(review.profile.role) &&
    [
      review.profile.deviceType,
      review.profile.vendor,
      review.profile.model,
      review.profile.platform,
    ].every((value) => value.trim().length > 0);

  return (
    <section
      className="stack-lg rounded-lg border border-status-info/30 bg-status-info/5 p-comfortable"
      data-testid="walk-profile-review"
    >
      <div>
        <h3 className="font-semibold text-text-primary">{t('walkAnalyzer.profile.reviewTitle')}</h3>
        <p className="text-sm text-text-muted">
          {t('walkAnalyzer.profile.reviewEvidence', {
            interfaces: review.profile.interfaceCount ?? 0,
            capabilities: review.profile.supportedSnmpData?.join(', ') ?? '',
          })}
        </p>
      </div>
      <div className="grid gap-default md:grid-cols-2">
        <FormField label={t('walkAnalyzer.profile.role')}>
          {(control) => (
            <Input
              {...control}
              value={review.profile.role}
              onChange={(event) => update('role', event.target.value)}
            />
          )}
        </FormField>
        <FormField label={t('walkAnalyzer.profile.deviceType')}>
          {(control) => (
            <Select
              {...control}
              value={review.profile.deviceType}
              options={deviceTypes.map((value) => ({ value, label: value }))}
              onValueChange={(value) => update('deviceType', value)}
            />
          )}
        </FormField>
        <FormField label={t('walkAnalyzer.profile.vendor')}>
          {(control) => (
            <Input
              {...control}
              value={review.profile.vendor}
              onChange={(event) => update('vendor', event.target.value)}
            />
          )}
        </FormField>
        <FormField label={t('walkAnalyzer.profile.model')}>
          {(control) => (
            <Input
              {...control}
              value={review.profile.model}
              onChange={(event) => update('model', event.target.value)}
            />
          )}
        </FormField>
        <FormField label={t('walkAnalyzer.profile.platform')}>
          {(control) => (
            <Input
              {...control}
              value={review.profile.platform}
              onChange={(event) => update('platform', event.target.value)}
            />
          )}
        </FormField>
        <FormField label={t('walkAnalyzer.profile.software')}>
          {(control) => (
            <Input
              {...control}
              value={review.profile.software}
              onChange={(event) => update('software', event.target.value)}
            />
          )}
        </FormField>
      </div>
      <ActionButton
        variant="primary"
        action="edit"
        type="button"
        disabled={!valid || creating}
        loading={creating}
        onClick={() => void createProfile()}
        data-testid="walk-profile-create"
      >
        {t('walkAnalyzer.profile.createAction')}
      </ActionButton>
    </section>
  );
}
