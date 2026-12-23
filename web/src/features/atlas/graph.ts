import {
  forceCenter,
  forceCollide,
  forceLink,
  forceManyBody,
  forceSimulation,
  type SimulationLinkDatum,
  type SimulationNodeDatum,
} from 'd3-force';
import type { ConceptDetail, ConceptSummary } from '@/features/concepts/queries';
import type { SessionSummary } from '@/features/sessions/queries';

export type AtlasNodeKind = 'domain' | 'topic' | 'session';

export interface AtlasNode extends SimulationNodeDatum {
  id: string;
  title: string;
  kind: AtlasNodeKind;
  parentIds: string[];
  multiParent: boolean;
  openDoubts: number;
  x: number;
  y: number;
}

export interface AtlasEdge {
  id: string;
  source: string;
  target: string;
  kind: 'part_of' | 'co_occur' | 'session_link';
  weight: number;
}

export interface AtlasGraph {
  nodes: AtlasNode[];
  edges: AtlasEdge[];
  bounds: { minX: number; maxX: number; minY: number; maxY: number };
}

export interface AtlasLayoutOptions {
  concepts: ConceptSummary[];
  /** 当前选中概念的详情，用于在图谱中点亮真实共同出现连线。 */
  activeConceptDetail?: ConceptDetail;
  /** 可选展开的关联会话（挂载到对应概念周围）。 */
  attachedSessions?: { conceptId: string; sessions: SessionSummary[] };
  /** 用户拖拽后手动固定的节点坐标。 */
  pinnedPositions?: Record<string, { x: number; y: number }>;
  showDomains: boolean;
  showTopics: boolean;
  showSessions: boolean;
}

interface ForceLinkItem extends SimulationLinkDatum<AtlasNode> {
  source: string | AtlasNode;
  target: string | AtlasNode;
  distance: number;
}

/**
 * 基于确定性初始角度与同步力导向迭代构建知识图谱节点与连线。
 * 纯函数实现，不依赖 React 渲染周期，便于直接单元测试与平滑拖拽。
 */
