import { useEffect, useState } from "react";

import { Panel } from "@/components/panel.tsx";
import { ResourcePanel } from "@/features/dashboard/resource-panel.tsx";
import { live, useLive, type Metrics } from "@/lib/live.ts";

import { UsageChart } from "./usage-chart.tsx";

const round = (value: number) => Math.round(value * 10) / 10;

const charts = [
	{ key: "cpu", label: "CPU", color: "var(--chart-1)" },
	{ key: "memory", label: "Memory", color: "var(--chart-2)" },
	{ key: "disk", label: "Disk", color: "var(--chart-3)" },
] as const;

type Sample = { date: Date; cpu: number; memory: number; disk: number };

const gb = (mb: number) => (mb >= 1024 ? `${(mb / 1024).toFixed(1)} GB` : `${mb} MB`);

export function SystemTab() {
	const { metrics } = useLive();
	const [history, setHistory] = useState<Sample[]>([]);

	useEffect(
		() =>
			live.on<Metrics>("system.metrics", (m) => {
				const sample = {
					date: new Date(),
					cpu: round(m.cpu_percent),
					memory: round(m.mem_percent),
					disk: round((m.disk_used / m.disk_total) * 100),
				};
				if ([sample.cpu, sample.memory, sample.disk].some(Number.isNaN)) return;
				setHistory((old) => [...old.slice(-59), sample]);
			}),
		[]
	);

	return (
		<div className="space-y-4">
			<ResourcePanel metrics={metrics} />
			{metrics && (
				<p className="text-muted-foreground">
					Disk: {gb(metrics.disk_used)} / {gb(metrics.disk_total)}
				</p>
			)}
			{history.length < 2 ? (
				<p className="text-muted-foreground">Waiting for measurements…</p>
			) : (
				charts.map((chart) => (
					<Panel key={chart.key} title={`${chart.label} Usage`}>
						<UsageChart
							label={chart.label}
							color={chart.color}
							points={history.map((s) => ({ date: s.date, value: s[chart.key] }))}
						/>
					</Panel>
				))
			)}
		</div>
	);
}
