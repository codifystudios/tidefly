import {
	projectsContainers,
	projectsCreate,
	projectsDelete,
	projectsGet,
	projectsList,
	projectsSecretsDelete,
	projectsSecretsList,
	projectsSecretsSet,
	projectsUpdate,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

export type Secret = gen.SecretInfo;

export const projectsApi = {
	listSecrets: (id: string) => projectsSecretsList({ path: { id } }),
	setSecret: (id: string, name: string, value: string) =>
		projectsSecretsSet({ path: { id, name }, body: { value } }),
	deleteSecret: (id: string, name: string) => projectsSecretsDelete({ path: { id, name } }),
	list: () => projectsList(),
	get: (id: string) => projectsGet({ path: { id } }),
	create: (body: gen.CreateBody) => projectsCreate({ body }),
	update: (id: string, body: gen.UpdateBody) => projectsUpdate({ path: { id }, body }),
	delete: (id: string) => projectsDelete({ path: { id } }),
	listContainers: (id: string) => projectsContainers({ path: { id } }),
};
