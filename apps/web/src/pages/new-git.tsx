import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router";

import { Option } from "@/components/option.tsx";
import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { ProviderIcon } from "@/features/git/providers.tsx";
import { gitApi } from "@/lib/api/v1/git/index.ts";
import { providerMeta, type GitProvider } from "@/lib/api/v1/types/git.ts";

const providers: Record<GitProvider, { about: string; hint: string; tokenUrl?: string }> = {
	github: {
		about: "github.com — personal, organization & private repos",
		hint: "Personal Access Token with repo scope",
		tokenUrl: "https://github.com/settings/tokens/new?scopes=repo",
	},
	gitlab: {
		about: "gitlab.com or self-hosted GitLab instance",
		hint: "Personal Access Token with read_repository scope",
		tokenUrl: "https://gitlab.com/-/profile/personal_access_tokens",
	},
	gitea: {
		about: "Self-hosted Gitea or Forgejo instance",
		hint: "Access token: Settings → Applications → Access Tokens",
	},
	bitbucket: {
		about: "bitbucket.org — workspace repositories",
		hint: "App Password — not your account password",
		tokenUrl: "https://bitbucket.org/account/settings/app-passwords/new",
	},
};

export default function NewGit() {
	const queries = useQueryClient();
	const [search] = useSearchParams();
	const asked = search.get("provider");
	const [provider, setProvider] = useState<GitProvider | null>(
		asked && asked in providers ? (asked as GitProvider) : null
	);
	const [form, setForm] = useState({ name: "", token: "", base_url: "", username: "" });

	const create = useMutation({
		mutationFn: (kind: GitProvider) =>
			gitApi.create({
				provider: kind,
				name: form.name.trim(),
				token: form.token.trim(),
				base_url: form.base_url.trim() || undefined,
				username: form.username.trim() || undefined,
			}),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["git-integrations"] }),
	});

	const field = (key: keyof typeof form, label: string, type = "text", placeholder = "") => (
		<div className="space-y-1">
			<Label htmlFor={key}>{label}</Label>
			<Input
				id={key}
				type={type}
				autoComplete={type === "password" ? "new-password" : "off"}
				placeholder={placeholder}
				value={form[key]}
				onChange={(e) => setForm({ ...form, [key]: e.target.value })}
			/>
		</div>
	);

	if (create.isSuccess) {
		return (
			<div className="mx-auto max-w-lg">
				<Panel title="Integration connected">
					<p>
						<strong>{form.name}</strong> is ready. You can now deploy from your repositories.
					</p>
					<div className="flex gap-2">
						<Button variant="outline" nativeButton={false} render={<Link to="/dashboard/git" />}>
							View integrations
						</Button>
						<Button nativeButton={false} render={<Link to="/dashboard/containers/new" />}>
							Deploy from repo
						</Button>
					</div>
				</Panel>
			</div>
		);
	}

	if (!provider) {
		return (
			<div className="mx-auto max-w-lg space-y-3">
				<h1 className="text-lg font-semibold">Choose a provider</h1>
				{(Object.keys(providers) as GitProvider[]).map((p) => (
					<Option
						key={p}
						icon={<ProviderIcon provider={p} className="size-5" />}
						title={providerMeta[p].label}
						description={providers[p].about}
						onClick={() => setProvider(p)}
					/>
				))}
			</div>
		);
	}

	const meta = providerMeta[provider];
	const ready =
		!!form.name.trim() &&
		!!form.token.trim() &&
		(!meta.requiresBaseUrl || !!form.base_url.trim()) &&
		(!meta.requiresUsername || !!form.username.trim());

	function submit(event: FormEvent) {
		event.preventDefault();
		if (ready && provider) create.mutate(provider);
	}

	return (
		<div className="mx-auto max-w-lg space-y-3">
			<h1 className="text-lg font-semibold">{meta.label}</h1>
			<Panel
				title="Enter your credentials"
				action={
					<Button variant="link" size="xs" onClick={() => setProvider(null)}>
						Change
					</Button>
				}
			>
				<form onSubmit={submit} className="space-y-3">
					{field("name", "Integration name", "text", "e.g. My GitHub")}
					{(meta.requiresBaseUrl || provider === "gitlab") &&
						field(
							"base_url",
							provider === "gitlab" ? "Base URL (empty for gitlab.com)" : "Base URL",
							"url",
							"https://git.example.com"
						)}
					{meta.requiresUsername && field("username", "Bitbucket username")}
					{field("token", provider === "bitbucket" ? "App Password" : "Access Token", "password")}
					<p className="text-muted-foreground">{providers[provider].hint}</p>
					{providers[provider].tokenUrl && (
						<a
							href={providers[provider].tokenUrl}
							target="_blank"
							rel="noopener noreferrer"
							className="text-primary hover:underline"
						>
							Create token
						</a>
					)}
					<p className="text-muted-foreground">
						Your token is stored encrypted and never returned by the API.
					</p>
					{create.error && (
						<p role="alert" className="text-destructive">
							{create.error.message}
						</p>
					)}
					<Button type="submit" className="w-full" disabled={!ready || create.isPending}>
						{create.isPending ? "Saving…" : "Save integration"}
					</Button>
				</form>
			</Panel>
		</div>
	);
}
