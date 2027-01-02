import { useMemo, useRef, useState, type PointerEvent, type WheelEvent } from 'react';
import { computeFocusNodeIds, type AtlasGraph, type AtlasNode, type AtlasPoint } from './graph';

const ATLAS_COLORS = {
  pine: 'var(--color-pine)',
  paper: 'var(--color-paper)',
  surface: 'var(--color-surface)',
  sage: 'var(--color-sage)',
  sageMuted: 'var(--color-sage-muted)',
  brass: 'var(--color-brass)',
  rust: 'var(--color-rust)',
  ink: 'var(--color-ink)',
  inkMuted: 'var(--color-ink-muted)',
  lineDim: 'var(--color-line-dim)',
} as const;

const DRAG_THRESHOLD_PX = 4;

/** 画布平移与缩放状态。 */
export interface ViewportTransform {
  x: number;
  y: number;
  scale: number;
}

export interface AtlasCanvasProps {
  graph: AtlasGraph;
  selectedNodeId: string | null;
  viewport: ViewportTransform;
  onPan: (nextX: number, nextY: number) => void;
  onPinNode: (nodeId: string, position: AtlasPoint) => void;
  onZoomAt: (clientX: number, clientY: number, factor: number) => void;
  onSelectConcept: (conceptId: string) => void;
  onSelectSession: (sessionId: string) => void;
}

type DragState =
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
      selectionKind: 'concept' | 'session';
      selectionId: string;
      startClientX: number;
      startClientY: number;
      origX: number;
      origY: number;
      moved: boolean;
    };

/**
 * 知识图谱交互式 SVG 画布。
 * 承载节点与关系渲染、画布平移、焦点缩放以及单节点拖拽固定。
 */
export function AtlasCanvas({
  graph,
  selectedNodeId,
  viewport,
  onPan,
  onPinNode,
  onZoomAt,
  onSelectConcept,
  onSelectSession,
}: AtlasCanvasProps) {
  const [hoveredNodeId, setHoveredNodeId] = useState<string | null>(null);
  const dragRef = useRef<DragState | null>(null);

  const focusNodeIds = useMemo(
    () => computeFocusNodeIds(selectedNodeId ?? hoveredNodeId, graph.edges),
    [selectedNodeId, hoveredNodeId, graph.edges],
  );

  const nodeMap = useMemo(() => {
    const map = new Map<string, AtlasNode>();
    for (const node of graph.nodes) {
      map.set(node.id, node);
    }
    return map;
  }, [graph.nodes]);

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
      selectionKind: node.kind === 'session' ? 'session' : 'concept',
      selectionId: node.kind === 'session' ? node.sessionId : node.id,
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
      onPan(drag.origX + dx, drag.origY + dy);
      return;
    }
    if (!drag.moved && Math.hypot(dx, dy) > DRAG_THRESHOLD_PX) {
      drag.moved = true;
    }
    if (!drag.moved) {
      return;
    }
    onPinNode(drag.nodeId, {
      x: drag.origX + dx / viewport.scale,
      y: drag.origY + dy / viewport.scale,
    });
  };

  const handlePointerUp = () => {
    const drag = dragRef.current;
    dragRef.current = null;
    if (!drag || drag.mode !== 'node' || drag.moved) {
      return;
    }
    if (drag.selectionKind === 'session') {
      onSelectSession(drag.selectionId);
    } else {
      onSelectConcept(drag.selectionId);
    }
  };

  const handlePointerCancel = () => {
    dragRef.current = null;
  };

  const handleWheel = (event: WheelEvent<SVGSVGElement>) => {
    event.preventDefault();
    const factor = event.deltaY < 0 ? 1.1 : 0.91;
    onZoomAt(event.clientX, event.clientY, factor);
  };

  return (
    <svg
      className="block h-full w-full cursor-grab select-none active:cursor-grabbing"
      onPointerDown={handleCanvasPointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={handlePointerUp}
      onPointerCancel={handlePointerCancel}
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
        <g opacity="0.2" stroke={ATLAS_COLORS.brass} fill="none">
          <circle cx="0" cy="0" r="220" strokeDasharray="3 8" strokeWidth="1" />
          <circle cx="0" cy="0" r="340" strokeWidth="0.7" />
          <path d="M -14 0 H 14 M 0 -14 V 14" strokeWidth="0.8" />
        </g>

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
            const delayStyle = { animationDelay: `${edgeIndex * 18}ms` };

            // 外层 <g> 控制聚焦淡出透明度，内层静态挂载入场动画，避免悬停切换 dimmed 时重播动画或被动画 forwards 覆盖 opacity。
            if (edge.kind === 'co_occur') {
              return (
                <g key={edge.id} opacity={dimmed ? 0.18 : 0.95}>
                  <path
                    d={`M ${source.x} ${source.y} Q ${midX} ${midY} ${target.x} ${target.y}`}
                    fill="none"
                    stroke={ATLAS_COLORS.brass}
                    strokeWidth={Math.min(4, 1.8 + edge.weight * 0.45)}
                    strokeDasharray="6 5"
                    className="atlas-line-draw"
                    style={delayStyle}
                  />
                </g>
              );
            }
            if (edge.kind === 'session_link') {
              return (
                <g key={edge.id} opacity={dimmed ? 0.16 : 0.78}>
                  <line
                    x1={source.x}
                    y1={source.y}
                    x2={target.x}
                    y2={target.y}
                    stroke={ATLAS_COLORS.sageMuted}
                    strokeWidth={1.3}
                    strokeDasharray="2 4"
                    className="atlas-line-draw"
                    style={delayStyle}
                  />
                </g>
              );
            }
            return (
              <g key={edge.id} opacity={dimmed ? 0.4 : 0.85}>
                <path
                  d={`M ${source.x} ${source.y} Q ${midX} ${midY} ${target.x} ${target.y}`}
                  fill="none"
                  stroke={dimmed ? ATLAS_COLORS.lineDim : ATLAS_COLORS.sage}
                  strokeWidth={dimmed ? 1.1 : 1.7}
                  className="atlas-line-draw"
                  style={delayStyle}
                />
              </g>
            );
          })}
        </g>

        <g>
          {graph.nodes.map((node, nodeIndex) => {
            const isSelected = selectedNodeId === node.id;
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
                      <circle r={6} fill={isSelected ? ATLAS_COLORS.paper : ATLAS_COLORS.sage} />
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
                      <text y={25} textAnchor="middle" fill={ATLAS_COLORS.inkMuted} fontSize={11}>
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
  );
}
