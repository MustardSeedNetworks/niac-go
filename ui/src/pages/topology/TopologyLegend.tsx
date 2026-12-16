/**
 * Topology Legend Component
 *
 * Documents every visual encoding the topology graph actually renders:
 * device type icons/colors, node status dots, edge speed colors, the
 * discovered-vs-declared line style, utilization color/width tiers,
 * arrowhead directionality, and the neighborhood-focus dimming
 * behavior. Kept in sync with the rendering logic in DeviceNode.tsx,
 * TrunkEdge.tsx, and the topology-map package's layout — when one of those changes a visual
 * encoding, this legend needs the matching update.
 */

import {
  getTopologyDeviceColor,
  normalizeDeviceType,
  UTILIZATION_CRITICAL_COLOR,
  UTILIZATION_HIGH_COLOR,
} from '@mustardseednetworks/topology-map';
import { getTopologyDeviceIcon } from '@mustardseednetworks/topology-map/react';
import { Eye, EyeOff } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { DEVICE_TYPES as SCHEMA_DEVICE_TYPES } from '../../components/device-editor/generated/sections.generated';
import { useDeviceTypeLabels } from '../../hooks/useDeviceTypeLabels';

interface TopologyLegendProps {
  show: boolean;
  onToggle: () => void;
}

// Every type an author can write, from the generated schema vocabulary, so a
// new device type appears here without anyone remembering to add it. `ap` is
// the same device as `access-point` and would draw a duplicate row.
const LEGEND_DEVICE_TYPES: readonly string[] = SCHEMA_DEVICE_TYPES.filter((type) => type !== 'ap');

// Matches DeviceNode.tsx's statusColor map (bg-status-success /
// bg-bg-muted / bg-status-warning) — kept as CSS custom properties so
// the legend swatches track the same theme tokens as the live dots.
// Matches the topology-map package's linkSpeedColors / getEdgeColor.
const LINK_SPEEDS = [
  { label: '100M', color: 'var(--color-link-100m)' },
  { label: '1G', color: 'var(--color-link-1g)' },
  { label: '10G', color: 'var(--color-link-10g)' },
  { label: 'Trunk/LAG', color: 'var(--color-link-trunk)' },
];

// Matches the topology-map package's utilizationStyle buckets (25-59 % keeps the
// base color; only the amber/red tiers are visually distinct enough
// to document).
const UTILIZATION_TIERS = [
  { color: UTILIZATION_HIGH_COLOR, labelKey: 'utilizationHigh' },
  { color: UTILIZATION_CRITICAL_COLOR, labelKey: 'utilizationCritical' },
] as const;

/**
 * TopologyLegend documents device types, node status, link speeds,
 * and the discovered/declared + utilization + direction edge
 * encodings. Can be collapsed to save space on the canvas.
 */
