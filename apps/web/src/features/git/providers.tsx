import { SiBitbucket, SiGitea, SiGithub, SiGitlab } from "@icons-pack/react-simple-icons";
import { GitBranch } from "lucide-react";

import { providerMeta, type GitProvider } from "@/lib/api/v1/types/git.ts";

const icons: Record<string, typeof SiGithub> = {
	github: SiGithub,
	gitlab: SiGitlab,
	gitea: SiGitea,
	forgejo: SiGitea,
	bitbucket: SiBitbucket,
};

export const providerLabel = (provider: string) =>
	providerMeta[provider as GitProvider]?.label ?? provider;

export function ProviderIcon({
	provider,
	className = "size-4",
}: {
	provider: string;
	className?: string;
}) {
	const Icon = icons[provider] ?? GitBranch;
	return <Icon className={`shrink-0 ${className}`} />;
}
