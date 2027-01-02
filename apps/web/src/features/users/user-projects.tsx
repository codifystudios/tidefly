import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { Dot } from "@/components/option.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Checkbox } from "@/components/ui/checkbox.tsx";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover.tsx";
import { adminApi } from "@/lib/api/v1/admin/index.ts";
import type { AdminUser } from "@/lib/api/v1/types/index.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export function UserProjects({ user }: { user: AdminUser }) {
	const { projects } = useDashboard();
	const queries = useQueryClient();
	const assigned = user.project_ids ?? [];
	const [open, setOpen] = useState(false);
	const [selected, setSelected] = useState(assigned);
	const save = useMutation({
		mutationFn: () => adminApi.setUserProjects(user.id, selected),
		onSuccess: async () => {
			await queries.invalidateQueries({ queryKey: ["admin-users"] });
			setOpen(false);
		},
		onError: (error) => toast.error(error.message),
	});
	const dirty = selected.toSorted().join() !== assigned.toSorted().join();

	return (
		<Popover
			open={open}
			onOpenChange={(next) => {
				setOpen(next);
				if (next) setSelected(assigned);
			}}
		>
			<PopoverTrigger render={<Button variant="ghost" size="sm" />}>
				{assigned.length === 0
					? "None"
					: `${assigned.length} ${assigned.length === 1 ? "project" : "projects"}`}
			</PopoverTrigger>
			<PopoverContent>
				<p className="font-medium">Project access of {user.name}</p>
				<div className="max-h-52 space-y-2 overflow-y-auto">
					{projects.length === 0 && <p className="text-muted-foreground">No projects yet</p>}
					{projects.map((project) => (
						<label key={project.id} className="flex items-center gap-2">
							<Checkbox
								checked={selected.includes(project.id)}
								onCheckedChange={(checked) =>
									setSelected(
										checked ? [...selected, project.id] : selected.filter((id) => id !== project.id)
									)
								}
							/>
							<Dot color={project.color} />
							<span className="truncate">{project.name}</span>
						</label>
					))}
				</div>
				<Button size="sm" disabled={!dirty || save.isPending} onClick={() => save.mutate()}>
					Save
				</Button>
			</PopoverContent>
		</Popover>
	);
}