export function TopologyLegend({ show, onToggle }: TopologyLegendProps) {
  const { t } = useTranslation('pages');
  const deviceTypeLabels = useDeviceTypeLabels();
  if (!show) {
    return (
      <button
        type="button"
        onClick={onToggle}
        className="flex items-center gap-compact px-3 py-row rounded-lg bg-bg-elevated/90 border border-surface-border text-sm text-text-secondary hover:bg-bg-elevated/90 transition-colors"
      >
        <Eye className="w-4 h-4" />
        {t('topology.legend.showLegend')}
      </button>
    );
  }

  return (
    <div className="bg-bg-elevated/95 backdrop-blur-sm border border-surface-border rounded-xl pad min-w-[200px]">
      <div className="flex-between mb-heading">
        <span className="text-sm font-semibold text-text-primary">
          {t('topology.legend.legendHeading')}
        </span>
        <button
          type="button"
          onClick={onToggle}
          aria-label={t('topology.legend.hideLegend')}
          className="text-text-muted hover:text-text-primary"
        >
          <EyeOff className="w-4 h-4" />
        </button>
      </div>

      <div className="stack-lg">
        {/* Nodes */}
        <div>
          <div className="text-[11px] font-semibold text-text-primary uppercase tracking-wide mb-2">
            {t('topology.legend.nodesHeading')}
          </div>
          <div className="stack-sm">
            {/* Device Types */}
            <div>
              <div className="text-xs text-text-muted uppercase tracking-wide mb-2">
                {t('topology.legend.deviceTypesHeading')}
              </div>
              <div className="space-y-1.5">
                {LEGEND_DEVICE_TYPES.map((type) => {
                  const Icon = getTopologyDeviceIcon(type);
                  const color = getTopologyDeviceColor(type);
                  return (
                    <div key={type} className="flex items-center gap-compact">
                      <div className="w-4 h-4 flex-center">
                        <Icon className="w-4 h-4 text-current" />
                      </div>
                      <span className="text-xs text-text-secondary">
                        {deviceTypeLabels[normalizeDeviceType(type)]}
                      </span>
                      <div
                        className="w-2 h-2 rounded-full ml-auto"
                        style={{ backgroundColor: color }}
                      />
                    </div>
                  );
                })}
              </div>
            </div>

            {/* Focus / dimming hint */}
            <p className="text-xs text-text-muted">{t('topology.legend.focusHint')}</p>
          </div>
        </div>

        {/* Edges */}
        <div>
          <div className="text-[11px] font-semibold text-text-primary uppercase tracking-wide mb-2">
            {t('topology.legend.edgesHeading')}
          </div>
          <div className="stack-sm">
            {/* Link Speeds */}
            <div>
              <div className="text-xs text-text-muted uppercase tracking-wide mb-2">
                {t('topology.legend.linkSpeedsHeading')}
              </div>
              <div className="space-y-1.5">
                {LINK_SPEEDS.map(({ label, color }) => (
                  <div key={label} className="flex items-center gap-compact">
                    <div className="w-6 h-0.5 rounded" style={{ backgroundColor: color }} />
                    <span className="text-xs text-text-secondary">{label}</span>
                  </div>
                ))}
              </div>
            </div>

            {/* Utilization color/width tiers */}
            <div>
              <div className="text-xs text-text-muted uppercase tracking-wide mb-2">
                {t('topology.legend.utilizationHeading')}
              </div>
              <div className="space-y-1.5">
                {UTILIZATION_TIERS.map(({ color, labelKey }) => (
                  <div key={labelKey} className="flex items-center gap-compact">
                    <div className="w-6 h-1 rounded" style={{ backgroundColor: color }} />
                    <span className="text-xs text-text-secondary">
                      {t(`topology.legend.${labelKey}`)}
                    </span>
                  </div>
                ))}
              </div>
            </div>

            {/* Line style: discovered (dashed) vs declared (solid) */}
            <div>
              <div className="text-xs text-text-muted uppercase tracking-wide mb-2">
                {t('topology.legend.lineStyleHeading')}
              </div>
              <div className="space-y-1.5">
                <div className="flex items-center gap-compact">
                  <div className="w-6 h-0.5 rounded bg-text-secondary" />
                  <span className="text-xs text-text-secondary">
                    {t('topology.legend.lineStyleDeclared')}
                  </span>
                </div>
                <div className="flex items-center gap-compact">
                  <svg
                    className="w-6 h-0.5 text-text-secondary"
                    aria-hidden="true"
                    role="presentation"
                    viewBox="0 0 24 2"
                  >
                    <line
                      x1="0"
                      y1="1"
                      x2="24"
                      y2="1"
                      stroke="currentColor"
                      strokeWidth="2"
                      strokeDasharray="4 3"
                    />
                  </svg>
                  <span className="text-xs text-text-secondary">
                    {t('topology.legend.lineStyleDiscovered')}
                  </span>
                </div>
              </div>
            </div>

            {/* Direction: single vs double arrowheads */}
            <div>
              <div className="text-xs text-text-muted uppercase tracking-wide mb-2">
                {t('topology.legend.directionHeading')}
              </div>
              <div className="space-y-1.5">
                <div className="flex items-center gap-compact">
                  <span aria-hidden="true" className="text-xs text-text-secondary w-6">
                    &rarr;
                  </span>
                  <span className="text-xs text-text-secondary">
                    {t('topology.legend.directionSingle')}
                  </span>
                </div>
                <div className="flex items-center gap-compact">
                  <span aria-hidden="true" className="text-xs text-text-secondary w-6">
                    &harr;
                  </span>
                  <span className="text-xs text-text-secondary">
                    {t('topology.legend.directionDouble')}
                  </span>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
