import { SiBitbucket, SiGitea, SiGithub, SiGitlab } from "@icons-pack/react-simple-icons";
import { useQuery } from "@tanstack/react-query";
import { Code, GitBranch, Lock } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";

import { Option } from "@/components/option.tsx";
import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { gitApi } from "@/lib/api/v1/git/index.ts";
import type { GitRepository } from "@/lib/api/v1/types/git.ts";

export type Repo = {
	owner: string;
	name: string;
	fullName: string;
	defaultBranch: string;
	cloneUrl: string;
};

const icons: Record<string, typeof SiGithub> = {
	github: SiGithub,
	gitlab: SiGitlab,
	gitea: SiGitea,
	forgejo: SiGitea,
	bitbucket: SiBitbucket,
};

type Props = {
	integrationId: string | null;
	repo: Repo | null;
	branch: string;
	onIntegration: (id: string | null) => void;
	onRepo: (repo: Repo | null) => void;
	onBranch: (branch: string) => void;
};

const empty = <p className="text-muted-foreground py-4 text-center">Nothing found.</p>;
const loading = <p className="text-muted-foreground py-4 text-center">Loading…</p>;

export function GitStep({ integrationId, repo, branch, onIntegration, onRepo, onBranch }: Props) {
	const [repoSearch, setRepoSearch] = useState("");
	const [branchSearch, setBranchSearch] = useState("");
	const [owner, setOwner] = useState("all");

	const integrations = useQuery({ queryKey: ["git-integrations"], queryFn: () => gitApi.list() });
	const repos = useQuery({
		queryKey: ["git-repos", integrationId],
		queryFn: () => gitApi.listRepositories(integrationId ?? ""),
		enabled: !!integrationId,
		staleTime: 60_000,
	});
	const branches = useQuery({
		queryKey: ["git-branches", integrationId, repo?.owner, repo?.name],
		queryFn: () => gitApi.listBranches(integrationId ?? "", repo?.owner ?? "", repo?.name ?? ""),
		enabled: !!integrationId && !!repo,
		staleTime: 30_000,
	});

	const owners = [...new Set((repos.data ?? []).map((r) => r.full_name.split("/")[0]))].sort();
	const shownRepos = (repos.data ?? []).filter(
		(r) =>
			(owner === "all" || r.full_name.startsWith(`${owner}/`)) &&
			r.full_name.toLowerCase().includes(repoSearch.toLowerCase())
	);
	const shownBranches = (branches.data ?? []).filter((b) =>
		b.name.toLowerCase().includes(branchSearch.toLowerCase())
	);

	function pick(r: GitRepository) {
		// The path names the repository; on GitLab the name is a title, and the
		// owner may be a group inside a group.
		const path = r.full_name.split("/");
		onRepo({
			owner: path.slice(0, -1).join("/"),
			name: path[path.length - 1],
			fullName: r.full_name,
			defaultBranch: r.default_branch,
			cloneUrl: r.clone_url,
		});
		onBranch(r.default_branch);
	}

	if (!integrationId) {
		return (
			<Panel title="Select Git Integration">
				{integrations.isPending && loading}
				{integrations.data?.length === 0 && (
					<p className="text-muted-foreground">
						No Git integrations connected.{" "}
						<Link to="/dashboard/git/new" className="text-primary hover:underline">
							Connect a provider
						</Link>
					</p>
				)}
				{(integrations.data ?? []).map((i) => {
					const Icon = icons[i.provider] ?? GitBranch;
					return (
						<Option
							key={i.id}
							icon={<Icon className="size-4" />}
							title={i.name}
							description={i.provider}
							onClick={() => {
								setOwner("all");
								setRepoSearch("");
								setBranchSearch("");
								onIntegration(i.id);
							}}
						/>
					);
				})}
				{integrations.error && <p className="text-destructive">{integrations.error.message}</p>}
			</Panel>
		);
	}

	if (!repo) {
		return (
			<Panel
				title="Select Repository"
				action={
					<Button variant="link" size="xs" onClick={() => onIntegration(null)}>
						Change
					</Button>
				}
			>
				{owners.length > 1 && (
					<div className="flex flex-wrap gap-1.5">
						{["all", ...owners].map((o) => (
							<Button
								key={o}
								size="xs"
								variant={owner === o ? "default" : "outline"}
								aria-pressed={owner === o}
								onClick={() => setOwner(o)}
							>
								{o === "all" ? "All" : o}
							</Button>
						))}
					</div>
				)}
				<Input
					placeholder="Search repositories…"
					value={repoSearch}
					onChange={(e) => setRepoSearch(e.target.value)}
				/>
				<div className="max-h-72 space-y-1 overflow-y-auto">
					{repos.isPending ? loading : shownRepos.length === 0 && empty}
					{shownRepos.map((r) => (
						<Option
							key={r.full_name}
							icon={r.private ? <Lock className="size-3" /> : <Code className="size-3" />}
							title={r.full_name}
							description={r.default_branch}
							onClick={() => pick(r)}
						/>
					))}
				</div>
				{repos.error && <p className="text-destructive">{repos.error.message}</p>}
			</Panel>
		);
	}

	return (
		<Panel
			title="Select Branch"
			action={
				<Button variant="link" size="xs" onClick={() => onRepo(null)}>
					Change repo
				</Button>
			}
		>
			<p className="font-mono">{repo.fullName}</p>
			<Input
				placeholder="Search branches…"
				value={branchSearch}
				onChange={(e) => setBranchSearch(e.target.value)}
			/>
			<div className="max-h-64 space-y-1 overflow-y-auto">
				{branches.isPending ? loading : shownBranches.length === 0 && empty}
				{shownBranches.map((b) => (
					<Option
						key={b.name}
						selected={b.name === branch}
						icon={<GitBranch className="size-3.5" />}
						title={b.name}
						description={b.name === repo.defaultBranch ? "default" : undefined}
						onClick={() => onBranch(b.name)}
					/>
				))}
			</div>
			{branches.error && <p className="text-destructive">{branches.error.message}</p>}
		</Panel>
	);
}
