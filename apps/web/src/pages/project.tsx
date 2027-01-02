import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Pencil, Trash2 } from "lucide-react";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { toast } from "sonner";

import { Confirm } from "@/components/confirm.tsx";
import { Dot } from "@/components/option.tsx";
import { Detail, Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card, CardContent } from "@/components/ui/card.tsx";
import { Input } from "@/components/ui/input.tsx";
import { ColorPicker } from "@/features/projects/color-picker.tsx";
import { Secrets } from "@/features/projects/secrets.tsx";
import { containerHref } from "@/lib/api/v1/containers/index.ts";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";
import { statusColor } from "@/lib/features/containers/list/status.ts";
import { formatDateTime } from "@/lib/format.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export default function Project() {
	const { id = "" } = useParams();
	return <View key={id} id={id} />;
}

function View({ id }: { id: string }) {
	const { isAdmin } = useDashboard();
	const navigate = useNavigate();
	const queries = useQueryClient();
	const project = useQuery({ queryKey: ["projects", id], queryFn: () => projectsApi.get(id) });
	const containers = useQuery({
		queryKey: ["projects", id, "containers"],
		queryFn: () => projectsApi.listContainers(id),
		staleTime: 0,
	});
	// The fields of an edit in progress.
	const [edit, setEdit] = useState<{ name: string; description: string; color: string } | null>(
		null
	);

	const changed = async () => {
		await queries.invalidateQueries({ queryKey: ["dashboard"] });
		await queries.invalidateQueries({ queryKey: ["projects"] });
	};
	const update = useMutation({
		mutationFn: (next: NonNullable<typeof edit>) =>
			projectsApi.update(id, {
				name: next.name.trim(),
				description: next.description.trim() || undefined,
				color: next.color,
			}),
		onSuccess: async () => {
			await changed();
			setEdit(null);
		},
	});
	const remove = useMutation({
		mutationFn: () => projectsApi.delete(id),
		onSuccess: async () => {
			await queries.invalidateQueries({ queryKey: ["dashboard"] });
			await navigate("/dashboard/projects");
		},
		onError: (error) => toast.error(error.message),
	});

	if (project.error) return <p className="text-destructive">{project.error.message}</p>;
	const p = project.data;
	if (!p) return <p className="text-muted-foreground">Loading…</p>;
	const list = containers.data ?? [];

	return (
		<div className="space-y-4">
			<Link
				to="/dashboard/projects"
				className="inline-flex items-center gap-1.5 text-muted-foreground"
			>
				<ArrowLeft className="size-3.5" /> Projects
			</Link>

			<Card>
				<CardContent>
					{edit ? (
						<form
							className="space-y-3"
							onSubmit={(e) => {
								e.preventDefault();
								if (edit.name.trim()) update.mutate(edit);
							}}
						>
							<ColorPicker value={edit.color} onChange={(color) => setEdit({ ...edit, color })} />
							<Input
								aria-label="Project name"
								value={edit.name}
								onChange={(e) => setEdit({ ...edit, name: e.target.value })}
							/>
							<Input
								aria-label="Description"
								placeholder="Description (optional)"
								value={edit.description}
								onChange={(e) => setEdit({ ...edit, description: e.target.value })}
							/>
							{update.error && <p className="text-destructive">{update.error.message}</p>}
							<div className="flex gap-2">
								<Button type="submit" disabled={!edit.name.trim() || update.isPending}>
									Save
								</Button>
								<Button type="button" variant="outline" onClick={() => setEdit(null)}>
									Cancel
								</Button>
							</div>
						</form>
					) : (
						<div className="flex flex-wrap items-center justify-between gap-3">
							<div className="flex items-center gap-3">
								<Dot color={p.color} />
								<div>
									<h1 className="text-sm font-semibold">{p.name}</h1>
									{p.description && <p className="text-muted-foreground">{p.description}</p>}
								</div>
							</div>
							{isAdmin && (
								<div className="flex gap-2">
									<Button
										variant="outline"
										onClick={() =>
											setEdit({ name: p.name, description: p.description, color: p.color })
										}
									>
										<Pencil /> Edit
									</Button>
									<Confirm
										trigger={
											<Button variant="destructive" disabled={remove.isPending}>
												<Trash2 /> Delete
											</Button>
										}
										title="Delete project?"
										description={`This permanently deletes ${p.name} and its network ${p.network_name}. Containers in this network lose their project.`}
										action="Delete Project"
										onConfirm={() => remove.mutate()}
									/>
								</div>
							)}
						</div>
					)}
				</CardContent>
			</Card>

			<div className="grid items-start gap-4 lg:grid-cols-3">
				<Panel title="Details">
					<Detail label="Network">{p.network_name}</Detail>
					<Detail label="Created">{formatDateTime(p.created_at)}</Detail>
					<Detail label="Updated">{formatDateTime(p.updated_at)}</Detail>
				</Panel>
				<Panel title={`Containers (${list.length})`} className="lg:col-span-2">
					{containers.error && <p className="text-destructive">{containers.error.message}</p>}
					{containers.isSuccess && list.length === 0 && (
						<p className="text-muted-foreground">No containers in this project's network</p>
					)}
					{list.map((c) => (
						<div key={c.id} className="flex items-center gap-3">
							<span
								className={`size-2 shrink-0 rounded-full bg-current ${statusColor[c.status]}`}
							/>
							<div className="min-w-0 flex-1">
								<Link to={containerHref(c)} className="font-medium hover:underline">
									{c.name}
								</Link>
								<p className="truncate text-muted-foreground">
									{c.image}
									{c.worker_name && ` · on ${c.worker_name}`}
								</p>
							</div>
						</div>
					))}
				</Panel>
			</div>

			<Secrets projectId={id} />
		</div>
	);
}
