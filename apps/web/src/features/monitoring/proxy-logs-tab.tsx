import { Fragment, useEffect, useState } from "react";

import { Button } from "@/components/ui/button.tsx";
import { tokenStore } from "@/lib/api/client.ts";

import { LogTable } from "./log-table.tsx";

type Entry = {
	id: number;
	ts: string;
	level: string;
	logger: string;
	msg?: string;
	method?: string;
	uri?: string;
	host?: string;
	status?: number;
	size?: number;
	duration?: number;
	error?: string;
};

const statusColor = (status: number) =>
	status >= 500 ? "text-destructive" : status >= 400 ? "text-warning" : "text-success";

function duration(seconds?: number) {
	if (!seconds) return "";
	if (seconds < 0.001) return `${(seconds * 1_000_000).toFixed(0)}µs`;
	return seconds < 1 ? `${(seconds * 1000).toFixed(1)}ms` : `${seconds.toFixed(2)}s`;
}

function size(bytes?: number) {
	if (!bytes) return "";
	if (bytes < 1024) return `${bytes}B`;
	return bytes < 1024 * 1024
		? `${(bytes / 1024).toFixed(1)}KB`
		: `${(bytes / 1024 / 1024).toFixed(1)}MB`;
}

export function ProxyLogsTab() {
	const [entries, setEntries] = useState<Entry[]>([]);
	const [connected, setConnected] = useState(false);
	const [error, setError] = useState<Error | null>(null);

	useEffect(() => {
		let id = 0;
		const source = new EventSource(
			`/api/v1/system/traefik-logs?tail=100&token=${encodeURIComponent(tokenStore.get() ?? "")}`
		);
		source.onopen = () => {
			setConnected(true);
			setError(null);
		};
		source.onmessage = (e: MessageEvent<string>) => {
			try {
				const entry = JSON.parse(e.data) as Entry;
				// Clients that hang up are no fault of the proxy.
				const noise = [entry.msg, entry.error].some(
					(text) => text?.includes("context canceled") || text?.includes("incomplete response")
				);
				if (!noise) setEntries((old) => [{ ...entry, id: id++ }, ...old].slice(0, 500));
			} catch {
				// Not a log entry.
			}
		};
		source.addEventListener("error", (e) => {
			setConnected(false);
			try {
				const data = JSON.parse((e as MessageEvent<string>).data) as { error?: string };
				setError(new Error(data.error ?? "Unknown error"));
			} catch {
				// A lost connection, the browser reconnects.
			}
		});
		return () => source.close();
	}, []);

	return (
		<div className="space-y-3">
			<div className="flex items-center gap-3">
				<span className={connected ? "text-success" : "text-muted-foreground"}>
					{connected ? "● Live" : "Disconnected"}
				</span>
				<span className="text-muted-foreground ml-auto">{entries.length} entries</span>
				<Button variant="outline" onClick={() => setEntries([])}>
					Clear
				</Button>
			</div>
			<LogTable
				columns={["Time", "Level", "Method", "Logger / URI", "Status", "Size", "Duration"]}
				empty={connected ? "Waiting for logs…" : "Connecting…"}
				error={error}
				rows={entries.map((entry) => ({
					key: String(entry.id),
					cells: [
						new Date(entry.ts).toLocaleTimeString("de-DE"),
						<span key="level" className={entry.level === "error" ? "text-destructive" : ""}>
							{entry.level}
						</span>,
						entry.method,
						<Fragment key="uri">
							<span className="text-muted-foreground block">
								{entry.method ? entry.host : entry.logger}
							</span>
							{entry.method ? entry.uri : entry.msg}
							{entry.error && <span className="text-destructive block">{entry.error}</span>}
						</Fragment>,
						entry.status ? (
							<span key="status" className={statusColor(entry.status)}>
								{entry.status}
							</span>
						) : (
							""
						),
						size(entry.size),
						duration(entry.duration),
					],
				}))}
			/>
		</div>
	);
}
