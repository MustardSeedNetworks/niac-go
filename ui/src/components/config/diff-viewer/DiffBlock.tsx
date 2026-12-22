import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { ChevronLeft, ChevronRight, ChevronsLeftRight } from 'lucide-react';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../../../constants/sizes';
import { SmallText } from '../../../ui/Typography';
import { DiffLineComponent } from './DiffLine';
import type { DiffBlock, DiffLine, MergeDecision } from './types';

interface DiffBlockComponentProps {
  block: DiffBlock;
  decision?: MergeDecision;
  onDecision: (choice: MergeDecision['choice']) => void;
  showMergeControls: boolean;
}

/**
 * Create padded lines array for alignment
 */
function padLines(lines: DiffLine[], targetLength: number): DiffLine[] {
  const paddedLines = [...lines];
  while (paddedLines.length < targetLength) {
    paddedLines.push({
      lineNumber: -1,
      content: '',
      type: 'unchanged',
    });
  }
  return paddedLines;
}

/**
 * Merge control buttons for a diff block. Exported so both the
 * side-by-side (DiffBlock) and unified (DiffBlockOverlay) renderers
 * share one implementation.
 */
export function DiffBlockMergeControls({
  decision,
  onDecision,
}: {
  decision?: MergeDecision;
  onDecision: (choice: MergeDecision['choice']) => void;
}) {
  const { t } = useTranslation('pages');
  const choiceLabels: Record<MergeDecision['choice'], string> = {
    left: t('configDiff.leftChoiceLabel'),
    both: t('configDiff.bothChoiceLabel'),
    right: t('configDiff.rightChoiceLabel'),
    none: t('configDiff.noneChoiceLabel'),
  };

  return (
    <div className="flex-center gap-compact py-row px-4 bg-bg-surface/80 border-b border-surface-border">
      <SmallText className="text-text-muted mr-2">{t('configDiff.acceptLabel')}</SmallText>
      <Button
        size="sm"
        variant={decision?.choice === 'left' ? 'primary' : 'secondary'}
        onClick={() => onDecision('left')}
        data-testid="merge-choose-left"
        icon={<ChevronLeft className={iconSizes.xs} />}
      >
        {choiceLabels.left}
      </Button>
      <Button
        size="sm"
        variant={decision?.choice === 'both' ? 'primary' : 'secondary'}
        onClick={() => onDecision('both')}
        data-testid="merge-choose-both"
        icon={<ChevronsLeftRight className={iconSizes.xs} />}
      >
        {choiceLabels.both}
      </Button>
      <Button
        size="sm"
        variant={decision?.choice === 'right' ? 'primary' : 'secondary'}
        onClick={() => onDecision('right')}
        data-testid="merge-choose-right"
        icon={<ChevronRight className={iconSizes.xs} />}
      >
        {choiceLabels.right}
      </Button>
      {decision && <CategoryChip label={choiceLabels[decision.choice].toUpperCase()} />}
    </div>
  );
}

/**
 * Diff block with merge controls
 */
export const DiffBlockComponent = memo(function DiffBlockComponent({
  block,
  decision,
  onDecision,
  showMergeControls,
}: DiffBlockComponentProps) {
  const isChanged = block.type !== 'unchanged';
  const maxLines = Math.max(block.leftLines.length, block.rightLines.length);

  const paddedLeftLines = padLines(block.leftLines, maxLines);
  const paddedRightLines = padLines(block.rightLines, maxLines);

  return (
    <div
      className={`${isChanged ? 'border border-surface-border rounded-lg overflow-hidden mb-2' : ''}`}
    >
      {/* Merge controls for changed blocks */}
      {isChanged && showMergeControls && (
        <DiffBlockMergeControls decision={decision} onDecision={onDecision} />
      )}

      {/* Side-by-side diff display */}
      <div className="grid grid-cols-2 divide-x divide-knob/10">
        {/* Left panel */}
        <div className="overflow-x-auto">
          {paddedLeftLines.map((line, idx) => (
            <DiffLineComponent key={`left-${block.id}-${idx}`} line={line} side="left" />
          ))}
        </div>

        {/* Right panel */}
        <div className="overflow-x-auto">
          {paddedRightLines.map((line, idx) => (
            <DiffLineComponent key={`right-${block.id}-${idx}`} line={line} side="right" />
          ))}
        </div>
      </div>
    </div>
  );
});
