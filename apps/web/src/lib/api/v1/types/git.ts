import type * as gen from "@/lib/api/generated/types.gen.ts";

export type GitProvider = "github" | "gitlab" | "gitea" | "bitbucket";
export type GitAuthType = "token" | "oauth2";

export type GitIntegration = gen.IntegrationResponse;
export type GitRepository = gen.Repository;
export type GitBranch = gen.Branch;
export type CreateGitIntegrationRequest = gen.GitCreateInputBody;

export const providerMeta: Record<
	GitProvider,
	{
		label: string;
		color: string;
		requiresBaseUrl: boolean;
		requiresUsername: boolean;
	}
> = {
	github: { label: "GitHub", color: "#ffffff", requiresBaseUrl: false, requiresUsername: false },
	gitlab: { label: "GitLab", color: "#fc6d26", requiresBaseUrl: false, requiresUsername: false },
	gitea: {
		label: "Gitea/Forgejo",
		color: "#609926",
		requiresBaseUrl: true,
		requiresUsername: false,
	},
	bitbucket: {
		label: "Bitbucket",
		color: "#0052cc",
		requiresBaseUrl: false,
		requiresUsername: true,
	},
};
