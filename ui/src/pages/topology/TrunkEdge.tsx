import {
  BaseEdge,
  EdgeLabelRenderer,
  type EdgeProps,
  getSmoothStepPath,
  useViewportStore,
  type ViewportStore,
} from '@xyflow/react';
import { useTranslation } from 'react-i18next';
import { IN_FOCUS_CLASS } from './labelPlacement';
import type { LinkEdgeData } from './types';

/**
 * TrunkEdge is the custom ReactFlow edge used for every topology
 * link. Renders the line and arrows via BaseEdge, then layers three
 * floating labels via EdgeLabelRenderer:
 *
 *   - left near the source: the source-side interface name (e.g. Gi0/1)
 *   - centre on the line:   the shared metadata (VLANs, speed)
 *   - right near the target: the target-side interface name
 *
 * Splitting like this keeps the centre of the line — and the arrows —
 * unobscured even for short edges. Per-side labels sit ~22 % in from
 * each end so they hug their device without overlapping the arrow.
 *
 * data.showLabels=false hides every label (just shows the line); the
 * topology header has a toggle for the user to flip.
 *
 * data.discovered=true renders the stroke dashed so runtime
 * LLDP/CDP/EDP/FDP-inferred edges are visually distinct from
 * config-declared trunk_ports.
 *
 * data.inFocus marks the labels of an edge in the focused node's
 * neighbourhood. The edge itself carries the same class from
 * decorateEdges; while a node is focused the canvas fades everything
 * without it (index.css).
 *
 * data.hovered (driven by ReactFlow's onEdgeMouseEnter / Leave at the
 * page level) surfaces the richer tooltip with full interface names,
 * speed/duplex/status, and the complete VLAN list. Lifting hover
 * state to the page avoids putting mouse handlers on SVG paths
 * directly (a11y rule), and ReactFlow's built-in interactionWidth
 * provides an invisible wider hit area for easy targeting.
 */

/**
 * Fallback fraction along the path for the side labels.
 *
 * `createEdges` normally supplies a per-edge offset that separates the labels
 * of edges sharing a device; this covers an edge built without one.
 */

/**
 * Graph units a label box occupies, from the 10px font plus the box's padding.
 *
 * The floor matters: for short text like "1M" the padding and border dominate
 * the width, and estimating from the character count alone let an interface
 * label be placed on top of the line's own speed label.
 */
export function TrunkEdge({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  style,
  markerEnd,
  markerStart,
  data,
}: EdgeProps) {
  const linkData = (data ?? {}) as LinkEdgeData;
  const [edgePath, labelX, labelY] = getSmoothStepPath({
    sourceX,
    sourceY,
    sourcePosition,
    targetX,
    targetY,
    targetPosition,
  });

  const legible = useViewportStore(labelsLegible);
  const showLabels = linkData.showLabels !== false && legible; // default on

  const labelClass = linkData.inFocus ? `${labelBoxStyle} ${IN_FOCUS_CLASS}` : labelBoxStyle;
  const hovered = linkData.hovered === true;

  // Dashed stroke for discovered edges; otherwise inherit whatever
  // the caller's style.strokeDasharray says (typically undefined → solid).
  const finalStyle: React.CSSProperties = {
    ...style,
    ...(linkData.discovered ? { strokeDasharray: '6 4' } : {}),
  };

  const middleParts: string[] = [];
  if (linkData.vlans && linkData.vlans.length > 0) {
    middleParts.push(formatVlans(linkData.vlans));
  }
  // Guard the formatted value, not the raw field: '0' is truthy but
  // formatSpeed returns '', which would still be joined in and leave the
  // label reading 'VLAN 10 · '.
  const middleSpeed = linkData.speed ? formatSpeed(linkData.speed) : '';
  if (middleSpeed) {
    middleParts.push(middleSpeed);
  }
  const middleLabel = middleParts.join(' · ');

  // Positions come from placeLabels, which decided them with every device and
  // every other label in view. An absent entry means the label could not be
  // placed clear of everything else; the edge draws what it is given and
  // leaves out what it is not.
  const placement = linkData.labelPlacement;

  return (
    <>
      <BaseEdge
        id={id}
        path={edgePath}
        style={finalStyle}
        markerEnd={markerEnd}
        markerStart={markerStart}
      />
      {showLabels && (
        <EdgeLabelRenderer>
          {placement?.source && linkData.sourceInterface && (
            <EndLabel
              x={placement.source.x}
              y={placement.source.y}
              text={linkData.sourceInterface}
              className={labelClass}
            />
          )}
          {placement?.middle && middleLabel && (
            <MiddleLabel
              x={placement.middle.x}
              y={placement.middle.y}
              text={middleLabel}
              className={labelClass}
            />
          )}
          {placement?.target && linkData.targetInterface && (
            <EndLabel
              x={placement.target.x}
              y={placement.target.y}
              text={linkData.targetInterface}
              className={labelClass}
            />
          )}
        </EdgeLabelRenderer>
      )}
      {hovered && (
        <EdgeLabelRenderer>
          <EdgeTooltip x={labelX} y={labelY} data={linkData} />
        </EdgeLabelRenderer>
      )}
    </>
  );
}

