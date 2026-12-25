import { omitUndefined } from '@/lib/omitUndefined';
import { useQuery } from '@tanstack/react-query';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { Compass, Maximize2, Minus, Plus, RotateCcw, Sparkles, X } from 'lucide-react';
import {
  lazy,
  Suspense,
  useEffect,
  useMemo,
  useRef,
  useState,
  type PointerEvent,
  type WheelEvent,
} from 'react';
import { getErrorMessage } from '@/api/problem';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { ConceptDetailContent } from '@/features/concepts/ConceptDetailContent';
import {
  conceptDetailQueryOptions,
  conceptTreeQueryOptions,
  type ConceptSummary,
} from '@/features/concepts/queries';
import { SessionDetailContent } from '@/features/sessions/SessionDetailContent';
import {
  conceptSessionsQueryOptions,
  sessionDetailQueryOptions,
} from '@/features/sessions/queries';
import { cn } from '@/lib/cn';
import { formatConceptLevel } from '@/lib/format';
import { buildAtlasGraph, computeFocusNodeIds, type AtlasNode } from './graph';

const EMPTY_CONCEPTS: ConceptSummary[] = [];

const Atlas3DView = lazy(async () => {
  const module = await import('./Atlas3DView');
  return { default: module.Atlas3DView };
});

type AtlasViewMode = '2d' | '3d';

const ATLAS_COLORS = {
  pine: 'var(--color-pine)',
  pineForeground: 'var(--color-pine-foreground)',
  paper: 'var(--color-paper)',
  surface: 'var(--color-surface)',
  sage: 'var(--color-sage)',
  sageMuted: 'var(--color-sage-muted)',
  brass: 'var(--color-brass)',
  rust: 'var(--color-rust)',
  ink: 'var(--color-ink)',
  inkMuted: 'var(--color-ink-muted)',
  line: 'var(--color-line-strong)',
  lineDim: 'var(--color-line-dim)',
} as const;

interface ViewportTransform {
  x: number;
  y: number;
  scale: number;
}

/**
 * 知识图谱工作台。
 * 展示领域、专题及按需展开的学习记录节点，支持拖拽、缩放、共现连线点亮与右侧滑出详情抽屉。
 */
