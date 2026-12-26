import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { Activity } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { fetchDebugLevel, updateDebugLevel } from '../../api/client';
import { isApiError } from '../../api/errors';
import type { DebugLevel } from '../../api/types';
import { iconSizes } from '../../constants/sizes';
import { useActionPermission } from '../../contexts/ScopeContext';
import { useSimulationStatus } from '../../hooks/useSimulationStatus';
import { H2, SmallText } from '../../ui/Typography';
import { getErrorMessage } from '../../utils/format';

interface LevelOption {
  value: DebugLevel;
  label: string;
  hint: string;
}

// Ordered least→most verbose. These five map 1:1 onto the backend ladder
// (0..4); there is no per-protocol surface — NIAC's handlers read one global
// level live, so a change takes effect with no restart.
function useLevels(): LevelOption[] {
  const { t } = useTranslation('pages');
  return useMemo(
    () => [
      { value: 'off', label: t('debug.levelOff'), hint: t('debug.levelOffHint') },
      { value: 'basic', label: t('debug.levelBasic'), hint: t('debug.levelBasicHint') },
      { value: 'info', label: t('debug.levelInfo'), hint: t('debug.levelInfoHint') },
      { value: 'verbose', label: t('debug.levelVerbose'), hint: t('debug.levelVerboseHint') },
      { value: 'trace', label: t('debug.levelTrace'), hint: t('debug.levelTraceHint') },
    ],
    [t],
  );
}

/**
 * DebugLevelControl — the single global debug-verbosity control. Reads
 * GET /api/v1/debug/level and writes PUT /api/v1/debug/level; the running
 * stack honors the new level live.
 */
export function DebugLevelControl() {
  const permission = useActionPermission('edit');
  const { t } = useTranslation('pages');
  const LEVELS = useLevels();
  const labelFor = useCallback(
    (value: DebugLevel): string => LEVELS.find((o) => o.value === value)?.label ?? value,
    [LEVELS],
  );
  const [level, setLevel] = useState<DebugLevel | null>(null);
  const [defaultLevel, setDefaultLevel] = useState<DebugLevel>('basic');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // The daemon has no stack to hold a level until a scenario runs. That is the
  // normal idle state, so it gets an explanation and a next step, not an alert,
  // and the level is not asked for: the daemon would only refuse the read.
  const { data: simStatus } = useSimulationStatus();
  const running = simStatus?.running;
  const idle = running === false;

  useEffect(() => {
    if (!running) {
      setLevel(null);
      setLoading(running === undefined);
      return;
    }
    let cancelled = false;
    setLoading(true);

    fetchDebugLevel()
      .then((res) => {
        if (cancelled) {
          return;
        }
        setLevel(res.level);
        setDefaultLevel(res.defaultLevel);
        setError(null);
      })
      .catch((err) => {
        // A run that stopped after the status poll: the poll catches up and
        // shows the idle explanation, so this refusal is not an error.
        if (!cancelled && !(isApiError(err) && err.code === 'precondition')) {
          setError(getErrorMessage(err));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [running]);

  const apply = useCallback(
    async (next: DebugLevel) => {
      if (next === level || saving) {
        return;
      }

      const previous = level;
      setSaving(true);
      setError(null);
      setLevel(next); // optimistic

      try {
        const res = await updateDebugLevel({ level: next });
        setLevel(res.level);
        setDefaultLevel(res.defaultLevel);
      } catch (err) {
        setLevel(previous); // rollback
        setError(getErrorMessage(err));
      } finally {
        setSaving(false);
      }
    },
    [level, saving],
  );

  const disabled = loading || saving || level === null || permission.disabled;

  return (
    <div className="stack" data-testid="debug-level-control">
      <H2 className="flex items-center gap-compact text-lg">
        <Activity className={`${iconSizes.lg} text-brand-accent`} />
        {t('debug.debugLevelTitle')}
      </H2>
      <SmallText className="text-text-muted">{t('debug.debugLevelDescription')}</SmallText>
      <fieldset className="border-0 p-0">
        <legend className="sr-only">{t('debug.debugLevelTitle')}</legend>
        <div className="flex flex-wrap gap-compact">
          {LEVELS.map((opt) => {
            const active = level === opt.value;

            return (
              <Tooltip key={opt.value} text={permission.title ?? opt.hint}>
                {(description) => (
                  <label className="cursor-pointer">
                    {/* raw-control: radios drawn as pills with a tooltip each; the shared RadioGroup has neither. */}
                    <input
                      {...description}
                      type="radio"
                      name="debug-level"
                      value={opt.value}
                      checked={active}
                      disabled={loading || saving || level === null}
                      aria-disabled={permission.disabled || undefined}
                      onClick={(event) => {
                        if (permission.disabled) event.preventDefault();
                        else description.onClick();
                      }}
                      onChange={() => {
                        if (!permission.disabled) void apply(opt.value);
                      }}
                      data-testid={`debug-level-${opt.value}`}
                      className="peer sr-only"
                    />
                    <span
                      className={`block rounded border px-3 py-compact-md text-sm transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-brand-accent ${
                        active
                          ? 'border-brand-accent bg-brand-accent/15 text-text-primary'
                          : 'border-surface-border bg-surface-base/60 text-text-muted hover:text-text-primary'
                      } ${disabled ? 'opacity-50' : ''}`}
                    >
                      {opt.label}
                    </span>
                  </label>
                )}
              </Tooltip>
            );
          })}
        </div>
      </fieldset>
      <SmallText className="text-text-muted">
        {t('debug.debugLevelDefault', { level: labelFor(defaultLevel) })}
      </SmallText>
      {idle && (
        <SmallText className="text-text-muted" role="status" data-testid="debug-level-idle">
          {t('debug.debugLevelIdle')}
        </SmallText>
      )}
      {error && (
        <SmallText className="text-status-error" role="alert">
          {error}
        </SmallText>
      )}
    </div>
  );
}
