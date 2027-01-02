import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Folder } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Dot } from "@/components/option.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Checkbox } from "@/components/ui/checkbox.tsx";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover.tsx";
import { gitApi } from "@/lib/api/v1/git/index.ts";
import type { GitIntegration } from "@/lib/api/v1/types/git.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export function Share({ integration }: { integration: GitIntegration }) {
	const { projects } = useDashboard();
	const queries = useQueryClient();
	const shared = integration.project_ids ?? [];
	const [open, setOpen] = useState(false);
	const [selected, setSelected] = useState<string[]>([]);

	const save = useMutation({
		mutationFn: () => gitApi.setShares(integration.id, selected),
		onSuccess: async () => {
			await queries.invalidateQueries({ queryKey: ["git-integrations"] });
			toast.success("Sharing updated");
			setOpen(false);
		},
		onError: (error) => toast.error(error.message),
	});
	const dirty = [...selected].sort().join() !== [...shared].sort().join();

	return (
		<Popover
			open={open}
			onOpenChange={(next) => {
				if (next) setSelected(shared);
				setOpen(next);
			}}
		>
			<PopoverTrigger render={<Button variant="ghost" />}>
				<Folder />
				{shared.length === 0
					? "Not shared"
					: `${shared.length} ${shared.length === 1 ? "project" : "projects"}`}
			</PopoverTrigger>
			<PopoverContent align="end" className="w-64">
				<p className="font-medium">Share with Projects</p>
				<p className="text-muted-foreground">Their members can use this integration</p>
				<div className="max-h-52 space-y-1 overflow-y-auto">
					{projects.length === 0 && <p className="text-muted-foreground">No projects yet</p>}
					{projects.map((p) => (
						<label key={p.id} className="flex items-center gap-2 py-1">
							<Checkbox
								checked={selected.includes(p.id)}
								onCheckedChange={(on) =>
									setSelected((old) => (on ? [...old, p.id] : old.filter((id) => id !== p.id)))
								}
							/>
							<Dot color={p.color} />
							<span className="truncate">{p.name}</span>
						</label>
					))}
				</div>
				<Button disabled={!dirty || save.isPending} onClick={() => save.mutate()}>
					Save
				</Button>
			</PopoverContent>
		</Popover>
	);
}
