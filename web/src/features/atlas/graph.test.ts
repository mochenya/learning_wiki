import { describe, expect, it } from 'vitest';
import type { ConceptDetail, ConceptSummary } from '@/features/concepts/queries';
import type { SessionSummary } from '@/features/sessions/queries';
import { applyPinnedPositions, buildAtlasGraph, computeFocusNodeIds } from './graph';

const SAMPLE_CONCEPTS: ConceptSummary[] = [
  { id: 'rust', title: 'Rust', level: 'domain', parent_ids: [] },
  { id: 'cs', title: '计算机系统', level: 'domain', parent_ids: [] },
  { id: 'rust-mem', title: 'Rust 内存布局', level: 'topic', parent_ids: ['rust', 'cs'] },
  { id: 'rust-own', title: '所有权', level: 'topic', parent_ids: ['rust'] },
];

function makeSession(index: number, openDoubts = 0): SessionSummary {
  return {
    id: `sess-${index}`,
    title: `学习记录 ${index}`,
    ai_covered_range: [],
    user_focus_range: [],
    user_expressions: [],
    open_doubts: openDoubts,
  };
}

describe('buildAtlasGraph', () => {
  it('构建多父级 DAG 节点、归属边与横向共现边', () => {
    const activeDetail: ConceptDetail = {
      id: 'rust-mem',
      title: 'Rust 内存布局',
      level: 'topic',
      parent_ids: ['rust', 'cs'],
      aliases: [],
      children: [],
      session_count: 2,
      // 详情可能包含当前图中不可见的概念，不能向不存在的节点连线。
      related: [
        { id: 'rust-own', title: '所有权', count: 2 },
        { id: 'rust-mem', title: '自身忽略', count: 1 },
        { id: 'hidden', title: '未加载的专题', count: 3 },
      ],
      created_at: '2026-12-20T00:00:00Z',
      updated_at: '2026-12-20T00:00:00Z',
    };

    const graph = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      activeConceptDetail: activeDetail,
      showDomains: true,
      showTopics: true,
      showSessions: false,
    });

    expect(graph.nodes).toHaveLength(4);
    const memNode = graph.nodes.find((n) => n.id === 'rust-mem');
    expect(memNode).toMatchObject({ kind: 'topic', multiParent: true });
    expect('openDoubts' in (memNode ?? {})).toBe(false);

    const partOfEdges = graph.edges.filter((e) => e.kind === 'part_of');
    expect(partOfEdges).toHaveLength(3);

    const coEdges = graph.edges.filter((e) => e.kind === 'co_occur');
    expect(coEdges).toHaveLength(1);
    expect(coEdges[0]?.weight).toBe(2);

    const focus = computeFocusNodeIds('rust-mem', graph.edges);
    expect(focus.has('rust')).toBe(true);
    expect(focus.has('cs')).toBe(true);
    expect(focus.has('rust-own')).toBe(true);
    expect(computeFocusNodeIds(null, graph.edges).size).toBe(0);
  });

  it('按节点类型过滤并在无可见节点时返回默认包围盒', () => {
    const domainsOnly = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      showDomains: true,
      showTopics: false,
      showSessions: false,
    });
    expect(domainsOnly.nodes).toHaveLength(2);
    expect(domainsOnly.edges).toHaveLength(0);

    const empty = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      showDomains: false,
      showTopics: false,
      showSessions: false,
    });
    expect(empty.nodes).toHaveLength(0);
    expect(empty.bounds).toEqual({ minX: -240, maxX: 240, minY: -180, maxY: 180 });
  });

  it('挂载关联会话节点时最多展示 12 条并保留未解疑惑计数', () => {
    const sessions = Array.from({ length: 15 }, (_, idx) =>
      makeSession(idx + 1, idx === 0 ? 2 : 0),
    );
    const graph = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      attachedSessions: { conceptId: 'rust-mem', sessions },
      showDomains: true,
      showTopics: true,
      showSessions: true,
    });

    const sessionNodes = graph.nodes.filter((n) => n.kind === 'session');
    expect(sessionNodes).toHaveLength(12);
    expect(sessionNodes[0]).toMatchObject({
      id: 'session:sess-1',
      sessionId: 'sess-1',
      conceptId: 'rust-mem',
      openDoubts: 2,
    });
    expect(graph.edges.filter((e) => e.kind === 'session_link')).toHaveLength(12);
  });

  it('相同输入产出确定性底图坐标', () => {
    const first = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      showDomains: true,
      showTopics: true,
      showSessions: false,
    });
    const second = buildAtlasGraph({
      concepts: [...SAMPLE_CONCEPTS].reverse(),
      showDomains: true,
      showTopics: true,
      showSessions: false,
    });

    expect(first.nodes).toEqual(second.nodes);
    expect(first.bounds).toEqual(second.bounds);
  });
});

describe('applyPinnedPositions', () => {
  it('仅覆盖被固定节点坐标并重算包围盒，其余节点与原图保持不变', () => {
    const baseGraph = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      showDomains: true,
      showTopics: false,
      showSessions: false,
    });
    const origRust = baseGraph.nodes.find((n) => n.id === 'rust');
    const origCs = baseGraph.nodes.find((n) => n.id === 'cs');

    const pinnedGraph = applyPinnedPositions(baseGraph, {
      rust: { x: 1230, y: -450 },
    });

    expect(pinnedGraph).not.toBe(baseGraph);
    expect(pinnedGraph.edges).toBe(baseGraph.edges);
    expect(pinnedGraph.nodes.find((n) => n.id === 'rust')).toMatchObject({ x: 1230, y: -450 });
    // 未固定节点保持完全一致的坐标与引用，证明不会因拖拽单点而抖动。
    expect(pinnedGraph.nodes.find((n) => n.id === 'cs')).toBe(origCs);
    // 不修改原底图对象。
    expect(baseGraph.nodes.find((n) => n.id === 'rust')).toBe(origRust);
    expect(origRust?.x).not.toBe(1230);

    expect(pinnedGraph.bounds.maxX).toBe(1230 + 90);
    expect(pinnedGraph.bounds.minY).toBe(-450 - 80);
  });

  it('无匹配固定坐标时直接复用原底图引用', () => {
    const baseGraph = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      showDomains: true,
      showTopics: true,
      showSessions: false,
    });

    expect(applyPinnedPositions(baseGraph, {})).toBe(baseGraph);
    expect(applyPinnedPositions(baseGraph, { nonexistent: { x: 10, y: 20 } })).toBe(baseGraph);
  });
});
