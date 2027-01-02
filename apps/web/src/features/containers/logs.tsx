import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button.tsx";
import { containersApi } from "@/lib/api/v1/containers/index.ts";

import { Console } from "./console.tsx";

type Entry = { id: number; stream: "stdout" | "stderr"; line: string };

function lineColor(line: string) {
	const l = line.toLowerCase();
	if (/\b(error|fatal|fail|exception)\b/.test(l)) return "text-destructive";
	if (/\b(warn|warning)\b/.test(l)) return "text-warning";
	if (/\b(info|notice|note)\b/.test(l)) return "text-info";
	if (/\b(debug|trace)\b/.test(l)) return "text-muted-foreground";
	if (/\b(success|ok|ready|started|running)\b/.test(l)) return "text-success";
	return "";
}

type Props = { containerId: string; containerName: string; status: string; worker?: string };

export function Logs({ containerId, containerName, status, worker }: Props) {
	const [entries, setEntries] = useState<Entry[]>([]);
	const [streaming, setStreaming] = useState(true);
	const [follow, setFollow] = useState(true);
	const view = useRef<HTMLDivElement>(null);

	useEffect(() => {
		let id = 0;
		const source = new EventSource(containersApi.logsUrl(containerId, worker));
		source.addEventListener("log", (e) => {
			try {
				const entry = JSON.parse(e.data) as Omit<Entry, "id">;
				setEntries((old) => [...old.slice(-999), { ...entry, id: id++ }]);
			} catch {
				// Not a line of the log.
			}
		});
		source.addEventListener("done", () => setStreaming(false));
		source.onerror = () => setStreaming(false);
		return () => source.close();
	}, [containerId, worker]);

	useEffect(() => {
		if (follow && view.current) view.current.scrollTop = view.current.scrollHeight;
	}, [entries, follow]);

	return (
		<Console
			title={
				<>
					<span>{containerName}</span>
					<span className={streaming ? "text-success" : "text-muted-foreground"}>
						{streaming ? "● live" : "— ended"}
					</span>
				</>
			}
			action={
				<>
					<span className="text-muted-foreground">{entries.length} lines</span>
					<Button variant="outline" size="xs" onClick={() => setEntries([])}>
						clear
					</Button>
				</>
			}
			footer={
				<>
					<span>● {status} | stdout + stderr</span>
					{follow ? (
						<span>auto-scroll on</span>
					) : (
						<Button variant="outline" size="xs" onClick={() => setFollow(true)}>
							Jump to bottom
						</Button>
					)}
				</>
			}
		>
			<div
				ref={view}
				className="h-130 overflow-y-auto p-4 leading-5"
				onScroll={(e) => {
					const { scrollTop, scrollHeight, clientHeight } = e.currentTarget;
					setFollow(scrollHeight - scrollTop - clientHeight < 40);
				}}
			>
				{entries.length === 0 && <p className="text-muted-foreground">Waiting for logs…</p>}
				{entries.map((entry) => (
					<div key={entry.id} className="flex gap-3">
						<span
							className={entry.stream === "stderr" ? "text-destructive" : "text-muted-foreground"}
						>
							{entry.stream === "stderr" ? "!" : "›"}
						</span>
						<span className={`break-all ${lineColor(entry.line)}`}>{entry.line}</span>
					</div>
				))}
			</div>
		</Console>
	);
}
