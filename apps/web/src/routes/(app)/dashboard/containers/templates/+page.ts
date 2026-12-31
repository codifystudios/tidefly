import { projectsApi } from "#lib/api/index.ts";
import { templatesApi } from "#lib/api/v1/templates/index.ts";

import type { PageLoad } from "./$types";

export const load: PageLoad = async ({ fetch }) => {
	const [summaries, projects] = await Promise.all([
		templatesApi.list(fetch),
		projectsApi.list(fetch),
	]);
	return { summaries: summaries ?? [], projects };
};
