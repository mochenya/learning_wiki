import { Html, OrbitControls, QuadraticBezierLine } from '@react-three/drei';
import { Canvas, useFrame } from '@react-three/fiber';
import { useMemo, useRef, useState, type CSSProperties } from 'react';
import * as THREE from 'three';
import { computeFocusNodeIds, type AtlasEdge, type AtlasGraph, type AtlasNode } from './graph';

const COLORS = {
  stage: '#16382b',
  stageGrid: '#6e8b78',
  pine: '#234736',
  paper: '#f4f1e8',
  surface: '#fcfbf7',
  sage: '#5e7c64',
  brass: '#c4a969',
  rust: '#a6533c',
  lineDim: '#597364',
} as const;

type NodePosition = [number, number, number];

export interface Atlas3DViewProps {
  graph: AtlasGraph;
  selectedGraphNodeId: string | null;
  onSelectConcept: (conceptId: string) => void;
  onSelectSession: (sessionId: string) => void;
}

function stableHash(value: string): number {
  let hash = 0;
  for (let index = 0; index < value.length; index += 1) {
    hash = (hash * 31 + value.charCodeAt(index)) | 0;
  }
  return Math.abs(hash);
}

function getNodePosition(node: AtlasNode): NodePosition {
  const depth = node.kind === 'domain' ? -0.22 : node.kind === 'topic' ? 0 : 0.5;
  const variation = node.kind === 'session' ? ((stableHash(node.id) % 5) - 2) * 0.07 : 0;
  return [node.x / 112, -node.y / 112, depth + variation];
}

function getNodeRadius(kind: AtlasNode['kind']): number {
  if (kind === 'domain') {
    return 0.34;
  }
  if (kind === 'topic') {
    return 0.21;
  }
  return 0.14;
}

interface Atlas3DNodeProps {
  node: AtlasNode;
  position: NodePosition;
  selected: boolean;
  dimmed: boolean;
  labelVisible: boolean;
  onSelect: () => void;
  onHover: (nodeId: string | null) => void;
}

