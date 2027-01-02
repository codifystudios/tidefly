import { scaleLinear, scaleUtc } from "d3-scale";
import { area, curveMonotoneX, line } from "d3-shape";
import { useEffect, useRef, useState, type PointerEvent } from "react";

export type Point = { date: Date; value: number };

const height = 160;
const margin = { top: 8, right: 8, bottom: 20, left: 36 };

const time = (date: Date) =>
	date.toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" });

// A percentage over time. At least two points make a line.
export function UsageChart({
	points,
	label,
	color,
}: {
	points: Point[];
	label: string;
	color: string;
}) {
	const box = useRef<HTMLDivElement>(null);
	const [width, setWidth] = useState(0);
	const [hovered, setHovered] = useState<number | null>(null);

	useEffect(() => {
		const element = box.current;
		if (!element) return;
		const observer = new ResizeObserver(() => setWidth(element.clientWidth));
		observer.observe(element);
		return () => observer.disconnect();
	}, []);

	const x = scaleUtc(
		[points[0].date, points[points.length - 1].date],
		[margin.left, Math.max(width - margin.right, margin.left)]
	);
	const y = scaleLinear(
		[0, Math.max(...points.map((p) => p.value), 1) * 1.08],
		[height - margin.bottom, margin.top]
	);
	const linePath = line<Point>()
		.x((p) => x(p.date))
		.y((p) => y(p.value))
		.curve(curveMonotoneX)(points);
	const areaPath = area<Point>()
		.x((p) => x(p.date))
		.y0(y(0))
		.y1((p) => y(p.value))
		.curve(curveMonotoneX)(points);
	// The history moves on while the pointer rests.
	const active = hovered === null ? undefined : points[hovered];

	function hover(e: PointerEvent<SVGSVGElement>) {
		const at = x.invert(e.clientX - e.currentTarget.getBoundingClientRect().left);
		let nearest = 0;
		for (let i = 1; i < points.length; i++) {
			if (Math.abs(+points[i].date - +at) < Math.abs(+points[nearest].date - +at)) nearest = i;
		}
		setHovered(nearest);
	}

	return (
		<div className="relative" ref={box}>
			<svg
				width={width}
				height={height}
				role="img"
				aria-label={`${label}, now ${points[points.length - 1].value}%`}
				onPointerMove={hover}
				onPointerLeave={() => setHovered(null)}
			>
				{y.ticks(4).map((tick) => (
					<g key={tick}>
						<line
							className="stroke-border"
							x1={margin.left}
							x2={width - margin.right}
							y1={y(tick)}
							y2={y(tick)}
						/>
						<text
							className="fill-muted-foreground"
							x={margin.left - 6}
							y={y(tick)}
							dy="0.32em"
							textAnchor="end"
						>
							{tick}%
						</text>
					</g>
				))}
				{x.ticks(4).map((tick) => (
					<text
						key={+tick}
						className="fill-muted-foreground"
						x={x(tick)}
						y={height - 4}
						textAnchor="middle"
					>
						{time(tick)}
					</text>
				))}
				<path d={areaPath ?? ""} fill={color} fillOpacity="0.15" />
				<path d={linePath ?? ""} fill="none" stroke={color} />
				{active && (
					<>
						<line
							className="stroke-muted-foreground"
							x1={x(active.date)}
							x2={x(active.date)}
							y1={margin.top}
							y2={y(0)}
						/>
						<circle cx={x(active.date)} cy={y(active.value)} r="3" fill={color} />
					</>
				)}
			</svg>
			{active && (
				<div
					className="pointer-events-none absolute top-0 rounded-md border bg-popover px-2 py-1 whitespace-nowrap text-popover-foreground"
					style={{
						left: x(active.date),
						transform: `translateX(${x(active.date) > width / 2 ? "calc(-100% - 8px)" : "8px"})`,
					}}
				>
					{time(active.date)} · {label}{" "}
					<span className="font-mono font-medium">{active.value}%</span>
				</div>
			)}
		</div>
	);
}
