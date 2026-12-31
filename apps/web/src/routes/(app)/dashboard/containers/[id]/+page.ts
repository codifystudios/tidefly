import { containersApi } from "#lib/api/v1/containers/index.ts";

import type { PageLoad } from "./$types";

export const load: PageLoad = async ({ params, url, fetch }) => {
	const worker = url.searchParams.get("worker") ?? undefined;
	const container = await containersApi.get(params.id, worker, fetch);
	return { container };
};
