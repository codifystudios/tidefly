import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleCheck, CircleX, Plus, Rocket, ShieldCheck, Trash2 } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";
import { toast } from "sonner";

import { Confirm } from "@/components/confirm.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card, CardContent } from "@/components/ui/card.tsx";
import { ProviderIcon, providerLabel } from "@/features/git/providers.tsx";
import { Share } from "@/features/git/share.tsx";
import { gitApi } from "@/lib/api/v1/git/index.ts";
import { formatDate } from "@/lib/format.ts";

export default function Git() {
	const queries = useQueryClient();
	const query = useQuery({ queryKey: ["git-integrations"], queryFn: () => gitApi.list() });
	const [valid, setValid] = useState<Record<string, boolean>>({});

	const validate = useMutation({
		mutationFn: (id: string) => gitApi.validate(id),
		onSuccess: (result, id) => {
			setValid((old) => ({ ...old, [id]: result.valid }));
			if (result.valid) toast.success("Token valid");
			else toast.error(result.error ?? "Token invalid");
		},
		onError: (error) => toast.error(error.message),
	});
	const remove = useMutation({
		mutationFn: (id: string) => gitApi.delete(id),
		onSuccess: async () => {
			await queries.invalidateQueries({ queryKey: ["git-integrations"] });
			toast.success("Integration deleted");
		},
		onError: (error) => toast.error(error.message),
	});
	const integrations = query.data ?? [];

	return (
		<div className="space-y-4">
			<div className="flex items-center justify-between">
				<h1 className="text-lg font-semibold">Git Integrations</h1>
				<Button nativeButton={false} render={<Link to="/dashboard/git/new" />}>
					<Plus /> Add Integration
				</Button>
			</div>
			{query.error && <p className="text-destructive">{query.error.message}</p>}
			{query.isSuccess && integrations.length === 0 && (
				<p className="py-10 text-center text-muted-foreground">
					No integrations yet. Connect a Git provider to deploy from source.
				</p>
			)}
			{integrations.map((i) => (
				<Card key={i.id}>
					<CardContent className="flex flex-wrap items-center gap-3">
						<ProviderIcon provider={i.provider} />
						<div className="min-w-0 flex-1">
							<div className="flex items-center gap-2">
								<span className="truncate font-medium">{i.name}</span>
								{!i.is_owner && <Badge variant="secondary">Shared</Badge>}
								{valid[i.id] === true && <CircleCheck className="size-3.5 text-success" />}
								{valid[i.id] === false && <CircleX className="size-3.5 text-destructive" />}
							</div>
							<p className="text-muted-foreground">
								{providerLabel(i.provider)}
								{i.base_url ? ` · ${i.base_url}` : ""} · Added {formatDate(i.created_at)}
							</p>
						</div>
						{i.is_owner && <Share integration={i} />}
						<Button
							variant="ghost"
							size="icon"
							aria-label="Deploy from repo"
							nativeButton={false}
							render={<Link to="/dashboard/containers/new" />}
						>
							<Rocket />
						</Button>
						{i.is_owner && (
							<>
								<Button
									variant="ghost"
									size="icon"
									aria-label={`Validate token of ${i.name}`}
									disabled={validate.isPending && validate.variables === i.id}
									onClick={() => validate.mutate(i.id)}
								>
									<ShieldCheck />
								</Button>
								<Confirm
									trigger={
										<Button
											variant="ghost"
											size="icon"
											className="text-destructive"
											aria-label={`Delete ${i.name}`}
										>
											<Trash2 />
										</Button>
									}
									title={`Delete "${i.name}"?`}
									description="This removes the integration, its token and the access of all shared projects. It cannot be undone."
									onConfirm={() => remove.mutate(i.id)}
								/>
							</>
						)}
					</CardContent>
				</Card>
			))}
		</div>
	);
}
