import {
  ChevronDown,
  ChevronFirst,
  ChevronLast,
  ChevronsDownUp,
  ChevronsUpDown,
  ChevronUp,
  Paintbrush,
  Palette,
} from 'lucide-react';
import { type ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { CapturePacket } from '../../api/packet-types';
import { iconSizes } from '../../constants/sizes';
import { useColoringRules } from '../../hooks/useColoringRules';
import { useDisplayFilter } from '../../hooks/useDisplayFilter';
import { useTimeDisplay } from '../../hooks/useTimeDisplay';
import { Button } from '../../shared/Button';
import { cx } from '../../shared/cx';
import { Tooltip } from '../../shared/Tooltip';
import { canFollowStream, getStreamFilter, sourceEndpoint } from '../../utils/conversations';
import {
  ancestorPaths,
  fullTree,
  type NodePath,
  nodeAt,
  nodeKeys,
  pathForByte,
  subtreeKeys,
  type VisibleRow,
  visibleRows,
} from '../../utils/dissection';
import { evaluate } from '../../utils/filter/evaluator';
import { parse } from '../../utils/filter/parser';
import { FILTER_FIELDS, PROTOCOLS } from '../../utils/filter/types';
import { safeGetItem, safeSetItem } from '../../utils/storage';
import { TIME_DISPLAY_MODES, type TimeDisplayMode } from '../../utils/time-display';
import { ColoringRulesPanel } from '../ColoringRulesPanel';
import { StreamView } from '../StreamView';
import { ContextMenu, type MenuGroup } from './ContextMenu';
import { packetMenu, treeMenu } from './captureMenus';
import { DetailTree } from './DetailTree';
import { DisplayFilterBar } from './DisplayFilterBar';
import { HexPane } from './HexPane';
import { PacketTable, ROW_HEIGHT } from './PacketTable';
import { PaneSplitter } from './PaneSplitter';
import { treeKeyAction } from './treeKeys';

interface CaptureWorkspaceProps {
  /** Every retained packet, in capture order. */
  packets: CapturePacket[];
  /** Page-owned controls at the start of the toolbar (pause, clear, save…). */
  toolbar?: ReactNode;
  /** Page-owned facts at the end of the status bar (evictions, interface…). */
  status?: ReactNode;
  /** Shown in place of the panes while there are no packets. */
  empty: ReactNode;
  /** A notice above the panes, e.g. that some trees were not retained. */
  notice?: ReactNode;
  autoScroll?: boolean;
  /** Filter to apply from outside (a conversation chosen elsewhere). */
  externalFilter?: string;
  /** Wireshark's Export Packet Dissections › As JSON, for the displayed packets. */
  exportDisplayed: (packets: CapturePacket[]) => void;
}

interface Selection {
  packetId: string | null;
  path: NodePath | null;
  key: string | null;
}

interface MenuState {
  x: number;
  y: number;
  kind: 'tree' | 'packet';
}

const PANE_STORAGE_KEY = 'niac-capture-panes';
const COLORIZE_STORAGE_KEY = 'niac-capture-colorize';
const DEFAULT_PANES: [number, number] = [45, 30];
const MIN_PANE = 10;

function loadPanes(): [number, number] {
  try {
    const parsed = JSON.parse(safeGetItem(PANE_STORAGE_KEY) ?? '') as unknown;
    if (
      Array.isArray(parsed) &&
      parsed.length === 2 &&
      parsed.every((n) => typeof n === 'number' && n >= MIN_PANE) &&
      parsed[0] + parsed[1] <= 100 - MIN_PANE
    ) {
      return [parsed[0], parsed[1]];
    }
  } catch {
    // An unreadable entry means the defaults.
  }
  return DEFAULT_PANES;
}

function usePhoneLayout(): boolean {
  const query = '(max-width: 639px)';
  const [phone, setPhone] = useState(() => window.matchMedia(query).matches);
  useEffect(() => {
    const media = window.matchMedia(query);
    const update = () => setPhone(media.matches);
    media.addEventListener('change', update);
    return () => media.removeEventListener('change', update);
  }, []);
  return phone;
}

function isTyping(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
  );
}

