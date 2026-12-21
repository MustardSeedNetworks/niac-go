import {
  nameZoom,
  type TopologyCanvasNode,
  type TopologyLink,
  visibleNames,
  ZOOM_VARIABLE,
} from '@mustardseednetworks/topology-map';
import { useCallback, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

const NONE: ReadonlySet<string> = new Set();

function sameSet(a: ReadonlySet<string>, b: ReadonlySet<string>): boolean {
  return a.size === b.size && [...a].every((id) => b.has(id));
}

/**
 * Names on the canvas are a fixed size on screen, so which ones fit depends on
 * the zoom. The zoom itself reaches the names through a CSS variable on the
 * canvas, set on every move without a render; the visible set is recomputed
 * only when the zoom crosses a `nameZoom` step or the nodes move.
 */
export function useCanvasNames(nodes: TopologyCanvasNode[], links: readonly TopologyLink[]) {
  const { t } = useTranslation('pages');
  const canvasRef = useRef<HTMLDivElement>(null);
  const [step, setStep] = useState<number | null>(null);

  const onZoom = useCallback((zoom: number) => {
    canvasRef.current?.style.setProperty(ZOOM_VARIABLE, String(zoom));
    const next = nameZoom(zoom);
    setStep((curr) => (curr === next ? curr : next));
  }, []);

  const nameOf = useCallback(
    (node: TopologyCanvasNode) =>
      node.type === 'deviceGroup'
        ? t('topology.groupNode.label', { count: node.data.members.length })
        : node.data.label,
    [t],
  );

  // Dragging moves nodes every frame; the set is handed back unchanged when
  // its contents are, so the canvas's nodes re-render only when a name shows
  // or hides.
  const last = useRef<ReadonlySet<string>>(NONE);
  const visible = useMemo(() => {
    const next = step === null ? NONE : visibleNames(nodes, links, step, nameOf);
    if (!sameSet(next, last.current)) {
      last.current = next;
    }
    return last.current;
  }, [nodes, links, step, nameOf]);

  return { canvasRef, onZoom, step, visible };
}
