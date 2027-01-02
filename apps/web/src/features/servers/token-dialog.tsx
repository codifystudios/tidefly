import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { CopyField } from "@/components/copy-field.tsx";
import { Button } from "@/components/ui/button.tsx";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
	DialogTrigger,
} from "@/components/ui/dialog.tsx";
import { Input } from "@/components/ui/input.tsx";
import { agentApi } from "@/lib/api/v1/agent/index.ts";
import { formatDateTime } from "@/lib/format.ts";

// The certificate names the host of the dashboard, so the worker has to use it too.
const planeHost = () =>
	window.location.hostname === "localhost" ? "YOUR_PLANE_HOST" : window.location.hostname;

const installCommand = (token: string) =>
	`curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install-agent.sh | sudo PLANE_TOKEN=${token} PLANE_ENDPOINT=${planeHost()}:7443 sh`;

export function TokenDialog() {
	const queries = useQueryClient();
	const [open, setOpen] = useState(false);
	const [label, setLabel] = useState("");
	const create = useMutation({
		mutationFn: () => agentApi.createToken({ label }),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["agent-tokens"] }),
		onError: (error) => toast.error(error.message),
	});

	return (
		<Dialog
			open={open}
			onOpenChange={(next) => {
				setOpen(next);
				// The token is shown once.
				if (next) {
					setLabel("");
					create.reset();
				}
			}}
		>
			<DialogTrigger render={<Button />}>Add Server</DialogTrigger>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Add Server</DialogTitle>
					<DialogDescription>
						Generate a one-time registration token and run the install script on your server.
					</DialogDescription>
				</DialogHeader>
				{create.data ? (
					<div className="space-y-3">
						<p className="text-success">
							Valid until {formatDateTime(create.data.expires_at)}, for one use.
						</p>
						<CopyField label="Registration token" value={create.data.token} />
						<CopyField label="Install command" value={installCommand(create.data.token)} />
						<p className="text-muted-foreground">
							Run it on the new server. The server appears in the list once it has registered.
						</p>
					</div>
				) : (
					<form
						className="space-y-3"
						onSubmit={(e) => {
							e.preventDefault();
							create.mutate();
						}}
					>
						<Input
							aria-label="Label"
							placeholder="Label, e.g. hetzner-fsn1-01 (optional)"
							value={label}
							onChange={(e) => setLabel(e.target.value)}
						/>
						<Button type="submit" disabled={create.isPending}>
							Generate Token
						</Button>
					</form>
				)}
			</DialogContent>
		</Dialog>
	);
}