/**
 * Wireshark's main window for a packet list: display filter, packet list,
 * packet details and packet bytes, one above the other, with a status bar.
 * Both capture surfaces render it — the live stream and an uploaded file — so
 * they look and behave the same; each page supplies its own toolbar controls.
 */
export function CaptureWorkspace({
  packets,
  toolbar,
  status,
  empty,
  notice,
  autoScroll = false,
  externalFilter,
  exportDisplayed,
}: CaptureWorkspaceProps) {
  const { t } = useTranslation('pages');
  const phone = usePhoneLayout();
  const [draft, setDraft] = useState('');
  const [applied, setApplied] = useState('');
  const [selection, setSelection] = useState<Selection>({ packetId: null, path: null, key: null });
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(() => new Set());
  const [menu, setMenu] = useState<MenuState | null>(null);
  const [streamOpen, setStreamOpen] = useState(false);
  const [showColoringRules, setShowColoringRules] = useState(false);
  const [colorize, setColorize] = useState(() => safeGetItem(COLORIZE_STORAGE_KEY) !== 'off');
  const [panes, setPanes] = useState<[number, number]>(loadPanes);
  const { mode: timeMode, setMode: setTimeMode } = useTimeDisplay();
  const { rules, setRules, getRowStyle, resetRules } = useColoringRules();

  const filterRef = useRef<HTMLInputElement>(null);
  const gridRef = useRef<HTMLTableSectionElement>(null);
  const listScrollRef = useRef<HTMLDivElement>(null);
  const treeRef = useRef<HTMLDivElement>(null);
  const panesRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (externalFilter === undefined) return;
    setDraft(externalFilter);
    setApplied(externalFilter);
  }, [externalFilter]);

  const displayed = useDisplayFilter(packets, applied);
  const byNumber = useMemo(() => {
    const map = new Map(packets.map((p) => [p.number, p]));
    return (n: number) => map.get(n);
  }, [packets]);

  const selectedIndex = displayed.findIndex((p) => p.id === selection.packetId);
  const selectedPacket = selectedIndex >= 0 ? displayed[selectedIndex] : undefined;
  const tree = useMemo(() => (selectedPacket ? fullTree(selectedPacket) : []), [selectedPacket]);
  const keys = useMemo(() => nodeKeys(tree), [tree]);
  const rows = useMemo(() => visibleRows(tree, keys, expanded), [tree, keys, expanded]);
  const selectedNode = selection.path ? nodeAt(tree, selection.path) : undefined;
  const highlight: [number, number] | null =
    selectedNode && selectedNode.end > selectedNode.start
      ? [selectedNode.start, selectedNode.end]
      : null;

  const scrollRowIntoView = useCallback((index: number) => {
    const scroller = listScrollRef.current;
    if (!scroller) return;
    const header = ROW_HEIGHT;
    const top = index * ROW_HEIGHT;
    if (top < scroller.scrollTop) scroller.scrollTop = top;
    else if (top + ROW_HEIGHT + header > scroller.scrollTop + scroller.clientHeight) {
      scroller.scrollTop = top + ROW_HEIGHT + header - scroller.clientHeight;
    }
  }, []);

  const selectPacket = useCallback(
    (packet: CapturePacket | undefined) => {
      if (!packet) return;
      setSelection((current) => {
        // Keep the same field selected on the new packet when it has one,
        // as Wireshark does when stepping through packets of one kind.
        const nextKeys = nodeKeys(fullTree(packet));
        let path: NodePath | null = null;
        for (const [candidate, key] of nextKeys) {
          if (key === current.key) {
            path = candidate;
            break;
          }
        }
        return { packetId: packet.id, path, key: path ? current.key : null };
      });
      const index = displayed.indexOf(packet);
      if (index >= 0) scrollRowIntoView(index);
    },
    [displayed, scrollRowIntoView],
  );

  const selectPath = useCallback(
    (path: NodePath | null) => {
      setSelection((current) => ({
        ...current,
        path,
        key: path ? (keys.get(path) ?? null) : null,
      }));
    },
    [keys],
  );

  const moveSelection = useCallback(
    (to: number) => {
      if (displayed.length === 0) return;
      selectPacket(displayed[Math.max(0, Math.min(displayed.length - 1, to))]);
    },
    [displayed, selectPacket],
  );

  const setKeysExpanded = useCallback((targets: string[], open: boolean) => {
    setExpanded((current) => {
      const next = new Set(current);
      for (const key of targets) {
        if (open) next.add(key);
        else next.delete(key);
      }
      return next;
    });
  }, []);

  const expandAll = useCallback(
    () => setKeysExpanded(subtreeKeys(tree, keys, null), true),
    [tree, keys, setKeysExpanded],
  );
  const collapseAll = useCallback(() => setExpanded(new Set()), []);

  const toggleRow = useCallback(
    (row: VisibleRow) => setKeysExpanded([row.key], !row.expanded),
    [setKeysExpanded],
  );

  const conversationStep = useCallback(
    (direction: 1 | -1) => {
      if (!selectedPacket) return;
      const filter = getStreamFilter(selectedPacket);
      if (!filter) return;
      const conversation = parse(filter);
      for (let i = selectedIndex + direction; i >= 0 && i < displayed.length; i += direction) {
        const candidate = displayed[i];
        if (candidate && evaluate(conversation, candidate)) {
          selectPacket(candidate);
          return;
        }
      }
    },
    [displayed, selectPacket, selectedIndex, selectedPacket],
  );

  const followStream = useCallback(() => {
    if (!selectedPacket) return;
    const filter = getStreamFilter(selectedPacket);
    if (!filter) return;
    setDraft(filter);
    setApplied(filter);
    setStreamOpen(true);
  }, [selectedPacket]);

  // Shortcuts that work anywhere on the page, as Wireshark's do in its window.
  useEffect(() => {
    // Ctrl, never Cmd: on macOS Cmd+arrows, Cmd+, and Cmd+. belong to the
    // browser, and Wireshark's own bindings are Ctrl there too.
    const onKey = (event: KeyboardEvent) => {
      const ctrl = event.ctrlKey && !event.metaKey;
      if (document.querySelector('[role="dialog"]')) return;
      if (ctrl && event.key === '/') {
        event.preventDefault();
        filterRef.current?.focus();
        filterRef.current?.select();
        return;
      }
      if (isTyping(event.target) || menu) return;
      if (
        ctrl &&
        event.altKey &&
        event.shiftKey &&
        (event.code === 'KeyT' || event.code === 'KeyU')
      ) {
        event.preventDefault();
        followStream();
      } else if ((ctrl && event.key === 'ArrowDown') || event.key === 'F8') {
        event.preventDefault();
        moveSelection(selectedIndex + 1);
      } else if ((ctrl && event.key === 'ArrowUp') || event.key === 'F7') {
        event.preventDefault();
        moveSelection(selectedIndex < 0 ? 0 : selectedIndex - 1);
      } else if (ctrl && event.key === '.') {
        event.preventDefault();
        conversationStep(1);
      } else if (ctrl && event.key === ',') {
        event.preventDefault();
        conversationStep(-1);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [conversationStep, followStream, menu, moveSelection, selectedIndex]);

  const onListKey = (event: React.KeyboardEvent) => {
    const ctrl = event.ctrlKey && !event.metaKey;
    const page = Math.max(
      1,
      Math.floor((listScrollRef.current?.clientHeight ?? 0) / ROW_HEIGHT) - 1,
    );
    const moves: Record<string, number | undefined> = {
      ArrowDown: selectedIndex + 1,
      ArrowUp: selectedIndex < 0 ? 0 : selectedIndex - 1,
      PageDown: selectedIndex + page,
      PageUp: selectedIndex - page,
      Home: 0,
      End: displayed.length - 1,
    };
    if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && ctrl) return;
    const target = moves[event.key];
    if (target !== undefined) {
      event.preventDefault();
      moveSelection(target);
    } else if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
      event.preventDefault();
      openMenuAtSelection('packet');
    } else if (event.key === 'Enter') {
      event.preventDefault();
      treeRef.current?.focus();
      if (!selection.path && rows[0]) selectPath(rows[0].path);
    }
  };

  const onTreeKey = (event: React.KeyboardEvent) => {
    const action = treeKeyAction(
      { key: event.key, ctrl: event.ctrlKey && !event.metaKey, shift: event.shiftKey },
      rows,
      selection.path,
    );
    if (!action) return;
    event.preventDefault();
    if (action.type === 'select') selectPath(action.path);
    else if (action.type === 'toggle') toggleRow(action.row);
    else if (action.type === 'subtree') {
      setKeysExpanded(subtreeKeys(tree, keys, action.path), action.open);
    } else if (action.type === 'all') {
      if (action.open) expandAll();
      else collapseAll();
    } else openMenuAtSelection('tree');
  };

  const openMenuAtSelection = (kind: MenuState['kind']) => {
    const anchor =
      kind === 'tree'
        ? treeRef.current?.querySelector('[aria-selected="true"]')
        : gridRef.current?.querySelector('[aria-selected="true"]');
    const rect = anchor?.getBoundingClientRect();
    if (rect) setMenu({ kind, x: rect.left + 24, y: rect.bottom });
  };

  const closeMenu = useCallback(() => {
    setMenu((current) => {
      if (current) {
        (current.kind === 'tree' ? treeRef.current : gridRef.current)
          ?.querySelector<HTMLElement>('[tabindex="0"]')
          ?.focus();
      }
      return null;
    });
  }, []);

  const applyFilter = (text: string, apply: boolean) => {
    setDraft(text);
    if (apply) setApplied(text);
    else requestAnimationFrame(() => filterRef.current?.focus());
  };

  const copy = (text: string) => {
    void navigator.clipboard?.writeText(text);
  };

  const menuGroups = (): MenuGroup[] => {
    const actions = { setFilter: applyFilter, copy };
    if (menu?.kind === 'packet') {
      return selectedPacket ? packetMenu(t, selectedPacket, { ...actions, followStream }) : [];
    }
    const path = selection.path;
    return treeMenu(t, selectedNode, draft.trim(), {
      ...actions,
      expandSubtree: (open) => path && setKeysExpanded(subtreeKeys(tree, keys, path), open),
      expandAll,
      collapseAll,
    });
  };

  const selectedFieldStatus = (() => {
    if (!selectedNode) return '';
    const field = selectedNode.field;
    const name = field ? (FILTER_FIELDS[field] ?? PROTOCOLS[field]) : undefined;
    const size = selectedNode.end - selectedNode.start;
    const bytes = size > 0 ? `, ${t('capture.status.bytes', { count: size })}` : '';
    return field
      ? `${name ?? selectedNode.label} (${field})${bytes}`
      : `${selectedNode.label}${bytes}`;
  })();

  const percent =
    packets.length > 0 ? ((displayed.length / packets.length) * 100).toFixed(1) : '0.0';
  const followable = canFollowStream(selectedPacket);
  const toolButton = (label: string, icon: ReactNode, onClick: () => void, disabled = false) => (
    <Tooltip text={label}>
      <Button
        variant="ghost"
        size="sm"
        iconOnly
        icon={icon}
        aria-label={label}
        onClick={onClick}
        disabled={disabled}
      />
    </Tooltip>
  );

  const listPane = (
    <PacketTable
      packets={displayed}
      byNumber={byNumber}
      selectedId={selectedPacket?.id ?? null}
      onSelect={selectPacket}
      onContextMenu={(_, x, y) => setMenu({ kind: 'packet', x, y })}
      rowStyle={(packet) => (colorize ? getRowStyle(packet) : undefined)}
      timeMode={timeMode}
      autoScroll={autoScroll}
      scrollRef={listScrollRef}
      gridRef={gridRef}
      onKeyDown={onListKey}
      emptyText={t('capture.list.noMatch')}
    />
  );
  const treePane = (
    <DetailTree
      rows={rows}
      selectedPath={selection.path}
      onSelect={selectPath}
      onToggle={toggleRow}
      onContextMenu={(_, x, y) => setMenu({ kind: 'tree', x, y })}
      onKeyDown={onTreeKey}
      treeRef={treeRef}
      emptyText={t('capture.tree.empty')}
    />
  );
  const bytesPane = (
    <HexPane
      rawData={selectedPacket?.rawData ?? ''}
      frameLength={selectedPacket?.length ?? 0}
      highlight={highlight}
      bytesPerRow={phone ? 8 : 16}
      onByteClick={(offset) => {
        const path = pathForByte(tree, offset);
        if (!path) return;
        setKeysExpanded(
          ancestorPaths(path).flatMap((p) => keys.get(p) ?? []),
          true,
        );
        selectPath(path);
      }}
      emptyText={t('capture.bytes.empty')}
    />
  );

  return (
    <div className="flex flex-col gap-2" data-testid="capture-workspace">
      <div
        className="flex flex-wrap items-center gap-1 rounded border border-surface-border bg-surface-raised px-1 py-1"
        role="toolbar"
        aria-label={t('capture.toolbar.label')}
      >
        {toolbar}
        {toolbar && <span className="mx-1 h-5 w-px bg-surface-border" aria-hidden="true" />}
        {toolButton(
          t('capture.toolbar.first'),
          <ChevronFirst className={iconSizes.md} />,
          () => moveSelection(0),
          displayed.length === 0,
        )}
        {toolButton(
          t('capture.toolbar.previous'),
          <ChevronUp className={iconSizes.md} />,
          () => moveSelection(selectedIndex - 1),
          selectedIndex <= 0,
        )}
        {toolButton(
          t('capture.toolbar.next'),
          <ChevronDown className={iconSizes.md} />,
          () => moveSelection(selectedIndex + 1),
          displayed.length === 0 || selectedIndex >= displayed.length - 1,
        )}
        {toolButton(
          t('capture.toolbar.last'),
          <ChevronLast className={iconSizes.md} />,
          () => moveSelection(displayed.length - 1),
          displayed.length === 0,
        )}
        <span className="mx-1 h-5 w-px bg-surface-border" aria-hidden="true" />
        {toolButton(
          t('capture.toolbar.expandAll'),
          <ChevronsUpDown className={iconSizes.md} />,
          expandAll,
          !selectedPacket,
        )}
        {toolButton(
          t('capture.toolbar.collapseAll'),
          <ChevronsDownUp className={iconSizes.md} />,
          collapseAll,
          !selectedPacket,
        )}
        <span className="mx-1 h-5 w-px bg-surface-border" aria-hidden="true" />
        <Tooltip text={t('capture.toolbar.colorize')}>
          <Button
            variant="ghost"
            size="sm"
            iconOnly
            icon={<Paintbrush className={cx(iconSizes.md, colorize && 'text-brand-primary')} />}
            aria-label={t('capture.toolbar.colorize')}
            aria-pressed={colorize}
            onClick={() => {
              setColorize(!colorize);
              safeSetItem(COLORIZE_STORAGE_KEY, colorize ? 'off' : 'on');
            }}
          />
        </Tooltip>
        {toolButton(t('capture.toolbar.coloringRules'), <Palette className={iconSizes.md} />, () =>
          setShowColoringRules(true),
        )}
        <Tooltip text={t('capture.toolbar.followTitle')}>
          <Button variant="ghost" size="sm" onClick={followStream} disabled={!followable}>
            {t('capture.toolbar.follow')}
          </Button>
        </Tooltip>
        <Tooltip text={t('capture.toolbar.exportTitle')}>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => exportDisplayed(displayed)}
            disabled={displayed.length === 0}
          >
            {t('capture.toolbar.export')}
          </Button>
        </Tooltip>
        <label className="ml-auto flex items-center gap-1 text-xs text-text-muted">
          <span>{t('capture.toolbar.timeFormat')}</span>
          <select
            value={timeMode}
            onChange={(event) => setTimeMode(event.target.value as TimeDisplayMode)}
            className="rounded border border-surface-border bg-surface-raised px-1 py-0.5 text-xs text-text-primary"
            data-testid="time-format"
          >
            {TIME_DISPLAY_MODES.map((mode) => (
              <option key={mode} value={mode}>
                {t(`capture.time.${mode}`)}
              </option>
            ))}
          </select>
        </label>
      </div>

      <DisplayFilterBar
        draft={draft}
        applied={applied}
        onDraftChange={setDraft}
        onApply={setApplied}
        inputRef={filterRef}
      />

      {notice}

      {packets.length === 0 ? (
        <div className="rounded border border-surface-border bg-surface-raised">{empty}</div>
      ) : phone ? (
        <div className="flex flex-col gap-2">
          <section
            aria-label={t('capture.panes.list')}
            className="h-80 rounded border border-surface-border bg-surface-raised"
          >
            {listPane}
          </section>
          <section
            aria-label={t('capture.panes.details')}
            className="h-72 rounded border border-surface-border bg-surface-raised"
          >
            {treePane}
          </section>
          <section
            aria-label={t('capture.panes.bytes')}
            className="h-60 rounded border border-surface-border bg-surface-raised"
          >
            {bytesPane}
          </section>
        </div>
      ) : (
        <div
          ref={panesRef}
          className="flex h-[72vh] min-h-[30rem] flex-col overflow-hidden rounded border border-surface-border bg-surface-raised"
        >
          <section
            aria-label={t('capture.panes.list')}
            style={{ height: `${panes[0]}%` }}
            className="min-h-0"
          >
            {listPane}
          </section>
          <PaneSplitter
            label={t('capture.panes.resizeList')}
            value={panes[0]}
            min={MIN_PANE}
            max={100 - panes[1] - MIN_PANE}
            containerHeight={() => panesRef.current?.clientHeight ?? 0}
            onChange={(value) => {
              const next: [number, number] = [value, panes[1]];
              setPanes(next);
              safeSetItem(PANE_STORAGE_KEY, JSON.stringify(next));
            }}
          />
          <section
            aria-label={t('capture.panes.details')}
            style={{ height: `${panes[1]}%` }}
            className="min-h-0"
          >
            {treePane}
          </section>
          <PaneSplitter
            label={t('capture.panes.resizeDetails')}
            value={panes[1]}
            min={MIN_PANE}
            max={100 - panes[0] - MIN_PANE}
            containerHeight={() => panesRef.current?.clientHeight ?? 0}
            onChange={(value) => {
              const next: [number, number] = [panes[0], value];
              setPanes(next);
              safeSetItem(PANE_STORAGE_KEY, JSON.stringify(next));
            }}
          />
          <section aria-label={t('capture.panes.bytes')} className="min-h-0 flex-1">
            {bytesPane}
          </section>
        </div>
      )}

      <div
        className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded border border-surface-border bg-surface-raised px-2 py-1 text-xs text-text-muted"
        data-testid="capture-status-bar"
      >
        <span className="min-w-0 flex-1 truncate font-mono" data-testid="capture-status-field">
          {selectedFieldStatus}
        </span>
        <span data-testid="capture-status-counts">
          {t('capture.status.counts', {
            packets: packets.length,
            displayed: displayed.length,
            percent,
          })}
        </span>
        {status}
      </div>

      {menu && (
        <ContextMenu
          x={menu.x}
          y={menu.y}
          label={menu.kind === 'tree' ? t('capture.menu.treeLabel') : t('capture.menu.packetLabel')}
          groups={menuGroups()}
          onClose={closeMenu}
        />
      )}

      {showColoringRules && (
        <ColoringRulesPanel
          rules={rules}
          onRulesChange={setRules}
          onReset={resetRules}
          onClose={() => setShowColoringRules(false)}
        />
      )}

      {streamOpen && selectedPacket && (
        <StreamView
          packets={displayed}
          clientEndpoint={sourceEndpoint(selectedPacket) ?? ''}
          onClose={() => setStreamOpen(false)}
        />
      )}
    </div>
  );
}
