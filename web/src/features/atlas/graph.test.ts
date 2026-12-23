import { describe, expect, it } from 'vitest';
import type { ConceptDetail, ConceptSummary } from '@/features/concepts/queries';
import { buildAtlasGraph, computeFocusNodeIds } from './graph';

const SAMPLE_CONCEPTS: ConceptSummary[] = [
  { id: 'rust', title: 'Rust', level: 'domain', parent_ids: [] },
  { id: 'cs', title: '计算机系统', level: 'domain', parent_ids: [] },
  { id: 'rust-mem', title: 'Rust 内存布局', level: 'topic', parent_ids: ['rust', 'cs'] },
  { id: 'rust-own', title: '所有权', level: 'topic', parent_ids: ['rust'] },
];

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
    expect(memNode?.multiParent).toBe(true);

    const partOfEdges = graph.edges.filter((e) => e.kind === 'part_of');
    expect(partOfEdges).toHaveLength(3);

    const coEdges = graph.edges.filter((e) => e.kind === 'co_occur');
    expect(coEdges).toHaveLength(1);
    expect(coEdges[0]?.weight).toBe(2);

    const focus = computeFocusNodeIds('rust-mem', graph.edges);
    expect(focus.has('rust')).toBe(true);
    expect(focus.has('cs')).toBe(true);
    expect(focus.has('rust-own')).toBe(true);
  });

  it('尊重拖拽固定坐标并支持按节点类型过滤', () => {
    const graph = buildAtlasGraph({
      concepts: SAMPLE_CONCEPTS,
      pinnedPositions: { rust: { x: 123, y: -45 } },
      showDomains: true,
      showTopics: false,
      showSessions: false,
    });

    expect(graph.nodes).toHaveLength(2);
    expect(graph.edges).toHaveLength(0);
    expect(graph.nodes.find((n) => n.id === 'rust')).toMatchObject({ x: 123, y: -45 });
  });
});
