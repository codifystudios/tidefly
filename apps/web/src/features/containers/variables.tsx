import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";

import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { servicesApi } from "@/lib/api/v1/manifest/index.ts";
import type { EnvVar } from "@/lib/api/v1/types/containers.ts";
import { envComplete, envRows, envVars, type Row } from "@/lib/features/containers/env.ts";

import { EnvEditor } from "./env-editor.tsx";

export function Variables({ serviceId }: { serviceId: string }) {
	const queries = useQueryClient();
	// Never from the cache: saving an old form would undo a later change.
	const query = useQuery({
		queryKey: ["manifest", serviceId],
		queryFn: () => servicesApi.get(serviceId),
		staleTime: 0,
		refetchOnMount: "always",
		// A change is stored once it is rolled out.
		refetchInterval: (q) => (q.state.data?.service.status === "deploying" ? 2000 : false),
	});
	const service = query.data?.service;
	const deploying = service?.status === "deploying";
	const projectId = service?.project_id ?? "";
	const manifest = service?.manifest_json;

	const [rows, setRows] = useState<Row[] | null>(null);
	// The form is filled once, so that a refetch does not undo what is being typed.
	if (!rows && manifest && query.isFetchedAfterMount && !deploying) {
		const env: EnvVar[] = JSON.parse(manifest).spec?.container?.env ?? [];
		setRows(envRows(env));
	}

	const save = useMutation({
		mutationFn: () => servicesApi.update(serviceId, { env: envVars(rows ?? []) }),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["manifest", serviceId] }),
	});

	return (
		<Panel title="Variables of the service">
			{!rows ? (
				<p className="text-muted-foreground">
					{query.isError
						? "The service could not be loaded"
						: deploying
							? "The service is being deployed, its variables show once that is done."
							: "Loading…"}
				</p>
			) : (
				<form
					className="space-y-3"
					onSubmit={(e) => {
						e.preventDefault();
						save.mutate();
					}}
				>
					<EnvEditor rows={rows} onChange={setRows} projectId={projectId} />
					<div className="flex items-center gap-3">
						<Button type="submit" disabled={!envComplete(rows) || save.isPending}>
							Save and replace containers
						</Button>
						{projectId && (
							<Link
								className="text-primary hover:underline"
								to={`/dashboard/projects/${projectId}`}
							>
								Manage secrets
							</Link>
						)}
					</div>
					{save.isSuccess && (
						<p className="text-muted-foreground">
							Saved. The containers are being replaced, find them in the{" "}
							<Link className="text-primary hover:underline" to="/dashboard/containers">
								container list
							</Link>
							.
						</p>
					)}
					{save.error && <p className="text-destructive">{save.error.message}</p>}
				</form>
			)}
		</Panel>
	);
}
