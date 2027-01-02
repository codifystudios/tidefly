import type { Schemas } from "@/lib/api/typed.ts";

export type GitProvider = "github" | "gitlab" | "gitea" | "bitbucket";
export type GitAuthType = "token" | "oauth2";

export type GitIntegration = Schemas["IntegrationResponse"];
export type GitRepository = Schemas["Repository"];
export type GitBranch = Schemas["Branch"];
export type CreateGitIntegrationRequest = Schemas["GitCreateInputBody"];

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
