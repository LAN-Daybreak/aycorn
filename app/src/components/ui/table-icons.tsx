import type { LucideProps } from "lucide-react";

type BorderSide = "top" | "bottom" | "left" | "right";

const GRID = [1, 3, 5, 7, 9, 11, 13];
const CROSS_DOTS: [number, number][] = [
  [7, 3], [7, 5], [7, 7], [7, 9], [7, 11],
  [3, 7], [5, 7], [9, 7], [11, 7],
];

const SIDE_PATHS: Record<BorderSide | "all", string> = {
  all: "M0.25 1C0.25 0.585786 0.585786 0.25 1 0.25H14C14.4142 0.25 14.75 0.585786 14.75 1V14C14.75 14.4142 14.4142 14.75 14 14.75H1C0.585786 14.75 0.25 14.4142 0.25 14V1ZM1.75 1.75V13.25H13.25V1.75H1.75Z",
  top: "M14 1.75L1 1.75L1 0.25L14 0.25L14 1.75Z",
  bottom: "M1 13.25L14 13.25V14.75L1 14.75V13.25Z",
  left: "M1.75 1L1.75 14L0.25 14L0.25 1L1.75 1Z",
  right: "M13.25 1L13.25 14L14.75 14L14.75 1L13.25 1Z",
};

const dotsFor = (solid?: BorderSide | "all"): [number, number][] => {
  if (solid === "all") return CROSS_DOTS;
  const seen = new Set<string>();
  const dots: [number, number][] = [];
  const add = (x: number, y: number) => {
    const k = `${x},${y}`;
    if (!seen.has(k)) {
      seen.add(k);
      dots.push([x, y]);
    }
  };
  for (const [x, y] of CROSS_DOTS) add(x, y);
  for (const p of GRID) {
    if (solid !== "top" && !(solid === "left" && p === 1) && !(solid === "right" && p === 13)) add(p, 1);
    if (solid !== "bottom" && !(solid === "left" && p === 1) && !(solid === "right" && p === 13)) add(p, 13);
    if (solid !== "left" && !(solid === "top" && p === 1) && !(solid === "bottom" && p === 13)) add(1, p);
    if (solid !== "right" && !(solid === "top" && p === 1) && !(solid === "bottom" && p === 13)) add(13, p);
  }
  return dots;
};

function BorderIcon({
  title,
  solid,
  ...props
}: LucideProps & { title: string; solid?: BorderSide | "all" }) {
  return (
    <svg fill="none" height="15" viewBox="0 0 15 15" width="15" xmlns="http://www.w3.org/2000/svg" {...props}>
      <title>{title}</title>
      {solid && <path clipRule="evenodd" d={SIDE_PATHS[solid]} fill="currentColor" fillRule="evenodd" />}
      {dotsFor(solid).map(([x, y]) => (
        <rect key={`${x}-${y}`} fill="currentColor" height="1" rx=".5" width="1" x={x} y={y} />
      ))}
    </svg>
  );
}

export function BorderAllIcon(props: LucideProps) {
  return <BorderIcon title="Border All" solid="all" {...props} />;
}
export function BorderBottomIcon(props: LucideProps) {
  return <BorderIcon title="Border Bottom" solid="bottom" {...props} />;
}
export function BorderLeftIcon(props: LucideProps) {
  return <BorderIcon title="Border Left" solid="left" {...props} />;
}
export function BorderNoneIcon(props: LucideProps) {
  return <BorderIcon title="Border None" {...props} />;
}
export function BorderRightIcon(props: LucideProps) {
  return <BorderIcon title="Border Right" solid="right" {...props} />;
}
export function BorderTopIcon(props: LucideProps) {
  return <BorderIcon title="Border Top" solid="top" {...props} />;
}