function Atlas3DNode({
  node,
  position,
  selected,
  dimmed,
  labelVisible,
  onSelect,
  onHover,
}: Atlas3DNodeProps) {
  const groupRef = useRef<THREE.Group>(null);
  const introProgressRef = useRef(0);
  const radius = getNodeRadius(node.kind);
  const startPosition = useMemo<NodePosition>(
    () => [position[0], position[1], position[2] - 1.1],
    [position],
  );
  const labelStyle: CSSProperties = {
    pointerEvents: 'none',
    color: COLORS.paper,
    fontFamily: 'var(--font-sans)',
    fontSize: node.kind === 'domain' ? '12px' : '11px',
    fontWeight: node.kind === 'domain' ? 600 : 500,
    lineHeight: 1.2,
    whiteSpace: 'nowrap',
    textShadow: '0 1px 12px rgba(22, 56, 43, 0.92)',
    opacity: dimmed ? 0.35 : 1,
  };

  useFrame((_, delta) => {
    const group = groupRef.current;
    if (!group) {
      return;
    }

    introProgressRef.current = Math.min(1, introProgressRef.current + delta * 1.8);
    const easedProgress = 1 - (1 - introProgressRef.current) ** 3;
    group.position.set(
      THREE.MathUtils.lerp(startPosition[0], position[0], easedProgress),
      THREE.MathUtils.lerp(startPosition[1], position[1], easedProgress),
      THREE.MathUtils.lerp(startPosition[2], position[2], easedProgress),
    );

    const targetScale = selected ? 1.16 : dimmed ? 0.82 : 1;
    const scale = THREE.MathUtils.lerp(group.scale.x, targetScale, 1 - Math.exp(-delta * 10));
    group.scale.setScalar(scale);
  });

  const materialOpacity = dimmed ? 0.24 : 0.96;
  const selectedColor = selected
    ? COLORS.brass
    : node.kind === 'domain'
      ? COLORS.sage
      : COLORS.pine;

  return (
    <group
      ref={groupRef}
      position={startPosition}
      onPointerOver={(event) => {
        event.stopPropagation();
        onHover(node.id);
      }}
      onPointerOut={(event) => {
        event.stopPropagation();
        onHover(null);
      }}
      onClick={(event) => {
        event.stopPropagation();
        onSelect();
      }}
    >
      {node.kind === 'domain' ? (
        <>
          <mesh>
            <sphereGeometry args={[radius, 24, 16]} />
            <meshStandardMaterial
              color={COLORS.pine}
              roughness={0.42}
              metalness={0.18}
              transparent
              opacity={materialOpacity}
              emissive={selected ? COLORS.brass : COLORS.pine}
              emissiveIntensity={selected ? 0.24 : 0.04}
            />
          </mesh>
          <mesh rotation={[Math.PI / 2, 0, 0]} position={[0, 0, -0.04]}>
            <torusGeometry args={[radius * 1.28, 0.018, 8, 48]} />
            <meshBasicMaterial
              color={selectedColor}
              transparent
              opacity={dimmed ? 0.18 : selected ? 0.92 : 0.58}
            />
          </mesh>
        </>
      ) : node.kind === 'topic' ? (
        <>
          <mesh>
            <icosahedronGeometry args={[radius, 1]} />
            <meshStandardMaterial
              color={selected ? COLORS.pine : COLORS.surface}
              roughness={0.58}
              metalness={0.08}
              transparent
              opacity={materialOpacity}
              emissive={selected ? COLORS.brass : COLORS.sage}
              emissiveIntensity={selected ? 0.2 : 0.025}
            />
          </mesh>
          <mesh rotation={[Math.PI / 2, 0, 0]} position={[0, 0, -0.03]}>
            <torusGeometry args={[radius * 1.17, 0.012, 8, 32]} />
            <meshBasicMaterial
              color={selectedColor}
              transparent
              opacity={dimmed ? 0.14 : selected ? 0.86 : 0.42}
            />
          </mesh>
          {node.multiParent ? (
            <mesh position={[radius * 0.7, radius * 0.7, 0.12]}>
              <sphereGeometry args={[0.045, 12, 8]} />
              <meshBasicMaterial color={COLORS.brass} transparent opacity={materialOpacity} />
            </mesh>
          ) : null}
        </>
      ) : (
        <mesh rotation={[0.18, 0.22, 0]}>
          <boxGeometry args={[radius * 1.55, radius * 1.55, radius * 1.55]} />
          <meshStandardMaterial
            color={selected ? COLORS.pine : COLORS.surface}
            roughness={0.62}
            metalness={0.06}
            transparent
            opacity={materialOpacity}
            emissive={selected ? COLORS.brass : COLORS.pine}
            emissiveIntensity={selected ? 0.18 : 0.02}
          />
        </mesh>
      )}

      {node.openDoubts > 0 ? (
        <mesh position={[radius * 0.72, radius * 0.72, radius * 0.8]}>
          <sphereGeometry args={[0.055, 12, 8]} />
          <meshBasicMaterial color={COLORS.rust} transparent opacity={dimmed ? 0.2 : 1} />
        </mesh>
      ) : null}

      {labelVisible ? (
        <Html center position={[0, radius + 0.24, 0.08]} distanceFactor={9} style={labelStyle}>
          {node.title.length > 18 && node.kind === 'session'
            ? `${node.title.slice(0, 18)}…`
            : node.title}
        </Html>
      ) : null}
    </group>
  );
}

interface Atlas3DEdgeProps {
  edge: AtlasEdge;
  positions: Map<string, NodePosition>;
  dimmed: boolean;
}

function Atlas3DEdge({ edge, positions, dimmed }: Atlas3DEdgeProps) {
  const start = positions.get(edge.source);
  const end = positions.get(edge.target);
  if (!start || !end) {
    return null;
  }

  const lift = edge.kind === 'co_occur' ? 0.42 : edge.kind === 'session_link' ? 0.18 : 0.08;
  const mid: NodePosition = [
    (start[0] + end[0]) / 2,
    (start[1] + end[1]) / 2 + lift,
    (start[2] + end[2]) / 2 + (edge.kind === 'co_occur' ? 0.35 : 0),
  ];
  const color =
    edge.kind === 'co_occur'
      ? COLORS.brass
      : edge.kind === 'session_link'
        ? COLORS.lineDim
        : COLORS.sage;

  return (
    <QuadraticBezierLine
      start={start}
      end={end}
      mid={mid}
      color={color}
      lineWidth={edge.kind === 'co_occur' ? Math.min(2.5, 1.1 + edge.weight * 0.18) : 0.9}
      dashed={edge.kind !== 'part_of'}
      dashSize={0.08}
      gapSize={0.06}
      transparent
      opacity={dimmed ? 0.12 : edge.kind === 'co_occur' ? 0.82 : 0.56}
    />
  );
}

interface Atlas3DSceneProps extends Atlas3DViewProps {
  onPointerMissed: () => void;
}

