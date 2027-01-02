import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useParams } from "react-router";

import { Button } from "@/components/ui/button.tsx";
import { agentApi, type WorkerContainer } from "@/lib/api/v1/agent/index.ts";

type Entry = { id: number; stream: "stdout" | "stderr"; line: string };

const name = (container: WorkerContainer) => container.name.replace(/^\//, "");

function color({ line, stream }: Entry) {
	if (stream === "stderr" || /\b(error|fatal|fail|exception)\b/i.test(line)) return "text-red-400";
	return /\b(warn|warning)\b/i.test(line) ? "text-amber-400" : "text-zinc-300";
}

function Stream({ workerId, container }: { workerId: string; container: WorkerContainer }) {
	const [entries, setEntries] = useState<Entry[]>([]);
	const [streaming, setStreaming] = useState(true);
	const box = useRef<HTMLDivElement>(null);
	const follow = useRef(true);

	useEffect(() => {
		let id = 0;
		const url = agentApi.workerLogsUrl(workerId, container.id);
		const source = new EventSource(`${url}${url.includes("?") ? "&" : "?"}tail=500&follow=true`);
		source.addEventListener("log", (e) => {
			try {
				const entry = JSON.parse((e as MessageEvent<string>).data) as Entry;
				setEntries((old) => [...old.slice(-1999), { ...entry, id: id++ }]);
			} catch {
				// Not a log line.
			}
		});
		source.addEventListener("done", () => setStreaming(false));
		source.onerror = () => setStreaming(false);
		return () => source.close();
	}, [workerId, container.id]);

	useEffect(() => {
		if (follow.current && box.current) box.current.scrollTop = box.current.scrollHeight;
	}, [entries]);

	return (
		<div className="min-w-0 flex-1 overflow-hidden rounded-md border bg-[#0d1117]">
			<div className="flex items-center gap-3 border-b border-zinc-800 px-4 py-2 font-mono text-zinc-400">
				<span>{name(container)}</span>
				<span className={streaming ? "text-green-400" : "text-zinc-600"}>
					{streaming ? "● live" : "ended"}
				</span>
				<span className="ml-auto text-zinc-600">{entries.length} lines</span>
				<Button variant="ghost" size="xs" onClick={() => setEntries([])}>
					Clear
				</Button>
			</div>
			<div
				ref={box}
				className="h-128 overflow-y-auto p-4 font-mono leading-5"
				onScroll={(e) => {
					const { scrollTop, scrollHeight, clientHeight } = e.currentTarget;
					follow.current = scrollHeight - scrollTop - clientHeight < 40;
				}}
			>
				{entries.length === 0 && <p className="text-zinc-600">Waiting for logs…</p>}
				{entries.map((entry) => (
					<p key={entry.id} className={`break-all ${color(entry)}`}>
						{entry.line}
					</p>
				))}
			</div>
		</div>
	);
}

export default function WorkerLogs() {
	const { id = "" } = useParams();
	const workers = useQuery({ queryKey: ["workers"], queryFn: agentApi.listWorkers });
	const containers = useQuery({
		queryKey: ["worker-containers", id],
		queryFn: () => agentApi.listContainers(id),
		refetchInterval: 15_000,
	});
	const [selected, setSelected] = useState<WorkerContainer | null>(null);
	const shown = (containers.data ?? []).filter((c) => c.labels?.["tidefly.internal"] !== "true");

	return (
		<div className="space-y-4">
			<div>
				<h1 className="text-lg font-semibold">Container Logs</h1>
				<p className="text-muted-foreground font-mono">
					{workers.data?.find((w) => w.id === id)?.name}
				</p>
			</div>
			{containers.error && <p className="text-destructive">{containers.error.message}</p>}
			<div className="flex flex-col gap-4 md:flex-row">
				<div className="flex shrink-0 flex-col gap-1 md:w-52">
					{shown.length === 0 && (
						<p className="text-muted-foreground">
							{containers.isPending ? "Loading…" : "No containers"}
						</p>
					)}
					{shown.map((c) => (
						<Button
							key={c.id}
							variant={selected?.id === c.id ? "secondary" : "ghost"}
							className="justify-start font-mono"
							onClick={() => setSelected(c)}
						>
							<span className={c.state === "running" ? "text-success" : "text-muted-foreground"}>
								●
							</span>
							<span className="truncate">{name(c)}</span>
						</Button>
					))}
				</div>
				{selected ? (
					<Stream key={selected.id} workerId={id} container={selected} />
				) : (
					<p className="text-muted-foreground flex-1 rounded-md border py-24 text-center">
						Select a container to stream its logs
					</p>
				)}
			</div>
		</div>
	);
}
