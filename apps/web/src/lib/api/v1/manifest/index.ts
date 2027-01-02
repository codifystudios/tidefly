import {
	manifestCreate,
	manifestDelete,
	manifestExpose,
	manifestFromTemplate,
	manifestGet,
	manifestList,
	manifestRedeploy,
	manifestUpdate,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

export const servicesApi = {
	list: () => manifestList(),
	get: (id: string) => manifestGet({ path: { id } }),
	create: (body: gen.DeployInput) => manifestCreate({ body }),
	createFromTemplate: (body: gen.CreateFromTemplateInputBody) => manifestFromTemplate({ body }),
	update: (id: string, body: gen.ServiceUpdateInputBody) => manifestUpdate({ path: { id }, body }),
	setExpose: (id: string, body: gen.ExposeChange) => manifestExpose({ path: { id }, body }),
	delete: (id: string) => manifestDelete({ path: { id } }),
	redeploy: (id: string, image?: string) => manifestRedeploy({ path: { id }, body: { image } }),
};
