import {
	gitBranches,
	gitCreate,
	gitDelete,
	gitGet,
	gitList,
	gitRepos,
	gitShares,
	gitValidate,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

export const gitApi = {
	// Integrations
	list: () => gitList(),
	get: (id: string) => gitGet({ path: { id } }),
	create: (body: gen.GitCreateInputBody) => gitCreate({ body }),
	delete: (id: string) => gitDelete({ path: { id } }),
	validate: (id: string) => gitValidate({ path: { id } }),
	setShares: (id: string, projectIds: string[]) =>
		gitShares({
			path: { id },
			body: { project_ids: projectIds },
		}),

	// Repositories & Branches
	listRepositories: (id: string) => gitRepos({ path: { id } }),
	listBranches: (id: string, owner: string, repo: string) =>
		gitBranches({
			path: { id, owner, repo },
		}),
};
