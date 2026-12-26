import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { ArrowDown, ArrowUp, Plus, RotateCcw, Trash2 } from 'lucide-react';
import { memo, useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../constants/sizes';
import { NEW_RULE_COLORS } from '../theme/coloringRuleSwatches';
import { useCloseLabel } from '../ui/dialogLabels';
import { SmallText } from '../ui/Typography';
import type { ColoringRule } from '../utils/coloring-rules';
import { colorInputValue, generateRuleId } from '../utils/coloring-rules';
import { validate } from '../utils/filter/parser';

interface ColoringRulesPanelProps {
  rules: ColoringRule[];
  onRulesChange: (rules: ColoringRule[]) => void;
  onReset: () => void;
  onClose: () => void;
}

/**
 * Rule editor row
 */
const RuleRow = memo(function RuleRow({
  rule,
  onChange,
  onDelete,
  onMoveUp,
  onMoveDown,
  isFirst,
  isLast,
}: {
  rule: ColoringRule;
  onChange: (rule: ColoringRule) => void;
  onDelete: () => void;
  onMoveUp: () => void;
  onMoveDown: () => void;
  isFirst: boolean;
  isLast: boolean;
}) {
  const { t } = useTranslation();
  const filterError = rule.filter ? validate(rule.filter) : null;

  return (
    <div className="flex items-center gap-compact py-row px-cell rounded-lg bg-surface-base/40 border border-surface-border">
      {/* Enable toggle */}
      <Checkbox
        checked={rule.enabled}
        onChange={(enabled) => onChange({ ...rule, enabled })}
        label={rule.name}
        hideLabel
      />

      {/* Color preview */}
      <div
        className="w-6 h-6 rounded border border-surface-border flex-shrink-0"
        style={{ backgroundColor: rule.background, color: rule.foreground }}
      >
        <span className="text-xs font-bold flex-center h-full">A</span>
      </div>

      {/* Name */}
      <Input
        size="sm"
        value={rule.name}
        onChange={(e) => onChange({ ...rule, name: e.target.value })}
        className="w-32"
        placeholder={t('coloringRules.namePlaceholder')}
      />

      {/* Filter expression */}
      <Input
        size="sm"
        value={rule.filter}
        onChange={(e) => onChange({ ...rule, filter: e.target.value })}
        aria-invalid={filterError ? true : undefined}
        className="flex-1 font-mono"
        placeholder={t('coloringRules.filterPlaceholder')}
      />

      {/* No shared colour picker exists; the native one is the control. */}
      {/* Foreground color */}
      <Tooltip text={t('coloringRules.textColor')}>
        <input
          type="color"
          value={colorInputValue(rule.foreground)}
          onChange={(e) => onChange({ ...rule, foreground: e.target.value })}
          className="w-6 h-6 rounded cursor-pointer border-0 bg-transparent flex-shrink-0"
          aria-label={t('coloringRules.textColor')}
        />
      </Tooltip>

      {/* Background color */}
      <Tooltip text={t('coloringRules.backgroundColor')}>
        <input
          type="color"
          value={colorInputValue(rule.background)}
          onChange={(e) => onChange({ ...rule, background: e.target.value })}
          className="w-6 h-6 rounded cursor-pointer border-0 bg-transparent flex-shrink-0"
          aria-label={t('coloringRules.backgroundColor')}
        />
      </Tooltip>

      {/* Move buttons */}
      <Tooltip text={t('coloringRules.moveUp')}>
        <Button
          variant="ghost"
          size="xs"
          iconOnly
          onClick={onMoveUp}
          disabled={isFirst}
          aria-label={t('coloringRules.moveUp')}
          icon={<ArrowUp className={iconSizes.sm} />}
        />
      </Tooltip>
      <Tooltip text={t('coloringRules.moveDown')}>
        <Button
          variant="ghost"
          size="xs"
          iconOnly
          onClick={onMoveDown}
          disabled={isLast}
          aria-label={t('coloringRules.moveDown')}
          icon={<ArrowDown className={iconSizes.sm} />}
        />
      </Tooltip>

      {/* Delete */}
      <Tooltip text={t('coloringRules.deleteRule')}>
        <Button
          variant="ghost"
          size="xs"
          iconOnly
          onClick={onDelete}
          aria-label={t('coloringRules.deleteRule')}
          icon={<Trash2 className={iconSizes.sm} />}
        />
      </Tooltip>
    </div>
  );
});

/**
 * Coloring Rules Panel
 *
 * Modal/panel for managing packet coloring rules.
 * Rules are evaluated top-to-bottom; first match wins.
 */
export const ColoringRulesPanel = memo(function ColoringRulesPanel({
  rules,
  onRulesChange,
  onReset,
  onClose,
}: ColoringRulesPanelProps) {
  const closeLabel = useCloseLabel();
  const { t } = useTranslation('common');
  const [localRules, setLocalRules] = useState<ColoringRule[]>([...rules]);

  const handleRuleChange = useCallback((index: number, updated: ColoringRule) => {
    setLocalRules((prev) => {
      const next = [...prev];
      next[index] = updated;
      return next;
    });
  }, []);

  const handleDelete = useCallback((index: number) => {
    setLocalRules((prev) => prev.filter((_, i) => i !== index));
  }, []);

  const handleMoveUp = useCallback((index: number) => {
    if (index <= 0) return;
    setLocalRules((prev) => {
      const next = [...prev];
      const above = next[index - 1];
      const current = next[index];
      if (!above || !current) {
        return prev;
      }
      next[index - 1] = current;
      next[index] = above;
      return next;
    });
  }, []);

  const handleMoveDown = useCallback((index: number) => {
    setLocalRules((prev) => {
      if (index >= prev.length - 1) return prev;
      const next = [...prev];
      const current = next[index];
      const below = next[index + 1];
      if (!current || !below) {
        return prev;
      }
      next[index] = below;
      next[index + 1] = current;
      return next;
    });
  }, []);

  const handleAdd = useCallback(() => {
    setLocalRules((prev) => [
      ...prev,
      {
        id: generateRuleId(),
        name: t('coloringRules.newRuleName'),
        filter: '',
        ...NEW_RULE_COLORS,
        enabled: true,
      },
    ]);
  }, [t]);

  const handleApply = useCallback(() => {
    onRulesChange(localRules);
    onClose();
  }, [localRules, onRulesChange, onClose]);

  const handleReset = useCallback(() => {
    onReset();
    onClose();
  }, [onReset, onClose]);

  return (
    <Modal
      closeLabel={closeLabel}
      open
      onClose={onClose}
      size="3xl"
      title={t('coloringRules.title')}
      footer={
        <div className="flex w-full items-center justify-between">
          <div className="flex items-center gap-compact">
            <Button
              variant="ghost"
              size="sm"
              onClick={handleAdd}
              icon={<Plus className={iconSizes.md} />}
            >
              {t('coloringRules.addRule')}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={handleReset}
              icon={<RotateCcw className={iconSizes.md} />}
            >
              {t('coloringRules.resetDefaults')}
            </Button>
          </div>

          <div className="flex items-center gap-compact">
            <Button variant="ghost" size="sm" onClick={onClose}>
              {t('buttons.cancel')}
            </Button>
            <Button variant="primary" size="sm" onClick={handleApply}>
              {t('buttons.apply')}
            </Button>
          </div>
        </div>
      }
    >
      <div className="stack-sm">
        <SmallText className="text-text-muted mb-heading block">
          {t('coloringRules.help')}
        </SmallText>

        {localRules.map((rule, index) => (
          <RuleRow
            key={rule.id}
            rule={rule}
            onChange={(updated) => handleRuleChange(index, updated)}
            onDelete={() => handleDelete(index)}
            onMoveUp={() => handleMoveUp(index)}
            onMoveDown={() => handleMoveDown(index)}
            isFirst={index === 0}
            isLast={index === localRules.length - 1}
          />
        ))}

        {localRules.length === 0 && (
          <div className="text-center py-8 text-text-muted">
            <p>{t('coloringRules.empty')}</p>
          </div>
        )}
      </div>
    </Modal>
  );
});