/**
 * Below this zoom a 10 px label is under 5 px on screen: unreadable, and at
 * pack scale (600+ labels) the most expensive thing on the canvas to draw and
 * to fade on a focus click. Labels return as soon as the view is zoomed in.
 */
const LABEL_MIN_ZOOM = 0.5;
const labelsLegible = (state: ViewportStore) => state.transform[2] >= LABEL_MIN_ZOOM;

const labelBoxStyle =
  'topology-edge-label absolute pointer-events-none px-1.5 py-0.5 rounded text-[10px] font-medium ' +
  'border border-surface-border bg-bg-base/90 text-text-primary shadow-sm whitespace-nowrap';

function EndLabel({
  x,
  y,
  text,
  className,
}: {
  x: number;
  y: number;
  text: string;
  className: string;
}) {
  return (
    <div
      className={className}
      style={{ transform: `translate(-50%, -50%) translate(${x}px, ${y}px)` }}
    >
      {text}
    </div>
  );
}

function MiddleLabel({
  x,
  y,
  text,
  className,
}: {
  x: number;
  y: number;
  text: string;
  className: string;
}) {
  return (
    <div
      className={`${className} text-brand-accent`}
      style={{ transform: `translate(-50%, -50%) translate(${x}px, ${y}px)` }}
    >
      {text}
    </div>
  );
}

function EdgeTooltip({ x, y, data }: { x: number; y: number; data: LinkEdgeData }) {
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const rows: [string, string][] = [];
  if (data.sourceInterface || data.targetInterface) {
    rows.push([
      tCommon('labels.interfaces'),
      `${data.sourceInterface ?? '?'} ↔ ${data.targetInterface ?? '?'}`,
    ]);
  }
  if (data.vlans && data.vlans.length > 0) {
    rows.push([t('topology.trunkEdge.rowVlans'), data.vlans.join(', ')]);
  }
  const speedLabel = data.speed ? formatSpeed(data.speed) : '';
  if (speedLabel) {
    rows.push([t('topology.trunkEdge.rowSpeed'), speedLabel]);
  }
  if (data.duplex) {
    rows.push([t('topology.trunkEdge.rowDuplex'), data.duplex]);
  }
  if (data.status) {
    rows.push([tCommon('labels.status'), data.status]);
  }
  if (data.linkType) {
    rows.push([tCommon('labels.type'), data.linkType]);
  }
  if (typeof data.utilizationPercent === 'number' && data.utilizationPercent > 0) {
    rows.push([t('topology.trunkEdge.rowUtilisation'), `${data.utilizationPercent.toFixed(0)} %`]);
  }
  rows.push([
    t('topology.trunkEdge.rowSource'),
    data.discovered
      ? t('topology.trunkEdge.sourceDiscovered')
      : t('topology.trunkEdge.sourceDeclared'),
  ]);

  return (
    <div
      className="absolute pointer-events-none rounded-lg border border-surface-border bg-bg-base/95 px-3 py-row text-xs text-text-primary shadow-lg z-50"
      style={{ transform: `translate(-50%, calc(-100% - 12px)) translate(${x}px, ${y}px)` }}
    >
      <div className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <span className="text-text-muted">{k}</span>
            <span className="font-medium text-text-primary">{v}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

function formatVlans(vlans: number[]): string {
  const [firstVlan, ...restVlans] = [...vlans].sort((a, b) => a - b);
  if (firstVlan === undefined) {
    return '';
  }
  if (restVlans.length === 0) {
    return `VLAN ${firstVlan}`;
  }

  const runs: string[] = [];
  let start = firstVlan;
  let prev = firstVlan;
  for (const v of restVlans) {
    if (v === prev + 1) {
      prev = v;
      continue;
    }
    runs.push(start === prev ? String(start) : `${start}-${prev}`);
    start = v;
    prev = v;
  }
  runs.push(start === prev ? String(start) : `${start}-${prev}`);
  return `VLANs ${runs.join(',')}`;
}

function formatSpeed(speedMbps: string): string {
  const n = Number.parseInt(speedMbps, 10);
  if (!Number.isFinite(n) || n <= 0) return '';
  if (n >= 1000) return `${n / 1000}G`;
  return `${n}M`;
}
