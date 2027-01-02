import {
	networksContainers,
	networksDelete,
	networksGet,
	networksList,
} from "@/lib/api/generated/sdk.gen.ts";

export const networksApi = {
	list: () => networksList(),
	get: (id: string) => networksGet({ path: { id } }),
	containers: (id: string) => networksContainers({ path: { id } }),
	delete: (id: string) => networksDelete({ path: { id } }),
};
