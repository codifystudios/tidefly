import { useInfiniteQuery } from "@tanstack/react-query";
import { Fragment, useEffect, useState } from "react";

import { NativeSelect } from "@/components/native-select.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { tokenStore } from "@/lib/api/client.ts";
import { logsApi } from "@/lib/api/v1/logs/index.ts";

import { date, LogTable } from "./log-table.tsx";

// The plane answers with the field names of either spelling.
type Raw = Partial<
	Record<
		| "ID"
		| "id"
		| "CreatedAt"
		| "created_at"
		| "Level"
		| "level"
		| "Message"
		| "message"
		| "Component"
		| "component"
		| "Error"
		| "error",
		string
	>
>;

const color: Record<string, string> = {
	INFO: "text-info",
	WARN: "text-warning",
	ERROR: "text-destructive",
	FATAL: "text-destructive",
};

type Filter = { level?: string; component?: string };

export function AppLogsTab() {
	const [level, setLevel] = useState("");
	const [component, setComponent] = useState("");
	const [filter, setFilter] = useState<Filter>({});
	const [live, setLive] = useState(false);
	const [streamed, setStreamed] = useState<Raw[]>([]);

	const query = useInfiniteQuery({
		queryKey: ["logs", "app", filter],
		queryFn: ({ pageParam }) => logsApi.listApp({ limit: 100, offset: pageParam, ...filter }),
		initialPageParam: 0,
		getNextPageParam: (last, pages) => {
			const loaded = pages.reduce((sum, p) => sum + (p.logs?.length ?? 0), 0);
			return loaded < last.total && last.logs?.length ? loaded : undefined;
		},
		staleTime: 0,
	});

	useEffect(() => {
		if (!live) return;
		const params = new URLSearchParams(filter as Record<string, string>);
		params.set("token", tokenStore.get() ?? "");
		const source = new EventSource(`/api/v1/logs/app/stream?${params}`);
		source.addEventListener("log", (e) => {
			try {
				const entry = JSON.parse(e.data) as Raw;
				setStreamed((old) => [entry, ...old].slice(0, 500));
			} catch {
				// Not a log entry.
			}
		});
		return () => source.close();
	}, [live, filter]);

	const loaded = (query.data?.pages.flatMap((p) => p.logs ?? []) ?? []) as unknown as Raw[];
	const total = (query.data?.pages[0]?.total ?? 0) + streamed.length;
	const entries = [...streamed, ...loaded];

	// The loaded page holds what was streamed until now.
	const apply = (next: { level?: string }) => {
		setStreamed([]);
		setFilter({
			level: (next.level ?? level) || undefined,
			component: component || undefined,
		});
	};

	return (
		<div className="space-y-3">
			<form
				className="flex flex-wrap items-center gap-2"
				onSubmit={(e) => {
					e.preventDefault();
					apply({});
				}}
			>
				<NativeSelect
					aria-label="Level"
					value={level}
					onChange={(e) => {
						setLevel(e.target.value);
						apply({ level: e.target.value });
					}}
				>
					<option value="">All levels</option>
					{Object.keys(color).map((l) => (
						<option key={l}>{l}</option>
					))}
				</NativeSelect>
				<Input
					className="w-40"
					placeholder="Filter component…"
					value={component}
					onChange={(e) => setComponent(e.target.value)}
				/>
				<Button type="submit" variant="outline">
					Apply
				</Button>
				<Button
					type="button"
					variant="outline"
					onClick={() => {
						setStreamed([]);
						void query.refetch();
					}}
				>
					Refresh
				</Button>
				<Button
					type="button"
					variant={live ? "default" : "outline"}
					aria-pressed={live}
					onClick={() => setLive(!live)}
				>
					Live
				</Button>
				<span className="ml-auto text-muted-foreground">
					{entries.length} / {total} entries
				</span>
			</form>
			<LogTable
				columns={["Time", "Level", "Component", "Message"]}
				empty={query.isPending ? "Loading…" : "No logs found"}
				error={query.error}
				more={query.hasNextPage ? total - entries.length : 0}
				onMore={() => void query.fetchNextPage()}
				rows={entries.map((raw, i) => {
					const levelName = raw.Level ?? raw.level ?? "";
					const error = raw.Error ?? raw.error;
					return {
						key: `${raw.ID ?? raw.id ?? ""}-${i}`,
						cells: [
							date(raw.CreatedAt ?? raw.created_at),
							<span key="level" className={color[levelName]}>
								{levelName}
							</span>,
							raw.Component ?? raw.component,
							<Fragment key="message">
								{raw.Message ?? raw.message}
								{error && <span className="block text-destructive">{error}</span>}
							</Fragment>,
						],
					};
				})}
			/>
		</div>
	);
}
