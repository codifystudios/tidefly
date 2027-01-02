import { templatesGet, templatesList } from "@/lib/api/generated/sdk.gen.ts";

export const templatesApi = {
	list: () => templatesList(),
	get: (slug: string) => templatesGet({ path: { slug } }),
};