function Atlas3DScene({
  graph,
  selectedGraphNodeId,
  onSelectConcept,
  onSelectSession,
  onPointerMissed,
}: Atlas3DSceneProps) {
  const [hoveredNodeId, setHoveredNodeId] = useState<string | null>(null);
  const positions = useMemo(() => {
    const map = new Map<string, NodePosition>();
    for (const node of graph.nodes) {
      map.set(node.id, getNodePosition(node));
    }
    return map;
  }, [graph.nodes]);
  const focusNodeIds = useMemo(
    () => computeFocusNodeIds(selectedGraphNodeId ?? hoveredNodeId, graph.edges),
    [graph.edges, hoveredNodeId, selectedGraphNodeId],
  );

  return (
    <>
      <ambientLight intensity={1.15} color={COLORS.paper} />
      <directionalLight position={[3, 6, 5]} intensity={2.2} color={COLORS.paper} />
      <pointLight position={[-4, 2, 3]} intensity={10} distance={12} color={COLORS.brass} />
      <pointLight position={[3, -2, -2]} intensity={8} distance={10} color={COLORS.sage} />

      <gridHelper
        args={[14, 28, COLORS.stageGrid, COLORS.stage]}
        position={[0, -3, -1.4]}
        rotation={[0, 0, 0]}
      />

      <group>
        {graph.edges.map((edge) => (
          <Atlas3DEdge
            key={edge.id}
            edge={edge}
            positions={positions}
            dimmed={
              focusNodeIds.size > 0 &&
              !focusNodeIds.has(edge.source) &&
              !focusNodeIds.has(edge.target)
            }
          />
        ))}
        {graph.nodes.map((node) => {
          const position = positions.get(node.id);
          if (!position) {
            return null;
          }
          const selected = selectedGraphNodeId === node.id;
          const dimmed = focusNodeIds.size > 0 && !focusNodeIds.has(node.id);
          const labelVisible =
            node.kind === 'domain' ||
            selected ||
            hoveredNodeId === node.id ||
            focusNodeIds.has(node.id);
          return (
            <Atlas3DNode
              key={node.id}
              node={node}
              position={position}
              selected={selected}
              dimmed={dimmed}
              labelVisible={labelVisible}
              onHover={setHoveredNodeId}
              onSelect={() => {
                if (node.kind === 'session') {
                  onSelectSession(node.id.replace(/^session:/, ''));
                } else {
                  onSelectConcept(node.id);
                }
              }}
            />
          );
        })}
      </group>

      <OrbitControls
        makeDefault
        enableDamping
        dampingFactor={0.08}
        minDistance={4.4}
        maxDistance={14}
        rotateSpeed={0.52}
        zoomSpeed={0.72}
        panSpeed={0.55}
      />
      <mesh visible={false} onPointerMissed={onPointerMissed}>
        <planeGeometry args={[30, 30]} />
        <meshBasicMaterial transparent opacity={0} />
      </mesh>
    </>
  );
}

/**
 * 复古科学风 3D 知识图谱展示层。语义关系与详情操作继续复用 2D 图谱。
 */
export function Atlas3DView({
  graph,
  selectedGraphNodeId,
  onSelectConcept,
  onSelectSession,
}: Atlas3DViewProps) {
  return (
    <div className="bg-archival-stage relative h-full w-full overflow-hidden">
      <Canvas
        dpr={[1, 1.75]}
        camera={{ position: [0, 0.35, 8.4], fov: 38, near: 0.1, far: 100 }}
        gl={{ antialias: true, alpha: true }}
        fallback={
          <div className="flex h-full items-center justify-center p-6 text-center text-sm text-stage-deep-ink">
            当前浏览器无法启用 3D 展示，已保留 2D 图谱作为阅读视图。
          </div>
        }
        onPointerMissed={() => undefined}
      >
        <Atlas3DScene
          graph={graph}
          selectedGraphNodeId={selectedGraphNodeId}
          onSelectConcept={onSelectConcept}
          onSelectSession={onSelectSession}
          onPointerMissed={() => undefined}
        />
      </Canvas>

      <div className="pointer-events-none absolute bottom-4 left-4 rounded-[var(--radius-panel)] border border-brass/30 bg-stage-deep/75 px-3.5 py-2 text-[11px] text-stage-deep-ink/75 shadow-[var(--shadow-float)] backdrop-blur-md">
        拖拽旋转 · 滚轮缩放 · 点击节点查看学习轨迹
      </div>
      <div className="pointer-events-none absolute right-4 top-4 hidden items-center gap-2 rounded-[var(--radius-panel)] border border-brass/25 bg-stage-deep/65 px-3 py-2 text-[11px] text-stage-deep-ink/75 backdrop-blur-md lg:flex">
        <span className="h-1.5 w-1.5 rounded-full bg-brass-glow shadow-[0_0_10px_var(--color-brass-glow)]" />
        星盘展示模式
      </div>
    </div>
  );
}
