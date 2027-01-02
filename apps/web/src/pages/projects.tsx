import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Network, Plus, Trash2 } from "lucide-react";
import { Link } from "react-router";
import { toast } from "sonner";

import { Confirm } from "@/components/confirm.tsx";
import { Dot } from "@/components/option.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card, CardContent } from "@/components/ui/card.tsx";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";
import { formatDate } from "@/lib/format.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export default function Projects() {
	const { projects, isAdmin } = useDashboard();
	const queries = useQueryClient();
	const remove = useMutation({
		mutationFn: (id: string) => projectsApi.delete(id),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["dashboard"] }),
		onError: (error) => toast.error(error.message),
	});
	const add = isAdmin && (
		<Button nativeButton={false} render={<Link to="/dashboard/projects/new" />}>
			<Plus /> New Project
		</Button>
	);

	return (
		<div className="space-y-4">
			<div className="flex items-center justify-between">
				<h1 className="text-lg font-semibold">Projects</h1>
				{add}
			</div>
			{projects.length === 0 && (
				<p className="py-10 text-center text-muted-foreground">
					{isAdmin
						? "No projects yet. A project groups containers in a network of their own."
						: "An administrator can add you to a project."}
				</p>
			)}
			<div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
				{projects.map((p) => (
					<Card key={p.id}>
						<CardContent className="space-y-2">
							<div className="flex items-center gap-2">
								<Dot color={p.color} />
								<Link to={`/dashboard/projects/${p.id}`} className="font-medium hover:underline">
									{p.name}
								</Link>
								{isAdmin && (
									<Confirm
										trigger={
											<Button
												variant="ghost"
												size="icon-sm"
												className="ml-auto text-destructive"
												aria-label={`Delete ${p.name}`}
											>
												<Trash2 />
											</Button>
										}
										title="Delete project?"
										description={`This permanently deletes ${p.name} and its network. Containers in this network lose their project.`}
										action="Delete Project"
										onConfirm={() => remove.mutate(p.id)}
									/>
								)}
							</div>
							{p.description && (
								<p className="line-clamp-2 text-muted-foreground">{p.description}</p>
							)}
							<p className="flex items-center gap-1.5 font-mono text-muted-foreground">
								<Network className="size-3" /> {p.network_name}
							</p>
							<p className="text-muted-foreground">{formatDate(p.created_at)}</p>
						</CardContent>
					</Card>
				))}
			</div>
		</div>
	);
}
