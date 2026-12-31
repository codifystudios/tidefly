// Calls of the API, typed by schema.d.ts. A path, parameter or body field the
// API does not have fails at compile time.
import { request } from "./client.ts";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];

type Method = "get" | "post" | "put" | "patch" | "delete";
type Paths<M extends Method> = {
	[P in keyof paths]: paths[P][M] extends { responses: unknown } ? P : never;
}[keyof paths];
type Operation<P extends keyof paths, M extends Method> = paths[P][M];

type PathArgs<O> = O extends { parameters: { path: infer P } } ? { path: P } : { path?: never };
type QueryArgs<O> = O extends { parameters: { query?: infer Q } }
	? { query?: Q }
	: { query?: never };
type BodyArgs<O> = O extends { requestBody: { content: { "application/json": infer B } } }
	? { body: B }
	: O extends { requestBody?: never }
		? { body?: never }
		: O extends { requestBody?: { content: { "application/json": infer B } } }
			? { body?: B }
			: { body?: never };
type Args<O> = PathArgs<O> & QueryArgs<O> & BodyArgs<O> & { fetch?: typeof fetch };
type Rest<A> = Record<never, never> extends A ? [args?: A] : [args: A];

export type Result<O> = O extends { responses: infer R }
	? R extends { 200: { content: { "application/json": infer B } } }
		? B
		: R extends { 201: { content: { "application/json": infer B } } }
			? B
			: void
	: never;

type Values = Record<string, string | number | boolean | null | undefined>;

// A colon or an at sign stays as it is: the router would hand on the escape.
const segment = (value: unknown) =>
	encodeURIComponent(String(value)).replaceAll("%3A", ":").replaceAll("%40", "@");

export function url(path: string, args: { path?: Values; query?: Values } = {}): string {
	const filled = path.replace(/\{(\w+)\}/g, (_, name: string) => segment(args.path?.[name]));
	const query = new URLSearchParams();
	for (const [name, value] of Object.entries(args.query ?? {})) {
		if (value !== undefined && value !== null && value !== "") query.set(name, String(value));
	}
	const search = query.toString();
	return search ? `${filled}?${search}` : filled;
}

function call(method: Method) {
	return <T>(
		path: string,
		args: { path?: Values; query?: Values; body?: unknown; fetch?: typeof fetch } = {}
	) =>
		request<T>(
			url(path, args),
			{ method: method.toUpperCase(), body: JSON.stringify(args.body) },
			args.fetch
		);
}

type Caller<M extends Method> = <P extends Paths<M>>(
	path: P,
	...args: Rest<Args<Operation<P, M>>>
) => Promise<Result<Operation<P, M>>>;

export const api = {
	get: call("get") as Caller<"get">,
	post: call("post") as Caller<"post">,
	put: call("put") as Caller<"put">,
	patch: call("patch") as Caller<"patch">,
	delete: call("delete") as Caller<"delete">,
};
