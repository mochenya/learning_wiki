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

export interface AtlasPoint {
  x: number;
  y: number;
}

export interface AtlasBounds {
  minX: number;
  maxX: number;
  minY: number;
  maxY: number;
}

interface AtlasNodeBase {
  id: string;
  title: string;
  x: number;
  y: number;
}

interface AtlasConceptNodeBase extends AtlasNodeBase {
  parentIds: string[];
  multiParent: boolean;
}

/** 领域概念节点。 */
export interface AtlasDomainNode extends AtlasConceptNodeBase {
  kind: 'domain';
}

/** 专题概念节点。 */
export interface AtlasTopicNode extends AtlasConceptNodeBase {
  kind: 'topic';
}

/** 按需挂载在概念周围的学习记录节点。 */
export interface AtlasSessionNode extends AtlasNodeBase {
  kind: 'session';
  sessionId: string;
  conceptId: string;
  openDoubts: number;
}

export type AtlasNode = AtlasDomainNode | AtlasTopicNode | AtlasSessionNode;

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
  bounds: AtlasBounds;
}

export interface AtlasLayoutOptions {
  concepts: readonly ConceptSummary[];
  /** 当前选中概念的详情，用于在图谱中点亮真实共同出现连线。 */
  activeConceptDetail?: ConceptDetail | undefined;
  /** 可选展开的关联会话（挂载到对应概念周围）。 */
  attachedSessions?: { conceptId: string; sessions: readonly SessionSummary[] } | undefined;
  showDomains: boolean;
  showTopics: boolean;
  showSessions: boolean;
}

interface SimulationNode extends SimulationNodeDatum {
  id: string;
  kind: AtlasNodeKind;
  x: number;
  y: number;
}

interface ForceLinkItem extends SimulationLinkDatum<SimulationNode> {
  source: string | SimulationNode;
  target: string | SimulationNode;
  distance: number;
}

interface ConceptDraft {
  kind: 'domain' | 'topic';
  id: string;
  title: string;
  parentIds: string[];
  multiParent: boolean;
  sim: SimulationNode;
}

interface SessionDraft {
  kind: 'session';
  id: string;
  title: string;
  sessionId: string;
  conceptId: string;
  openDoubts: number;
  sim: SimulationNode;
}

type NodeDraft = ConceptDraft | SessionDraft;

const MAX_ATTACHED_SESSIONS = 12;
const BOUNDS_PADDING_X = 90;
const BOUNDS_PADDING_Y = 80;
const DEFAULT_BOUNDS: AtlasBounds = {
  minX: -240,
  maxX: 240,
  minY: -180,
  maxY: 180,
};

function computeBounds(nodes: readonly AtlasNode[]): AtlasBounds {
  if (nodes.length === 0) {
    return DEFAULT_BOUNDS;
  }
  let minX = Number.POSITIVE_INFINITY;
  let maxX = Number.NEGATIVE_INFINITY;
  let minY = Number.POSITIVE_INFINITY;
  let maxY = Number.NEGATIVE_INFINITY;
  for (const node of nodes) {
    if (node.x < minX) minX = node.x;
    if (node.x > maxX) maxX = node.x;
    if (node.y < minY) minY = node.y;
    if (node.y > maxY) maxY = node.y;
  }
  return {
    minX: minX - BOUNDS_PADDING_X,
    maxX: maxX + BOUNDS_PADDING_X,
    minY: minY - BOUNDS_PADDING_Y,
    maxY: maxY + BOUNDS_PADDING_Y,
  };
}

/**
 * 基于确定性黄金角初值与同步力导向迭代构建知识图谱底图。
 * 拖拽固定坐标由 {@link applyPinnedPositions} 独立叠加，不在此处重跑仿真。
 */