export function AtlasPage() {
  const navigate = useNavigate();
  const search = useSearch({ from: '/_shell/' });

  const selectedKind = search.kind;
  const selectedId = search.node;

  const [showDomains, setShowDomains] = useState(true);
  const [showTopics, setShowTopics] = useState(true);
  const [showSessions, setShowSessions] = useState(false);
  const [viewMode, setViewMode] = useState<AtlasViewMode>('2d');
  const [pinnedPositions, setPinnedPositions] = useState<Record<string, { x: number; y: number }>>(
    {},
  );
  const [viewport, setViewport] = useState<ViewportTransform>({ x: 0, y: 0, scale: 1 });
  const [hoveredNodeId, setHoveredNodeId] = useState<string | null>(null);

  const containerRef = useRef<HTMLDivElement | null>(null);
  const hasAutoFittedRef = useRef(false);
  const dragRef = useRef<
    | {
        mode: 'pan';
        startClientX: number;
        startClientY: number;
        origX: number;
        origY: number;
      }
    | {
        mode: 'node';
        nodeId: string;
        nodeKind: AtlasNode['kind'];
        startClientX: number;
        startClientY: number;
        origX: number;
        origY: number;
        moved: boolean;
      }
    | null
  >(null);

  const treeQuery = useQuery(conceptTreeQueryOptions());
  const concepts = treeQuery.data?.items ?? EMPTY_CONCEPTS;
  const conceptStats = useMemo(() => {
    let domains = 0;
    let topics = 0;
    for (const concept of concepts) {
      if (concept.level === 'domain') {
        domains += 1;
      } else {
        topics += 1;
      }
    }
    return { domains, topics };
  }, [concepts]);

  const activeConceptId = selectedKind === 'concept' && selectedId ? selectedId : '';
  const activeSessionId = selectedKind === 'session' && selectedId ? selectedId : '';

  const activeConceptQuery = useQuery(conceptDetailQueryOptions(activeConceptId));
  const activeSessionQuery = useQuery(sessionDetailQueryOptions(activeSessionId));
  const attachedSessionsQuery = useQuery({
    ...conceptSessionsQueryOptions(activeConceptId, 12),
    enabled: showSessions && activeConceptId.length > 0,
  });

  const conceptTitleMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of concepts) {
      map.set(c.id, c.title);
    }
    return map;
  }, [concepts]);

  const graph = useMemo(
    () =>
      buildAtlasGraph(
        omitUndefined({
          concepts,
          activeConceptDetail: activeConceptQuery.data,
          attachedSessions:
            showSessions && activeConceptId && attachedSessionsQuery.data
              ? { conceptId: activeConceptId, sessions: attachedSessionsQuery.data.items }
              : undefined,
          pinnedPositions,
          showDomains,
          showTopics,
          showSessions,
        }),
      ),
    [
      concepts,
      activeConceptQuery.data,
      showSessions,
      activeConceptId,
      attachedSessionsQuery.data,
      pinnedPositions,
      showDomains,
      showTopics,
    ],
  );

  const selectedGraphNodeId = useMemo(() => {
    if (!selectedId) {
      return null;
    }
    return selectedKind === 'session' ? `session:${selectedId}` : selectedId;
  }, [selectedId, selectedKind]);

  const focusNodeIds = useMemo(
    () => computeFocusNodeIds(selectedGraphNodeId ?? hoveredNodeId, graph.edges),
    [selectedGraphNodeId, hoveredNodeId, graph.edges],
  );

  const nodeMap = useMemo(() => {
    const map = new Map<string, AtlasNode>();
    for (const n of graph.nodes) {
      map.set(n.id, n);
    }
    return map;
  }, [graph.nodes]);

  const drawerOpen = Boolean(selectedId);

  // 将图谱居中适配当前可见画布区域（右侧抽屉打开时自动避让抽屉宽度）
  const fitViewportToBounds = (withDrawer = drawerOpen) => {
    const el = containerRef.current;
    if (!el) {
      return;
    }
    const width = el.clientWidth || 800;
    const height = el.clientHeight || 600;
    const reservedRight = withDrawer && width >= 900 ? 444 : 0;
    const usableWidth = Math.max(320, width - reservedRight);
    const contentW = Math.max(260, graph.bounds.maxX - graph.bounds.minX);
    const contentH = Math.max(220, graph.bounds.maxY - graph.bounds.minY);
    const scale = Math.min(
      1.15,
      Math.max(0.45, Math.min((usableWidth - 72) / contentW, (height - 120) / contentH)),
    );
    const centerX = (graph.bounds.minX + graph.bounds.maxX) / 2;
    const centerY = (graph.bounds.minY + graph.bounds.maxY) / 2;
    setViewport({
      x: usableWidth / 2 - centerX * scale,
      y: height / 2 - centerY * scale,
      scale,
    });
  };

  useEffect(() => {
    if (graph.nodes.length > 0 && !hasAutoFittedRef.current) {
      hasAutoFittedRef.current = true;
      fitViewportToBounds(drawerOpen);
    }
  });

  const selectConcept = (conceptId: string) => {
    void navigate({
      to: '/',
      search: { node: conceptId, kind: 'concept' },
      replace: false,
    });
  };

  const selectSession = (sessionId: string) => {
    void navigate({
      to: '/',
      search: { node: sessionId, kind: 'session' },
      replace: false,
    });
  };

  const clearSelection = () => {
    void navigate({ to: '/', search: {}, replace: false });
  };

  const handleCanvasPointerDown = (event: PointerEvent<SVGSVGElement>) => {
    if (event.button !== 0) {
      return;
    }
    event.currentTarget.setPointerCapture(event.pointerId);
    dragRef.current = {
      mode: 'pan',
      startClientX: event.clientX,
      startClientY: event.clientY,
      origX: viewport.x,
      origY: viewport.y,
    };
  };

  const handleNodePointerDown = (event: PointerEvent<SVGGElement>, node: AtlasNode) => {
    if (event.button !== 0) {
      return;
    }
    event.stopPropagation();
    event.currentTarget.setPointerCapture(event.pointerId);
    dragRef.current = {
      mode: 'node',
      nodeId: node.id,
      nodeKind: node.kind,
      startClientX: event.clientX,
      startClientY: event.clientY,
      origX: node.x,
      origY: node.y,
      moved: false,
    };
  };

  const handlePointerMove = (event: PointerEvent<SVGSVGElement>) => {
    const drag = dragRef.current;
    if (!drag) {
      return;
    }
    const dx = event.clientX - drag.startClientX;
    const dy = event.clientY - drag.startClientY;
    if (drag.mode === 'pan') {
      setViewport((prev) => ({ ...prev, x: drag.origX + dx, y: drag.origY + dy }));
      return;
    }
    if (!drag.moved && Math.hypot(dx, dy) > 4) {
      drag.moved = true;
    }
    if (!drag.moved) {
      return;
    }
    const nextX = drag.origX + dx / viewport.scale;
    const nextY = drag.origY + dy / viewport.scale;
    setPinnedPositions((prev) => ({
      ...prev,
      [drag.nodeId]: { x: nextX, y: nextY },
    }));
  };

  const handlePointerUp = () => {
    const drag = dragRef.current;
    dragRef.current = null;
    if (!drag || drag.mode !== 'node' || drag.moved) {
      return;
    }
    if (drag.nodeKind === 'session') {
      selectSession(drag.nodeId.replace(/^session:/, ''));
    } else {
      selectConcept(drag.nodeId);
    }
  };

  const handleWheel = (event: WheelEvent<SVGSVGElement>) => {
    event.preventDefault();
    const el = containerRef.current;
    if (!el) {
      return;
    }
    const rect = el.getBoundingClientRect();
    const pointerX = event.clientX - rect.left;
    const pointerY = event.clientY - rect.top;
    const factor = event.deltaY < 0 ? 1.1 : 0.91;
    setViewport((prev) => {
      const nextScale = Math.min(2.2, Math.max(0.35, prev.scale * factor));
      const worldX = (pointerX - prev.x) / prev.scale;
      const worldY = (pointerY - prev.y) / prev.scale;
      return {
        scale: nextScale,
        x: pointerX - worldX * nextScale,
        y: pointerY - worldY * nextScale,
      };
    });
  };

  const zoomBy = (factor: number) => {
    const el = containerRef.current;
    const cx = (el?.clientWidth ?? 800) / 2;
    const cy = (el?.clientHeight ?? 600) / 2;
    setViewport((prev) => {
      const nextScale = Math.min(2.2, Math.max(0.35, prev.scale * factor));
      const worldX = (cx - prev.x) / prev.scale;
      const worldY = (cy - prev.y) / prev.scale;
      return {
        scale: nextScale,
        x: cx - worldX * nextScale,
        y: cy - worldY * nextScale,
      };
    });
  };

  const handleResetView = () => {
    setPinnedPositions({});
    clearSelection();
    window.requestAnimationFrame(() => fitViewportToBounds(false));
  };

  return (
    <div ref={containerRef} className="bg-archival-dots relative h-full w-full overflow-hidden">
      <div className="atlas-ambient pointer-events-none absolute inset-0" aria-hidden="true" />

      {/* 图谱标题与真实数据摘要 */}
      <div className="pointer-events-none absolute left-14 top-4 z-10 md:left-5">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-brass/50 bg-surface/75 text-brass-ink shadow-sm backdrop-blur-sm">
            <Compass className="h-4 w-4" />
          </span>
          <div>
            <h1 className="font-serif text-xl font-semibold tracking-[-0.01em] text-pine">
              知识图谱
            </h1>
            <p className="mt-0.5 text-xs text-ink-muted">
              点击节点查看详情，拖拽节点可自由调整位置
            </p>
          </div>
        </div>
        <div className="mt-3 flex items-center gap-2 text-[11px] text-ink-muted">
          <span className="rounded-full border border-line bg-surface/70 px-2 py-1 backdrop-blur-sm">
            {conceptStats.domains} 个领域
          </span>
          <span className="rounded-full border border-line bg-surface/70 px-2 py-1 backdrop-blur-sm">
            {conceptStats.topics} 个专题
          </span>
          <span className="rounded-full border border-brass/35 bg-brass-tint/60 px-2 py-1 text-brass-ink backdrop-blur-sm">
            {graph.edges.length} 条关系
          </span>
        </div>
      </div>

      <div className="atlas-control-surface absolute right-4 top-4 z-10 flex items-center gap-1 rounded-[var(--radius-panel)] p-1">
        <span className="px-2 text-[11px] text-ink-muted">呈现</span>
        <button
          type="button"
          aria-pressed={viewMode === '2d'}
          onClick={() => setViewMode('2d')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-[0.65rem] px-2.5 py-1.5 text-xs font-medium transition-[color,background-color,box-shadow] duration-200 cursor-pointer',
            viewMode === '2d'
              ? 'bg-pine text-pine-foreground shadow-sm'
              : 'text-ink-muted hover:bg-paper hover:text-pine',
          )}
        >
          <span className="font-mono text-[10px] opacity-75">2D</span>
          平面
        </button>
        <button
          type="button"
          aria-pressed={viewMode === '3d'}
          onClick={() => setViewMode('3d')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-[0.65rem] px-2.5 py-1.5 text-xs font-medium transition-[color,background-color,box-shadow] duration-200 cursor-pointer',
            viewMode === '3d'
              ? 'bg-pine text-pine-foreground shadow-sm'
              : 'text-ink-muted hover:bg-paper hover:text-pine',
          )}
        >
          <Sparkles className="h-3.5 w-3.5" />
          3D 展示
        </button>
      </div>

      {treeQuery.isLoading ? (
        <div className="flex h-full items-center justify-center text-sm text-ink-muted">
          正在加载知识图谱...
        </div>
      ) : treeQuery.error ? (
        <div className="flex h-full items-center justify-center p-6">
          <div className="max-w-md rounded-[var(--radius-card)] border border-rust/30 bg-rust-tint/75 p-5 text-sm text-rust shadow-sm backdrop-blur-sm">
            {getErrorMessage(treeQuery.error, '加载知识图谱失败')}
          </div>
        </div>
      ) : concepts.length === 0 ? (
        <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
          <div className="rounded-[var(--radius-plate)] border border-line-strong/80 bg-surface/85 px-8 py-7 shadow-[var(--shadow-float)] backdrop-blur-sm">
            <h2 className="font-serif text-xl font-semibold text-pine">还没有知识节点</h2>
            <p className="mt-2 max-w-sm text-sm leading-relaxed text-ink-muted">
              通过 CLI 或 MCP 记录第一条学习内容后，概念节点与关联关系会自动出现在这里。
            </p>
          </div>
        </div>
      ) : viewMode === '3d' ? (
        <Suspense
          fallback={
            <div className="bg-archival-stage flex h-full items-center justify-center text-sm text-stage-deep-ink/80">
              正在展开 3D 星盘...
            </div>
          }
        >
          <Atlas3DView
            graph={graph}
            selectedGraphNodeId={selectedGraphNodeId}
            onSelectConcept={selectConcept}
            onSelectSession={selectSession}
          />
        </Suspense>
      ) : (
        <svg
          className="block h-full w-full cursor-grab select-none active:cursor-grabbing"
          onPointerDown={handleCanvasPointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={handlePointerUp}
          onWheel={handleWheel}
        >
          <defs>
            <filter id="atlas-node-shadow" x="-30%" y="-30%" width="160%" height="160%">
              <feDropShadow
                dx="0"
                dy="3"
                stdDeviation="4"
                floodColor={ATLAS_COLORS.pine}
                floodOpacity="0.12"
              />
            </filter>
          </defs>

          <g transform={`translate(${viewport.x}, ${viewport.y}) scale(${viewport.scale})`}>
            {/* 极淡背景装饰刻度环 */}
            <g opacity="0.2" stroke={ATLAS_COLORS.brass} fill="none">
              <circle cx="0" cy="0" r="220" strokeDasharray="3 8" strokeWidth="1" />
              <circle cx="0" cy="0" r="340" strokeWidth="0.7" />
              <path d="M -14 0 H 14 M 0 -14 V 14" strokeWidth="0.8" />
            </g>

            {/* 连线层 */}
            <g>
              {graph.edges.map((edge, edgeIndex) => {
                const source = nodeMap.get(edge.source);
                const target = nodeMap.get(edge.target);
                if (!source || !target) {
                  return null;
                }
                const dimmed =
                  focusNodeIds.size > 0 &&
                  !(focusNodeIds.has(edge.source) && focusNodeIds.has(edge.target));
                const midX = (source.x + target.x) / 2;
                const midY = (source.y + target.y) / 2 + (edge.kind === 'co_occur' ? 28 : -14);

                if (edge.kind === 'co_occur') {
                  return (
                    <path
                      key={edge.id}
                      d={`M ${source.x} ${source.y} Q ${midX} ${midY} ${target.x} ${target.y}`}
                      fill="none"
                      stroke={ATLAS_COLORS.brass}
                      strokeWidth={Math.min(4, 1.8 + edge.weight * 0.45)}
                      strokeDasharray="6 5"
                      opacity={dimmed ? 0.18 : 0.95}
                      className={dimmed ? undefined : 'atlas-line-draw'}
                      style={{ animationDelay: `${edgeIndex * 18}ms` }}
                    />
                  );
                }
                if (edge.kind === 'session_link') {
                  return (
                    <line
                      key={edge.id}
                      x1={source.x}
                      y1={source.y}
                      x2={target.x}
                      y2={target.y}
                      stroke={ATLAS_COLORS.sageMuted}
                      strokeWidth={1.3}
                      strokeDasharray="2 4"
                      opacity={dimmed ? 0.16 : 0.78}
                      className={dimmed ? undefined : 'atlas-line-draw'}
                      style={{ animationDelay: `${edgeIndex * 18}ms` }}
                    />
                  );
                }
                return (
                  <path
                    key={edge.id}
                    d={`M ${source.x} ${source.y} Q ${midX} ${midY} ${target.x} ${target.y}`}
                    fill="none"
                    stroke={dimmed ? ATLAS_COLORS.lineDim : ATLAS_COLORS.sage}
                    strokeWidth={dimmed ? 1.1 : 1.7}
                    opacity={dimmed ? 0.4 : 0.85}
                    className={dimmed ? undefined : 'atlas-line-draw'}
                    style={{ animationDelay: `${edgeIndex * 18}ms` }}
                  />
                );
              })}
            </g>

            {/* 节点层 */}
            <g>
              {graph.nodes.map((node, nodeIndex) => {
                const isSelected = selectedGraphNodeId === node.id;
                const dimmed = focusNodeIds.size > 0 && !focusNodeIds.has(node.id);
                return (
                  <g
                    key={node.id}
                    transform={`translate(${node.x}, ${node.y})`}
                    opacity={dimmed ? 0.32 : 1}
                    className="cursor-pointer"
                    onPointerEnter={() => setHoveredNodeId(node.id)}
                    onPointerLeave={() => setHoveredNodeId(null)}
                    onPointerDown={(e) => handleNodePointerDown(e, node)}
                  >
                    <g className="atlas-fade-in" style={{ animationDelay: `${nodeIndex * 28}ms` }}>
                      {node.kind === 'domain' ? (
                        <>
                          <circle
                            r={isSelected ? 33 : 29}
                            fill="none"
                            stroke={isSelected ? ATLAS_COLORS.brass : ATLAS_COLORS.sage}
                            strokeWidth={isSelected ? 1.9 : 1.1}
                            strokeDasharray={isSelected ? undefined : '3 4'}
                            className={isSelected ? 'atlas-focus-glow' : undefined}
                          />
                          <circle
                            r={22}
                            fill={ATLAS_COLORS.pine}
                            stroke={ATLAS_COLORS.surface}
                            strokeWidth={2.2}
                            filter="url(#atlas-node-shadow)"
                          />
                          <text
                            y={44}
                            textAnchor="middle"
                            fill={ATLAS_COLORS.ink}
                            fontSize={13.5}
                            fontWeight={600}
                            fontFamily="var(--font-serif)"
                          >
                            {node.title}
                          </text>
                        </>
                      ) : node.kind === 'topic' ? (
                        <>
                          <circle
                            r={isSelected ? 21 : 17.5}
                            fill={isSelected ? ATLAS_COLORS.pine : ATLAS_COLORS.surface}
                            stroke={isSelected ? ATLAS_COLORS.brass : ATLAS_COLORS.sage}
                            strokeWidth={isSelected ? 2.4 : 2}
                            filter="url(#atlas-node-shadow)"
                            className={isSelected ? 'atlas-focus-glow' : undefined}
                          />
                          <circle
                            r={6}
                            fill={isSelected ? ATLAS_COLORS.paper : ATLAS_COLORS.sage}
                          />
                          {node.multiParent ? (
                            <circle
                              cx={13.5}
                              cy={-12.5}
                              r={4.2}
                              fill={ATLAS_COLORS.brass}
                              stroke={ATLAS_COLORS.surface}
                              strokeWidth={1.4}
                            />
                          ) : null}
                          <text
                            y={33}
                            textAnchor="middle"
                            fill={ATLAS_COLORS.ink}
                            fontSize={12.5}
                            fontWeight={500}
                          >
                            {node.title}
                          </text>
                        </>
                      ) : (
                        <>
                          <rect
                            x={-11}
                            y={-11}
                            width={22}
                            height={22}
                            rx={8}
                            fill={isSelected ? ATLAS_COLORS.pine : ATLAS_COLORS.surface}
                            stroke={isSelected ? ATLAS_COLORS.brass : ATLAS_COLORS.pine}
                            strokeWidth={1.6}
                          />
                          {node.openDoubts > 0 ? (
                            <circle
                              cx={9}
                              cy={-9}
                              r={4}
                              fill={ATLAS_COLORS.rust}
                              stroke={ATLAS_COLORS.surface}
                              strokeWidth={1.3}
                            />
                          ) : null}
                          <text
                            y={25}
                            textAnchor="middle"
                            fill={ATLAS_COLORS.inkMuted}
                            fontSize={11}
                          >
                            {node.title.length > 12 ? `${node.title.slice(0, 12)}…` : node.title}
                          </text>
                        </>
                      )}
                    </g>
                  </g>
                );
              })}
            </g>
          </g>
        </svg>
      )}

      {/* 左下角浮动圆角控制栏 */}
      <div className="atlas-control-surface absolute bottom-4 left-4 z-10 flex flex-wrap items-center gap-1.5 rounded-[var(--radius-panel)] px-2 py-1.5">
        <button
          type="button"
          onClick={() => setShowDomains((v) => !v)}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium transition-colors cursor-pointer',
            showDomains
              ? 'border-sage/35 bg-sage-tint text-pine'
              : 'border-transparent text-ink-muted hover:text-pine',
          )}
        >
          <span className="h-2 w-2 rounded-full bg-pine" />
          领域
        </button>
        <button
          type="button"
          onClick={() => setShowTopics((v) => !v)}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium transition-colors cursor-pointer',
            showTopics
              ? 'border-sage/35 bg-sage-tint text-pine'
              : 'border-transparent text-ink-muted hover:text-pine',
          )}
        >
          <span className="h-2 w-2 rounded-full bg-sage" />
          专题
        </button>
        <button
          type="button"
          onClick={() => setShowSessions((v) => !v)}
          title="选中概念时在画布旁展开相关学习记录"
          className={cn(
            'inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium transition-colors cursor-pointer',
            showSessions
              ? 'border-sage/35 bg-sage-tint text-pine'
              : 'border-transparent text-ink-muted hover:text-pine',
          )}
        >
          <span className="h-2 w-2 rounded-[3px] border border-pine bg-surface" />
          学习记录
        </button>
        {viewMode === '2d' ? (
          <>
            <span className="mx-0.5 h-4 w-px bg-line" />
            <button
              type="button"
              onClick={() => zoomBy(1.18)}
              className="inline-flex h-7 w-7 items-center justify-center rounded-full text-ink-muted transition-colors hover:bg-paper hover:text-pine cursor-pointer"
              aria-label="放大"
              title="放大"
            >
              <Plus className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              onClick={() => zoomBy(0.84)}
              className="inline-flex h-7 w-7 items-center justify-center rounded-full text-ink-muted transition-colors hover:bg-paper hover:text-pine cursor-pointer"
              aria-label="缩小"
              title="缩小"
            >
              <Minus className="h-3.5 w-3.5" />
            </button>
          </>
        ) : null}
        <button
          type="button"
          onClick={handleResetView}
          className="inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs text-ink-muted transition-colors hover:bg-paper hover:text-pine cursor-pointer"
          title="重置视图与节点位置"
        >
          <RotateCcw className="h-3 w-3" />
          重置
        </button>
      </div>

      {/* 右下角连线图例（抽屉收起时展示） */}
      {!drawerOpen ? (
        <div className="atlas-control-surface pointer-events-none absolute bottom-5 right-5 hidden items-center gap-4 rounded-[var(--radius-panel)] px-3.5 py-1.5 text-[11px] text-ink-muted lg:flex">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-0.5 w-4 rounded bg-sage" />
            归属关系
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-0.5 w-4 border-t-2 border-dashed border-brass" />
            共同出现
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-brass" />
            多父级专题
          </span>
        </div>
      ) : null}

      {/* 右侧滑出圆角详情抽屉 */}
      <aside
        aria-label="节点详情"
        className={cn(
          'absolute bottom-3.5 right-3.5 top-3.5 z-20 flex w-[420px] max-w-[calc(100%-28px)] flex-col rounded-[var(--radius-card)] border border-line-strong/80 bg-surface shadow-[var(--shadow-panel)] transition-transform duration-300',
          drawerOpen
            ? 'translate-x-0 atlas-drawer-enter'
            : 'pointer-events-none translate-x-[calc(100%+28px)]',
        )}
      >
        <div className="flex items-start justify-between gap-3 border-b border-line px-5 py-4">
          <div className="min-w-0">
            {selectedKind === 'concept' && activeConceptQuery.data ? (
              <>
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge variant={activeConceptQuery.data.level === 'domain' ? 'pine' : 'sage'}>
                    {formatConceptLevel(activeConceptQuery.data.level)}
                  </Badge>
                  {activeConceptQuery.data.parent_ids.length > 1 ? (
                    <Badge variant="brass">归属多个上级</Badge>
                  ) : null}
                </div>
                <h2 className="mt-1.5 font-serif text-xl font-semibold leading-snug text-ink">
                  {activeConceptQuery.data.title}
                </h2>
                <div className="mt-0.5 font-mono text-[11px] text-ink-muted">
                  {activeConceptQuery.data.id}
                </div>
              </>
            ) : selectedKind === 'session' && activeSessionQuery.data ? (
              <>
                <Badge variant="neutral">学习记录</Badge>
                <h2 className="mt-1.5 font-serif text-xl font-semibold leading-snug text-ink">
                  {activeSessionQuery.data.title}
                </h2>
                <div className="mt-0.5 font-mono text-[11px] text-ink-muted">
                  {activeSessionQuery.data.id}
                </div>
              </>
            ) : (
              <div className="h-12 w-48 animate-pulse rounded-xl bg-paper" />
            )}
          </div>

          <div className="flex shrink-0 items-center gap-1">
            {selectedKind === 'concept' && activeConceptId ? (
              <Button variant="ghost" size="icon" asChild title="全屏查看概念">
                <Link to="/concepts/$conceptId" params={{ conceptId: activeConceptId }}>
                  <Maximize2 className="h-4 w-4" />
                </Link>
              </Button>
            ) : selectedKind === 'session' && activeSessionId ? (
              <Button variant="ghost" size="icon" asChild title="全屏查看记录">
                <Link to="/sessions/$sessionId" params={{ sessionId: activeSessionId }}>
                  <Maximize2 className="h-4 w-4" />
                </Link>
              </Button>
            ) : null}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={clearSelection}
              aria-label="关闭详情抽屉"
            >
              <X className="h-4 w-4" />
            </Button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto px-5 py-4">
          {selectedKind === 'concept' ? (
            activeConceptQuery.isLoading ? (
              <div className="space-y-3">
                <div className="h-14 animate-pulse rounded-2xl bg-paper" />
                <div className="h-28 animate-pulse rounded-2xl bg-paper" />
              </div>
            ) : activeConceptQuery.error ? (
              <div className="rounded-2xl border border-rust/30 bg-rust-tint p-4 text-sm text-rust">
                {getErrorMessage(activeConceptQuery.error, '无法加载该概念详情')}
              </div>
            ) : activeConceptQuery.data ? (
              <ConceptDetailContent
                concept={activeConceptQuery.data}
                conceptTitleMap={conceptTitleMap}
                onSelectConcept={selectConcept}
                onSelectSession={selectSession}
              />
            ) : null
          ) : selectedKind === 'session' ? (
            activeSessionQuery.isLoading ? (
              <div className="space-y-3">
                <div className="h-14 animate-pulse rounded-2xl bg-paper" />
                <div className="h-32 animate-pulse rounded-2xl bg-paper" />
              </div>
            ) : activeSessionQuery.error ? (
              <div className="rounded-2xl border border-rust/30 bg-rust-tint p-4 text-sm text-rust">
                {getErrorMessage(activeSessionQuery.error, '无法加载该条学习记录')}
              </div>
            ) : activeSessionQuery.data ? (
              <SessionDetailContent
                session={activeSessionQuery.data}
                onSelectConcept={selectConcept}
              />
            ) : null
          ) : null}
        </div>
      </aside>
    </div>
  );
}
