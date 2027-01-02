import { useMutation, useQueries, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";

import { Confirm } from "@/components/confirm.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card } from "@/components/ui/card.tsx";
import { Input } from "@/components/ui/input.tsx";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@/components/ui/table.tsx";
import { useDashboard } from "@/providers/dashboard.ts";

type Use = { id: string; name: string };

type Props<T> = {
	// Images, volumes or networks; also the key of their queries.
	kind: string;
	title: string;
	items: T[] | undefined;
	error?: Error | null;
	id: (item: T) => string;
	// What the search looks at.
	text: (item: T) => string[];
	columns: { title: string; cell: (item: T) => ReactNode }[];
	usedBy: (id: string) => Promise<Use[] | null>;
	remove: (id: string) => Promise<unknown>;
	warning: (item: T) => { title: string; description: string };
};

export function ResourceTable<T>(props: Props<T>) {
	const { kind, title, items, id, text, columns } = props;
	const { isAdmin } = useDashboard();
	const queries = useQueryClient();
	const [params] = useSearchParams();
	const [search, setSearch] = useState(params.get("q") ?? "");

	const needle = search.toLowerCase();
	const shown = (items ?? []).filter(
		(item) => !needle || text(item).some((t) => t.toLowerCase().includes(needle))
	);
	// Unknown usage keeps the delete button locked.
	const uses = useQueries({
		queries: shown.map((item) => ({
			queryKey: [kind, id(item), "containers"],
			queryFn: async () => (await props.usedBy(id(item))) ?? [],
			staleTime: 0,
		})),
	});

	const remove = useMutation({
		mutationFn: props.remove,
		onSuccess: async () => {
			await queries.invalidateQueries({ queryKey: [kind] });
			await queries.invalidateQueries({ queryKey: ["dashboard"] });
		},
	});
	const failed = props.error ?? remove.error;

	return (
		<div className="space-y-4">
			<div>
				<h1 className="text-lg font-semibold">{title}</h1>
				<p className="text-muted-foreground">{items?.length ?? 0} total</p>
			</div>
			{failed && (
				<p role="alert" className="text-destructive">
					{failed.message}
				</p>
			)}
			<Input
				className="max-w-xs"
				placeholder={`Search ${title.toLowerCase()}...`}
				value={search}
				onChange={(e) => setSearch(e.target.value)}
			/>
			<Card className="py-0">
				<Table>
					<TableHeader>
						<TableRow>
							{columns.map((c) => (
								<TableHead key={c.title}>{c.title}</TableHead>
							))}
							<TableHead>Used by</TableHead>
							{isAdmin && <TableHead className="text-right">Actions</TableHead>}
						</TableRow>
					</TableHeader>
					<TableBody>
						{shown.length === 0 && (
							<TableRow>
								<TableCell
									colSpan={columns.length + 2}
									className="py-10 text-center text-muted-foreground"
								>
									{items ? `No ${title.toLowerCase()} found` : "Loading…"}
								</TableCell>
							</TableRow>
						)}
						{shown.map((item, i) => {
							const used = uses[i]?.data;
							const names = (used ?? []).map((c) => c.name).join(", ");
							const { title: question, description } = props.warning(item);
							const label = `Delete ${text(item)[0] ?? id(item)}`;
							return (
								<TableRow key={id(item)}>
									{columns.map((c) => (
										<TableCell key={c.title}>{c.cell(item)}</TableCell>
									))}
									<TableCell>
										<div className="flex flex-wrap gap-1">
											{used?.map((c) => (
												<Badge
													key={c.id}
													variant="secondary"
													render={<Link to={`/dashboard/containers/${c.id}`} />}
												>
													{c.name}
												</Badge>
											))}
											{!used?.length && <span className="text-muted-foreground">—</span>}
										</div>
									</TableCell>
									{isAdmin && (
										<TableCell className="text-right">
											{used?.length === 0 ? (
												<Confirm
													trigger={
														<Button
															variant="ghost"
															size="icon-sm"
															className="text-destructive"
															aria-label={label}
														>
															<Trash2 />
														</Button>
													}
													title={question}
													description={description}
													onConfirm={() => remove.mutate(id(item))}
												/>
											) : (
												<Button
													variant="ghost"
													size="icon-sm"
													aria-label={label}
													title={names ? `In use by: ${names}` : "Usage unknown"}
													disabled
												>
													<Trash2 />
												</Button>
											)}
										</TableCell>
									)}
								</TableRow>
							);
						})}
					</TableBody>
				</Table>
			</Card>
		</div>
	);
}
