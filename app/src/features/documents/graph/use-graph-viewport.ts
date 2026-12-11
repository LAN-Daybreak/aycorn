import { useCallback, useEffect, useRef, useState } from "react";
import {
  computeFitTransform,
  GRAPH_MAX_SCALE,
  GRAPH_MIN_SCALE,
  type GraphNodeLayout,
  type GraphTransform,
} from "@/features/documents/graph/force-layout";

const WHEEL_ZOOM_FACTOR = 1.12;
const FALLBACK_SIZE = { width: 800, height: 520 };

const clampScale = (scale: number) =>
  Math.min(GRAPH_MAX_SCALE, Math.max(GRAPH_MIN_SCALE, scale));

/**
 * Pan/zoom state for the graph canvas. `containerRef` tracks the canvas size
 * (resizes keep the view centred); `svgRef` attaches a non-passive wheel
 * listener that zooms toward the cursor whenever the svg is mounted.
 */
export function useGraphViewport() {
  const [transform, setTransform] = useState<GraphTransform>({
    tx: FALLBACK_SIZE.width / 2,
    ty: FALLBACK_SIZE.height / 2,
    scale: 1,
  });
  const transformRef = useRef(transform);
  const sizeRef = useRef(FALLBACK_SIZE);

  useEffect(() => {
    transformRef.current = transform;
  }, [transform]);

  /** Zooms by `factor`, keeping canvas point (px, py) fixed on screen. */
  const zoomAt = useCallback((factor: number, px: number, py: number) => {
    setTransform((prev) => {
      const scale = clampScale(prev.scale * factor);
      const ratio = scale / prev.scale;
      return {
        scale,
        tx: px - (px - prev.tx) * ratio,
        ty: py - (py - prev.ty) * ratio,
      };
    });
  }, []);

  const zoomBy = useCallback(
    (factor: number) =>
      zoomAt(factor, sizeRef.current.width / 2, sizeRef.current.height / 2),
    [zoomAt],
  );

  const panTo = useCallback((tx: number, ty: number) => {
    setTransform((prev) => ({ ...prev, tx, ty }));
  }, []);

  /** Centres graph coordinate (x, y) in the canvas at the current zoom. */
  const centerOn = useCallback((x: number, y: number) => {
    const { width, height } = sizeRef.current;
    setTransform((prev) => ({
      ...prev,
      tx: width / 2 - x * prev.scale,
      ty: height / 2 - y * prev.scale,
    }));
  }, []);

  const fit = useCallback((layout: Map<number, GraphNodeLayout>) => {
    const { width, height } = sizeRef.current;
    setTransform(computeFitTransform(layout, width, height));
  }, []);

  const containerRef = useCallback((el: HTMLDivElement | null) => {
    if (!el) return;
    const rect = el.getBoundingClientRect();
    if (rect.width > 0 && rect.height > 0) {
      sizeRef.current = { width: rect.width, height: rect.height };
    }
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect;
      if (width === 0 || height === 0) return;
      const prev = sizeRef.current;
      sizeRef.current = { width, height };
      setTransform((t) => ({
        ...t,
        tx: t.tx + (width - prev.width) / 2,
        ty: t.ty + (height - prev.height) / 2,
      }));
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  const svgRef = useCallback(
    (svg: SVGSVGElement | null) => {
      if (!svg) return;
      const handleWheel = (e: WheelEvent) => {
        e.preventDefault();
        const rect = svg.getBoundingClientRect();
        zoomAt(
          e.deltaY < 0 ? WHEEL_ZOOM_FACTOR : 1 / WHEEL_ZOOM_FACTOR,
          e.clientX - rect.left,
          e.clientY - rect.top,
        );
      };
      svg.addEventListener("wheel", handleWheel, { passive: false });
      return () => svg.removeEventListener("wheel", handleWheel);
    },
    [zoomAt],
  );

  return {
    transform,
    transformRef,
    containerRef,
    svgRef,
    zoomBy,
    panTo,
    centerOn,
    fit,
  };
}
