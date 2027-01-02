import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router";

import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { ColorPicker, projectColors } from "@/features/projects/color-picker.tsx";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";

export default function NewProject() {
	const navigate = useNavigate();
	const queries = useQueryClient();
	const [name, setName] = useState("");
	const [description, setDescription] = useState("");
	const [color, setColor] = useState(projectColors[0]);

	const create = useMutation({
		mutationFn: () =>
			projectsApi.create({
				name: name.trim(),
				description: description.trim() || undefined,
				color,
			}),
		onSuccess: async (project) => {
			await queries.invalidateQueries({ queryKey: ["dashboard"] });
			await navigate(`/dashboard/projects/${project.id}`);
		},
	});

	const network = name && `tidefly_${name.toLowerCase().replace(/[^a-z0-9_-]/g, "_")}`;

	function submit(event: FormEvent) {
		event.preventDefault();
		if (name.trim()) create.mutate();
	}

	return (
		<div className="max-w-lg space-y-4">
			<h1 className="text-lg font-semibold">New Project</h1>
			<Panel title="A shared network for your containers">
				<form onSubmit={submit} className="space-y-4">
					{create.error && (
						<p role="alert" className="text-destructive">
							{create.error.message}
						</p>
					)}
					<div className="space-y-1">
						<Label htmlFor="name">Name</Label>
						<Input
							id="name"
							placeholder="my-project"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
						{network && (
							<p className="text-muted-foreground">
								Network: <span className="font-mono">{network}</span>
							</p>
						)}
					</div>
					<div className="space-y-1">
						<Label htmlFor="description">Description</Label>
						<Input
							id="description"
							value={description}
							onChange={(e) => setDescription(e.target.value)}
						/>
					</div>
					<ColorPicker value={color} onChange={setColor} />
					<div className="flex gap-2">
						<Button type="submit" disabled={!name.trim() || create.isPending}>
							Create Project
						</Button>
						<Button
							variant="outline"
							nativeButton={false}
							render={<Link to="/dashboard/projects" />}
						>
							Cancel
						</Button>
					</div>
				</form>
			</Panel>
		</div>
	);
}