export function buildAtlasGraph(options: AtlasLayoutOptions): AtlasGraph {
  const {
    concepts,
    activeConceptDetail,
    attachedSessions,
    pinnedPositions = {},
    showDomains,
    showTopics,
    showSessions,
  } = options;

  const sortedConcepts = [...concepts].sort((a, b) => a.id.localeCompare(b.id));
  const visibleConcepts = sortedConcepts.filter(
    (c) => (c.level === 'domain' && showDomains) || (c.level === 'topic' && showTopics),
  );
  const visibleConceptIds = new Set(visibleConcepts.map((c) => c.id));

  // 使用黄金角生成确定性初始坐标，避免每次刷新随机跳动
  const goldenAngle = Math.PI * (3 - Math.sqrt(5));
  const nodes: AtlasNode[] = visibleConcepts.map((concept, index) => {
    const pinned = pinnedPositions[concept.id];
    const radius = concept.level === 'domain' ? 140 + index * 12 : 210 + index * 14;
    const angle = index * goldenAngle;
    return {
      id: concept.id,
      title: concept.title,
      kind: concept.level,
      parentIds: concept.parent_ids,
      multiParent: concept.parent_ids.length > 1,
      openDoubts: 0,
      x: pinned?.x ?? Math.cos(angle) * radius,
      y: pinned?.y ?? Math.sin(angle) * radius,
    };
  });

  const edges: AtlasEdge[] = [];
  const forceLinks: ForceLinkItem[] = [];

  for (const concept of visibleConcepts) {
    for (const parentId of concept.parent_ids) {
      if (!visibleConceptIds.has(parentId)) {
        continue;
      }
      edges.push({
        id: `part:${parentId}->${concept.id}`,
        source: parentId,
        target: concept.id,
        kind: 'part_of',
        weight: 1,
      });
      forceLinks.push({
        source: parentId,
        target: concept.id,
        distance: 135,
      });
    }
  }

  // 当选中某个概念且开启学习记录展示时，在其周围挂载该概念的关联会话节点
  if (showSessions && attachedSessions && visibleConceptIds.has(attachedSessions.conceptId)) {
    const anchor = nodes.find((n) => n.id === attachedSessions.conceptId);
    const items = attachedSessions.sessions.slice(0, 12);
    items.forEach((session, idx) => {
      const nodeId = `session:${session.id}`;
      const pinned = pinnedPositions[nodeId];
      const angle = (idx / Math.max(items.length, 1)) * Math.PI * 2;
      const dist = 108;
      nodes.push({
        id: nodeId,
        title: session.title,
        kind: 'session',
        parentIds: [attachedSessions.conceptId],
        multiParent: false,
        openDoubts: session.open_doubts,
        x: pinned?.x ?? (anchor?.x ?? 0) + Math.cos(angle) * dist,
        y: pinned?.y ?? (anchor?.y ?? 0) + Math.sin(angle) * dist,
      });
      edges.push({
        id: `sess:${attachedSessions.conceptId}->${nodeId}`,
        source: attachedSessions.conceptId,
        target: nodeId,
        kind: 'session_link',
        weight: 1,
      });
      forceLinks.push({
        source: attachedSessions.conceptId,
        target: nodeId,
        distance: 105,
      });
    });
  }

  // 仅当存在未固定节点时执行同步力导向计算
  if (nodes.length > 0) {
    for (const node of nodes) {
      const pinned = pinnedPositions[node.id];
      if (pinned) {
        node.fx = pinned.x;
        node.fy = pinned.y;
      }
    }

    const simulation = forceSimulation<AtlasNode>(nodes)
      .force(
        'link',
        forceLink<AtlasNode, ForceLinkItem>(forceLinks)
          .id((d) => d.id)
          .distance((l) => l.distance)
          .strength(0.75),
      )
      .force(
        'charge',
        forceManyBody<AtlasNode>().strength((d) =>
          d.kind === 'domain' ? -520 : d.kind === 'topic' ? -340 : -160,
        ),
      )
      .force('center', forceCenter(0, 0))
      .force(
        'collide',
        forceCollide<AtlasNode>().radius((d) =>
          d.kind === 'domain' ? 62 : d.kind === 'topic' ? 50 : 34,
        ),
      )
      .stop();

    const ticks = Math.min(220, Math.max(90, nodes.length * 4));
    for (let i = 0; i < ticks; i += 1) {
      simulation.tick();
    }

    // 恢复已固定坐标并移除内部 fx/fy 标记
    for (const node of nodes) {
      const pinned = pinnedPositions[node.id];
      if (pinned) {
        node.x = pinned.x;
        node.y = pinned.y;
      }
      node.fx = undefined;
      node.fy = undefined;
    }
  }

  // 叠加当前选中概念的横向共现连线（不参与力导向推挤，保持布局稳定）
  if (activeConceptDetail && visibleConceptIds.has(activeConceptDetail.id)) {
    for (const rel of activeConceptDetail.related) {
      if (!visibleConceptIds.has(rel.id) || rel.id === activeConceptDetail.id) {
        continue;
      }
      edges.push({
        id: `co:${activeConceptDetail.id}<->${rel.id}`,
        source: activeConceptDetail.id,
        target: rel.id,
        kind: 'co_occur',
        weight: rel.count,
      });
    }
  }

  let minX = -240;
  let maxX = 240;
  let minY = -180;
  let maxY = 180;
  if (nodes.length > 0) {
    minX = Math.min(...nodes.map((n) => n.x)) - 90;
    maxX = Math.max(...nodes.map((n) => n.x)) + 90;
    minY = Math.min(...nodes.map((n) => n.y)) - 80;
    maxY = Math.max(...nodes.map((n) => n.y)) + 80;
  }

  return {
    nodes,
    edges,
    bounds: { minX, maxX, minY, maxY },
  };
}

/**
 * 计算当前选中节点的一跳邻接集合，用于画布聚焦与无关节点柔化淡出。
 */
export function computeFocusNodeIds(
  selectedNodeId: string | null,
  edges: AtlasEdge[],
): Set<string> {
  const focus = new Set<string>();
  if (!selectedNodeId) {
    return focus;
  }
  focus.add(selectedNodeId);
  for (const edge of edges) {
    if (edge.source === selectedNodeId) {
      focus.add(edge.target);
    } else if (edge.target === selectedNodeId) {
      focus.add(edge.source);
    }
  }
  return focus;
}
