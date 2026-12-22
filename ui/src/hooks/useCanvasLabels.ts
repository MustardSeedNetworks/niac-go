import type { ReactFlowProps } from '@xyflow/react';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';

/** The topology canvas's own controls and screen-reader text, in the operator's language. */
export function useCanvasLabels(): ReactFlowProps['ariaLabelConfig'] {
  const { t } = useTranslation('pages');
  return useMemo(
    () => ({
      'node.a11yDescription.default': t('topology.canvas.nodeHint'),
      'node.a11yDescription.ariaLiveMessage': ({ x, y }: { x: number; y: number }) =>
        t('topology.canvas.nodeMoved', { x, y }),
      'edge.a11yDescription.default': t('topology.canvas.edgeHint'),
      'controls.ariaLabel': t('topology.canvas.controls'),
      'controls.zoomIn.ariaLabel': t('topology.canvas.zoomIn'),
      'controls.zoomOut.ariaLabel': t('topology.canvas.zoomOut'),
      'controls.fitView.ariaLabel': t('topology.canvas.fitView'),
    }),
    [t],
  );
}
