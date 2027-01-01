<script lang="ts">
import { scaleLinear, scaleUtc } from "d3-scale";
import { area, curveMonotoneX, line } from "d3-shape";

export type Point = { date: Date; value: number };

// A percentage over time. At least two points make a line.
let { points, label, color }: { points: Point[]; label: string; color: string } = $props();

const height = 160;
const margin = { top: 8, right: 8, bottom: 20, left: 36 };
let width = $state(0);
let hovered = $state<number | null>(null);

const x = $derived(
	scaleUtc(
		[points[0].date, points[points.length - 1].date],
		[margin.left, Math.max(width - margin.right, margin.left)]
	)
);
const y = $derived(
	scaleLinear(
		[0, Math.max(...points.map((p) => p.value), 1) * 1.08],
		[height - margin.bottom, margin.top]
	)
);
const linePath = $derived(
	line<Point>()
		.x((p) => x(p.date))
		.y((p) => y(p.value))
		.curve(curveMonotoneX)(points) ?? ""
);
const areaPath = $derived(
	area<Point>()
		.x((p) => x(p.date))
		.y0(y(0))
		.y1((p) => y(p.value))
		.curve(curveMonotoneX)(points) ?? ""
);
// The history moves on while the pointer rests.
const active = $derived(hovered === null ? undefined : points[hovered]);

const time = (date: Date) =>
	date.toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" });

function hover(e: PointerEvent) {
	const at = x.invert(e.clientX - (e.currentTarget as Element).getBoundingClientRect().left);
	let nearest = 0;
	for (let i = 1; i < points.length; i++) {
		if (Math.abs(+points[i].date - +at) < Math.abs(+points[nearest].date - +at)) nearest = i;
	}
	hovered = nearest;
}
</script>

<div class="relative text-xs" bind:clientWidth={width}>
	<svg
		{width}
		{height}
		role="img"
		aria-label="{label}, now {points[points.length - 1].value}%"
		onpointermove={hover}
		onpointerleave={() => (hovered = null)}
	>
		{#each y.ticks(4) as tick (tick)}
			<line
				class="stroke-border"
				x1={margin.left}
				x2={width - margin.right}
				y1={y(tick)}
				y2={y(tick)}
			/>
			<text
				class="fill-muted-foreground"
				x={margin.left - 6}
				y={y(tick)}
				dy="0.32em"
				text-anchor="end"
			>
				{tick}%
			</text>
		{/each}
		{#each x.ticks(4) as tick (+tick)}
			<text class="fill-muted-foreground" x={x(tick)} y={height - 4} text-anchor="middle">
				{time(tick)}
			</text>
		{/each}
		<path d={areaPath} fill={color} fill-opacity="0.15" />
		<path d={linePath} fill="none" stroke={color} />
		{#if active}
			<line
				class="stroke-muted-foreground"
				x1={x(active.date)}
				x2={x(active.date)}
				y1={margin.top}
				y2={y(0)}
			/>
			<circle cx={x(active.date)} cy={y(active.value)} r="3" fill={color} />
		{/if}
	</svg>
	{#if active}
		<div
			class="bg-popover text-popover-foreground pointer-events-none absolute top-0 rounded-md border px-2 py-1 whitespace-nowrap shadow-sm"
			style="left: {x(active.date)}px; transform: translateX({x(active.date) > width / 2
				? 'calc(-100% - 8px)'
				: '8px'})"
		>
			{time(active.date)} · {label}
			<span class="font-mono font-medium">{active.value}%</span>
		</div>
	{/if}
</div>
