import { useInfiniteQuery } from "@tanstack/react-query";
import { CircleCheck, CircleX } from "lucide-react";
import { useState } from "react";

import { NativeSelect } from "@/components/native-select.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { logsApi } from "@/lib/api/v1/logs/index.ts";

import { date, LogTable } from "./log-table.tsx";

type Filter = { action?: string; success?: "true" | "false" };

export function AuditLogsTab() {
	const [action, setAction] = useState("");
	const [success, setSuccess] = useState<"" | "true" | "false">("");
	const [filter, setFilter] = useState<Filter>({});

	const query = useInfiniteQuery({
		queryKey: ["logs", "audit", filter],
		queryFn: ({ pageParam }) => logsApi.listAudit({ limit: 100, offset: pageParam, ...filter }),
		initialPageParam: 0,
		getNextPageParam: (last, pages) => {
			const loaded = pages.reduce((sum, p) => sum + (p.logs?.length ?? 0), 0);
			return loaded < last.total && last.logs?.length ? loaded : undefined;
		},
		staleTime: 0,
	});
	const entries = query.data?.pages.flatMap((p) => p.logs ?? []) ?? [];
	const total = query.data?.pages[0]?.total ?? 0;

	const apply = (next: "" | "true" | "false") =>
		setFilter({ action: action || undefined, success: next || undefined });

	return (
		<div className="space-y-3">
			<form
				className="flex flex-wrap items-center gap-2"
				onSubmit={(e) => {
					e.preventDefault();
					apply(success);
				}}
			>
				<Input
					className="w-40"
					placeholder="Filter action…"
					value={action}
					onChange={(e) => setAction(e.target.value)}
				/>
				<NativeSelect
					aria-label="Result"
					value={success}
					onChange={(e) => {
						const next = e.target.value as typeof success;
						setSuccess(next);
						apply(next);
					}}
				>
					<option value="">All</option>
					<option value="true">Success</option>
					<option value="false">Failed</option>
				</NativeSelect>
				<Button type="submit" variant="outline">
					Apply
				</Button>
				<Button type="button" variant="outline" onClick={() => void query.refetch()}>
					Refresh
				</Button>
				<span className="text-muted-foreground ml-auto">
					{entries.length} / {total} entries
				</span>
			</form>
			<LogTable
				columns={["Time", "Result", "Action", "User", "Resource", "IP"]}
				empty={query.isPending ? "Loading…" : "No audit logs found"}
				error={query.error}
				more={query.hasNextPage ? total - entries.length : 0}
				onMore={() => void query.fetchNextPage()}
				rows={entries.map((log, i) => ({
					key: `${log.id ?? ""}-${i}`,
					cells: [
						date(log.created_at),
						log.success ? (
							<CircleCheck key="ok" aria-label="Success" className="text-success size-3.5" />
						) : (
							<CircleX key="ok" aria-label="Failed" className="text-destructive size-3.5" />
						),
						log.action,
						log.user_email || log.user_id || "—",
						log.resource_id || "—",
						log.ip_address || "—",
					],
				}))}
			/>
		</div>
	);
}
