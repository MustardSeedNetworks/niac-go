import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { useTranslation } from 'react-i18next';

interface StepUpPasswordFieldProps {
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  /** The step-up refusal to show on the field (`stepUpRefusal`). */
  error?: string;
  /** Enter in the field confirms, like the dialog's primary button. */
  onSubmit: () => void;
}

/**
 * The administrator's password, asked again inside the dialog of an action
 * that changes the host (ADR 0010). One field in the dialog the operator is
 * already in, rather than a second prompt after they confirm.
 */
export function StepUpPasswordField({
  value,
  onChange,
  disabled,
  error,
  onSubmit,
}: StepUpPasswordFieldProps) {
  const { t } = useTranslation('common');
  return (
    <FormField label={t('auth.stepUp.label')} hint={t('auth.stepUp.hint')} error={error} required>
      {(control) => (
        <Input
          {...control}
          data-testid="step-up-password"
          type="password"
          autoComplete="current-password"
          value={value}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') onSubmit();
          }}
        />
      )}
    </FormField>
  );
}