export function buildAtlasGraph(options: AtlasLayoutOptions): AtlasGraph {
  const { concepts, activeConceptDetail, attachedSessions, showDomains, showTopics, showSessions } =
    options;

  const sortedConcepts = [...concepts].sort((a, b) => a.id.localeCompare(b.id));
  const visibleConcepts = sortedConcepts.filter(
    (c) => (c.level === 'domain' && showDomains) || (c.level === 'topic' && showTopics),
  );
  const visibleConceptIds = new Set(visibleConcepts.map((c) => c.id));

  // 使用黄金角生成确定性初始坐标，避免每次刷新随机跳动
  const goldenAngle = Math.PI * (3 - Math.sqrt(5));
  const drafts: NodeDraft[] = [];
  const simNodes: SimulationNode[] = [];
  const simById = new Map<string, SimulationNode>();

  visibleConcepts.forEach((concept, index) => {
    const radius = concept.level === 'domain' ? 140 + index * 12 : 210 + index * 14;
    const angle = index * goldenAngle;
    const sim: SimulationNode = {
      id: concept.id,
      kind: concept.level,
      x: Math.cos(angle) * radius,
      y: Math.sin(angle) * radius,
    };
    simNodes.push(sim);
    simById.set(concept.id, sim);
    drafts.push({
      kind: concept.level,
      id: concept.id,
      title: concept.title,
      parentIds: concept.parent_ids,
      multiParent: concept.parent_ids.length > 1,
      sim,
    });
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
    const anchor = simById.get(attachedSessions.conceptId);
    const items = attachedSessions.sessions.slice(0, MAX_ATTACHED_SESSIONS);
    items.forEach((session, idx) => {
      const nodeId = `session:${session.id}`;
      const angle = (idx / Math.max(items.length, 1)) * Math.PI * 2;
      const dist = 108;
      const sim: SimulationNode = {
        id: nodeId,
        kind: 'session',
        x: (anchor?.x ?? 0) + Math.cos(angle) * dist,
        y: (anchor?.y ?? 0) + Math.sin(angle) * dist,
      };
      simNodes.push(sim);
      drafts.push({
        kind: 'session',
        id: nodeId,
        title: session.title,
        sessionId: session.id,
        conceptId: attachedSessions.conceptId,
        openDoubts: session.open_doubts,
        sim,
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

  // 存在可见节点时同步完成有限步力导向迭代，直接输出稳定底图坐标
  if (simNodes.length > 0) {
    const simulation = forceSimulation<SimulationNode>(simNodes)
      .force(
        'link',
        forceLink<SimulationNode, ForceLinkItem>(forceLinks)
          .id((d) => d.id)
          .distance((l) => l.distance)
          .strength(0.75),
      )
      .force(
        'charge',
        forceManyBody<SimulationNode>().strength((d) =>
          d.kind === 'domain' ? -520 : d.kind === 'topic' ? -340 : -160,
        ),
      )
      .force('center', forceCenter(0, 0))
      .force(
        'collide',
        forceCollide<SimulationNode>().radius((d) =>
          d.kind === 'domain' ? 62 : d.kind === 'topic' ? 50 : 34,
        ),
      )
      .stop();

    const ticks = Math.min(220, Math.max(90, simNodes.length * 4));
    simulation.tick(ticks);
  }

  const nodes: AtlasNode[] = drafts.map((draft): AtlasNode =>
    draft.kind === 'session'
      ? {
          id: draft.id,
          title: draft.title,
          kind: 'session',
          sessionId: draft.sessionId,
          conceptId: draft.conceptId,
          openDoubts: draft.openDoubts,
          x: draft.sim.x,
          y: draft.sim.y,
        }
      : {
          id: draft.id,
          title: draft.title,
          kind: draft.kind,
          parentIds: draft.parentIds,
          multiParent: draft.multiParent,
          x: draft.sim.x,
          y: draft.sim.y,
        },
  );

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

  return {
    nodes,
    edges,
    bounds: computeBounds(nodes),
  };
}

/**
 * 在 O(N) 内将用户拖拽固定的坐标覆盖到底图上并重算包围盒。
 * 未固定节点保持底图坐标且不修改原图对象，避免拖拽单点时其他节点抖动。
 */
export function applyPinnedPositions(
  graph: AtlasGraph,
  pinnedPositions: Readonly<Record<string, AtlasPoint>>,
): AtlasGraph {
  let hasPinnedOverride = false;
  const nodes: AtlasNode[] = graph.nodes.map((node) => {
    const pinned = pinnedPositions[node.id];
    if (!pinned) {
      return node;
    }
    hasPinnedOverride = true;
    switch (node.kind) {
      case 'domain':
        return { ...node, x: pinned.x, y: pinned.y };
      case 'topic':
        return { ...node, x: pinned.x, y: pinned.y };
      case 'session':
        return { ...node, x: pinned.x, y: pinned.y };
    }
  });

  if (!hasPinnedOverride) {
    return graph;
  }

  return {
    nodes,
    edges: graph.edges,
    bounds: computeBounds(nodes),
  };
}

/** 计算当前选中节点的一跳邻接集合，用于画布聚焦与无关节点柔化淡出。 */
export function computeFocusNodeIds(
  selectedNodeId: string | null,
  edges: readonly AtlasEdge[],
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
