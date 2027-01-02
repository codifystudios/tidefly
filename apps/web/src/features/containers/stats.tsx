import { useEffect, useState } from "react";

import { Card, CardContent } from "@/components/ui/card.tsx";
import { containersApi } from "@/lib/api/v1/containers/index.ts";

type Stat = {
	cpu_percent: number;
	mem_usage_mb: number;
	mem_limit_mb: number;
	mem_percent: number;
	network_rx_mb: number;
	network_tx_mb: number;
	block_read_mb: number;
	block_write_mb: number;
	pids: number;
};

function color(percent: number) {
	return percent > 80 ? "text-destructive" : percent > 60 ? "text-warning" : "text-success";
}

function Spark({ values }: { values: number[] }) {
	if (values.length < 2) return null;
	const max = Math.max(...values, 1);
	const points = values.map((v, i) => `${(i / (values.length - 1)) * 200},${40 - (v / max) * 40}`);
	return (
		<svg
			viewBox="0 0 200 40"
			preserveAspectRatio="none"
			className={`mt-2 h-8 w-full ${color(values.at(-1) ?? 0)}`}
		>
			<path d={`M${points.join(" L")}`} fill="none" stroke="currentColor" strokeWidth="1.5" />
		</svg>
	);
}

function Row({ label, value }: { label: string; value: string | number }) {
	return (
		<div className="flex justify-between">
			<span className="text-muted-foreground">{label}</span>
			<span className="font-mono">{value}</span>
		</div>
	);
}

type Props = { containerId: string; status: string; worker?: string };

export function Stats({ containerId, status, worker }: Props) {
	const [history, setHistory] = useState<Stat[]>([]);

	useEffect(() => {
		const source = new EventSource(containersApi.statsUrl(containerId, worker));
		source.addEventListener("stats", (e) => {
			try {
				const stat = JSON.parse(e.data) as Stat;
				setHistory((old) => [...old.slice(-29), stat]);
			} catch {
				// Not a measurement.
			}
		});
		return () => source.close();
	}, [containerId, worker]);

	const last = history.at(-1);
	const mb = (value?: number) => (value === undefined ? "—" : `${value.toFixed(2)} MB`);
	const percent = (value?: number) => (value === undefined ? "—" : `${value.toFixed(1)}%`);

	return (
		<div className="space-y-4">
			<div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
				<Card>
					<CardContent>
						<p className="text-muted-foreground">CPU</p>
						<p className="text-2xl font-semibold tabular-nums">{percent(last?.cpu_percent)}</p>
						<Spark values={history.map((s) => s.cpu_percent)} />
					</CardContent>
				</Card>
				<Card>
					<CardContent>
						<p className="text-muted-foreground">Memory</p>
						<p className="text-2xl font-semibold tabular-nums">{percent(last?.mem_percent)}</p>
						<p className="text-muted-foreground">
							{last ? `${last.mem_usage_mb.toFixed(0)} / ${last.mem_limit_mb.toFixed(0)} MB` : "—"}
						</p>
						<Spark values={history.map((s) => s.mem_percent)} />
					</CardContent>
				</Card>
				<Card>
					<CardContent className="space-y-1">
						<p className="text-muted-foreground">Network</p>
						<Row label="↓ RX" value={mb(last?.network_rx_mb)} />
						<Row label="↑ TX" value={mb(last?.network_tx_mb)} />
					</CardContent>
				</Card>
				<Card>
					<CardContent className="space-y-1">
						<p className="text-muted-foreground">Block I/O & PIDs</p>
						<Row label="Read" value={mb(last?.block_read_mb)} />
						<Row label="Write" value={mb(last?.block_write_mb)} />
						<Row label="PIDs" value={last?.pids ?? "—"} />
					</CardContent>
				</Card>
			</div>
			{!last && (
				<p className="text-center text-muted-foreground">
					{status === "running" ? "Connecting to stats stream…" : "Container is not running"}
				</p>
			)}
		</div>
	);
}
