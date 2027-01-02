import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";

import { CopyField } from "@/components/copy-field.tsx";
import { NativeSelect } from "@/components/native-select.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import type { WebhookProvider } from "@/lib/api/v1/types/webhooks.ts";
import { webhooksApi } from "@/lib/api/v1/webhooks/index.ts";

const guides: Record<WebhookProvider, { label: string; steps: string[] }> = {
	github: {
		label: "GitHub",
		steps: [
			"Open Settings → Webhooks → Add webhook of your repository",
			'Paste the Payload URL into "Payload URL"',
			"Set Content type to application/json",
			'Paste your secret into "Secret"',
			'Choose "Just the push event" and add the webhook',
		],
	},
	gitlab: {
		label: "GitLab",
		steps: [
			"Open Settings → Webhooks of your project",
			'Paste the Payload URL into "URL"',
			'Paste your secret into "Secret token"',
			'Check "Push events" and add the webhook',
		],
	},
	gitea: {
		label: "Gitea / Forgejo",
		steps: [
			"Open Settings → Webhooks → Add Webhook → Gitea",
			'Paste the Payload URL into "Target URL"',
			"Set Content type to application/json",
			'Paste your secret into "Secret"',
			'Choose "Push Events" and add the webhook',
		],
	},
	bitbucket: {
		label: "Bitbucket",
		steps: [
			"Open Repository settings → Webhooks → Add webhook",
			'Paste the Payload URL into "URL"',
			'Check "Repository push" and save',
		],
	},
	generic: {
		label: "Generic",
		steps: [
			"POST to the Payload URL with Content-Type: application/json",
			"Send X-Hub-Signature-256: sha256=<hmac> made with your secret",
			'Send a JSON body with a "ref" or "branch" field',
		],
	},
};

type Props = { projectId: string; open: boolean; onOpenChange: (open: boolean) => void };

function Form({ projectId, onDone }: { projectId: string; onDone: () => void }) {
	const queries = useQueryClient();
	const [name, setName] = useState("");
	const [provider, setProvider] = useState<WebhookProvider>("github");
	const [branch, setBranch] = useState("");

	const create = useMutation({
		mutationFn: () =>
			webhooksApi.create(projectId, {
				name: name.trim(),
				trigger_type: "redeploy",
				provider,
				branch: branch.trim() || undefined,
			}),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["webhooks", projectId] }),
	});

	function submit(event: FormEvent) {
		event.preventDefault();
		if (name.trim()) create.mutate();
	}

	if (create.isSuccess) {
		const webhook = create.data;
		return (
			<div className="space-y-3">
				<CopyField label="Payload URL" value={webhook.url} />
				{webhook.secret && (
					<>
						<p className="text-warning">Copy your secret now — it won't be shown again.</p>
						<CopyField label="Secret" value={webhook.secret} />
					</>
				)}
				<p className="font-medium">Setup steps for {guides[provider].label}</p>
				<ol className="list-decimal space-y-1 pl-5">
					{guides[provider].steps.map((step) => (
						<li key={step}>{step}</li>
					))}
				</ol>
				<Button onClick={onDone}>Done</Button>
			</div>
		);
	}

	return (
		<form onSubmit={submit} className="space-y-3">
			<div className="space-y-1">
				<Label htmlFor="wh-name">Name</Label>
				<Input
					id="wh-name"
					placeholder="e.g. Deploy on push to main"
					value={name}
					onChange={(e) => setName(e.target.value)}
				/>
			</div>
			<div className="space-y-1">
				<Label htmlFor="wh-provider">Git Provider</Label>
				<NativeSelect
					id="wh-provider"
					className="w-full"
					value={provider}
					onChange={(e) => setProvider(e.target.value as WebhookProvider)}
				>
					{Object.entries(guides).map(([value, guide]) => (
						<option key={value} value={value}>
							{guide.label}
						</option>
					))}
				</NativeSelect>
			</div>
			<div className="space-y-1">
				<Label htmlFor="wh-branch">Branch filter (empty = all branches)</Label>
				<Input
					id="wh-branch"
					placeholder="main"
					value={branch}
					onChange={(e) => setBranch(e.target.value)}
				/>
			</div>
			{create.error && (
				<p role="alert" className="text-destructive">
					{create.error.message}
				</p>
			)}
			<Button type="submit" disabled={!name.trim() || create.isPending}>
				{create.isPending ? "Creating…" : "Create & Continue"}
			</Button>
		</form>
	);
}

export function CreateDialog({ projectId, open, onOpenChange }: Props) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Create Webhook</DialogTitle>
				</DialogHeader>
				<Form projectId={projectId} onDone={() => onOpenChange(false)} />
			</DialogContent>
		</Dialog>
	);
}
