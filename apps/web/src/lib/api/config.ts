// How the generated client calls the plane.
import { apiFetch, baseUrl } from "./client.ts";
import type { CreateClientConfig } from "./generated/client.gen.ts";

export const createClientConfig: CreateClientConfig = (config) => ({
	...config,
	baseUrl: baseUrl(),
	fetch: apiFetch as typeof fetch,
	throwOnError: true,
	responseStyle: "data",
});
