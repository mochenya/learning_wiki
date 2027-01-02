import { useQuery } from '@tanstack/react-query';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { Compass, Minus, Plus, RotateCcw } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { getErrorMessage } from '@/api/problem';
import { ErrorNotice } from '@/components/ui/feedback';
import {
  buildConceptTitleMap,
  conceptDetailQueryOptions,
  conceptTreeQueryOptions,
  type ConceptSummary,
} from '@/features/concepts/queries';
import { conceptSessionsQueryOptions } from '@/features/sessions/queries';
import { cn } from '@/lib/cn';
import { AtlasCanvas, type ViewportTransform } from './AtlasCanvas';
import { AtlasDrawer } from './AtlasDrawer';
import { applyPinnedPositions, buildAtlasGraph, type AtlasBounds, type AtlasPoint } from './graph';

// 保持稳定空数组引用，避免树数据未就绪时触发依赖 concepts 的 useMemo 重复计算。
const EMPTY_CONCEPTS: ConceptSummary[] = [];

/** 详情抽屉展开时自动居中需预留的右侧宽度（420px 抽屉 + 外边距）。 */
const DRAWER_RESERVED_WIDTH_PX = 444;
/** 容器宽度达到该阈值时自动居中避让右侧抽屉，窄屏下由抽屉覆盖画布。 */
const DRAWER_AVOIDANCE_MIN_WIDTH_PX = 900;
const MIN_ZOOM_SCALE = 0.35;
const MAX_ZOOM_SCALE = 2.2;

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
  const [pinnedPositions, setPinnedPositions] = useState<Record<string, AtlasPoint>>({});
  const [viewport, setViewport] = useState<ViewportTransform>({ x: 0, y: 0, scale: 1 });

  const containerRef = useRef<HTMLDivElement | null>(null);
  const hasAutoFittedRef = useRef(false);
  const pendingResetFitRef = useRef(false);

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

  const activeConceptQuery = useQuery(conceptDetailQueryOptions(activeConceptId));
  const attachedSessionsQuery = useQuery({
    ...conceptSessionsQueryOptions(activeConceptId),
    enabled: showSessions && activeConceptId.length > 0,
  });

  const conceptTitleMap = useMemo(() => buildConceptTitleMap(concepts), [concepts]);

  const baseGraph = useMemo(
    () =>
      buildAtlasGraph({
        concepts,
        activeConceptDetail: activeConceptQuery.data,
        attachedSessions:
          showSessions && activeConceptId && attachedSessionsQuery.data
            ? { conceptId: activeConceptId, sessions: attachedSessionsQuery.data.items }
            : undefined,
        showDomains,
        showTopics,
        showSessions,
      }),
    [
      concepts,
      activeConceptQuery.data,
      showSessions,
      activeConceptId,
      attachedSessionsQuery.data,
      showDomains,
      showTopics,
    ],
  );

  const graph = useMemo(
    () => applyPinnedPositions(baseGraph, pinnedPositions),
    [baseGraph, pinnedPositions],
  );

  const selectedGraphNodeId = useMemo(() => {
    if (!selectedId) {
      return null;
    }
    return selectedKind === 'session' ? `session:${selectedId}` : selectedId;
  }, [selectedId, selectedKind]);

  const drawerOpen = Boolean(selectedId && selectedKind);

  const fitViewportToBounds = useCallback((bounds: AtlasBounds, withDrawer: boolean) => {
    const el = containerRef.current;
    if (!el) {
      return;
    }
    const width = el.clientWidth || 800;
    const height = el.clientHeight || 600;
    const reservedRight =
      withDrawer && width >= DRAWER_AVOIDANCE_MIN_WIDTH_PX ? DRAWER_RESERVED_WIDTH_PX : 0;
    const usableWidth = Math.max(320, width - reservedRight);
    const contentW = Math.max(260, bounds.maxX - bounds.minX);
    const contentH = Math.max(220, bounds.maxY - bounds.minY);
    const scale = Math.min(
      1.15,
      Math.max(0.45, Math.min((usableWidth - 72) / contentW, (height - 120) / contentH)),
    );
    const centerX = (bounds.minX + bounds.maxX) / 2;
    const centerY = (bounds.minY + bounds.maxY) / 2;
    setViewport({
      x: usableWidth / 2 - centerX * scale,
      y: height / 2 - centerY * scale,
      scale,
    });
  }, []);

  useEffect(() => {
    if (graph.nodes.length === 0) {
      return;
    }
    if (!hasAutoFittedRef.current) {
      hasAutoFittedRef.current = true;
      fitViewportToBounds(graph.bounds, drawerOpen);
      return;
    }
    if (pendingResetFitRef.current && !activeConceptId) {
      pendingResetFitRef.current = false;
      fitViewportToBounds(baseGraph.bounds, false);
    }
  }, [
    activeConceptId,
    baseGraph.bounds,
    drawerOpen,
    fitViewportToBounds,
    graph.bounds,
    graph.nodes.length,
  ]);

  const selectConcept = useCallback(
    (conceptId: string) => {
      pendingResetFitRef.current = false;
      void navigate({
        to: '/',
        search: { node: conceptId, kind: 'concept' },
        replace: false,
      });
    },
    [navigate],
  );

  const selectSession = useCallback(
    (sessionId: string) => {
      pendingResetFitRef.current = false;
      void navigate({
        to: '/',
        search: { node: sessionId, kind: 'session' },
        replace: false,
      });
    },
    [navigate],
  );

  const clearSelection = useCallback(() => {
    void navigate({ to: '/', search: {}, replace: false });
  }, [navigate]);

  const handlePan = useCallback((nextX: number, nextY: number) => {
    setViewport((prev) => ({ ...prev, x: nextX, y: nextY }));
  }, []);

  const handlePinNode = useCallback((nodeId: string, position: AtlasPoint) => {
    setPinnedPositions((prev) => ({
      ...prev,
      [nodeId]: position,
    }));
  }, []);

  const zoomAt = useCallback((clientX: number, clientY: number, factor: number) => {
    const el = containerRef.current;
    if (!el) {
      return;
    }
    const rect = el.getBoundingClientRect();
    const anchorX = clientX - rect.left;
    const anchorY = clientY - rect.top;
    setViewport((prev) => {
      const nextScale = Math.min(MAX_ZOOM_SCALE, Math.max(MIN_ZOOM_SCALE, prev.scale * factor));
      const worldX = (anchorX - prev.x) / prev.scale;
      const worldY = (anchorY - prev.y) / prev.scale;
      return {
        scale: nextScale,
        x: anchorX - worldX * nextScale,
        y: anchorY - worldY * nextScale,
      };
    });
  }, []);

  const zoomBy = (factor: number) => {
    const el = containerRef.current;
    if (!el) {
      return;
    }
    const rect = el.getBoundingClientRect();
    zoomAt(rect.left + rect.width / 2, rect.top + rect.height / 2, factor);
  };

  const handleResetView = () => {
    setPinnedPositions({});
    if (selectedId) {
      clearSelection();
    }
    if (showSessions && activeConceptId) {
      // 清除选中态后会卸下挂载会话节点，待无会话底图重算完成后再居中适配。
      pendingResetFitRef.current = true;
      return;
    }
    fitViewportToBounds(baseGraph.bounds, false);
  };

  return (
    <div ref={containerRef} className="bg-archival-dots relative h-full w-full overflow-hidden">
      <div className="atlas-ambient pointer-events-none absolute inset-0" aria-hidden="true" />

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

      {treeQuery.isLoading ? (
        <div className="flex h-full items-center justify-center text-sm text-ink-muted">
          正在加载知识图谱...
        </div>
      ) : treeQuery.error ? (
        <div className="flex h-full items-center justify-center p-6">
          <ErrorNotice
            message={getErrorMessage(treeQuery.error, '加载知识图谱失败')}
            className="max-w-md bg-rust-tint/75 shadow-sm backdrop-blur-sm"
          />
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
      ) : (
        <AtlasCanvas
          graph={graph}
          selectedNodeId={selectedGraphNodeId}
          viewport={viewport}
          onPan={handlePan}
          onPinNode={handlePinNode}
          onZoomAt={zoomAt}
          onSelectConcept={selectConcept}
          onSelectSession={selectSession}
        />
      )}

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

      {selectedId && selectedKind ? (
        <AtlasDrawer
          kind={selectedKind}
          nodeId={selectedId}
          concept={activeConceptQuery.data}
          conceptLoading={activeConceptQuery.isLoading}
          conceptError={activeConceptQuery.error}
          conceptTitleMap={conceptTitleMap}
          onSelectConcept={selectConcept}
          onSelectSession={selectSession}
          onClose={clearSelection}
        />
      ) : null}
    </div>
  );
}
