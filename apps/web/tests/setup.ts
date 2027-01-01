// A server for components: it answers the routes a test names and keeps the
// requests they sent.
import { cleanup, render } from "@testing-library/svelte";
import type { Component } from "svelte";
import { afterEach, vi } from "vite-plus/test";

import { tokenStore } from "#lib/api/client.ts";

import Query from "./Query.svelte";

export type Sent = { method: string; path: string; body: unknown };

export function serve(routes: Record<string, unknown>): Sent[] {
	const sent: Sent[] = [];
	tokenStore.set("token");
	vi.stubGlobal("fetch", async (input: string, init: RequestInit = {}) => {
		const method = init.method ?? "GET";
		const path = input.split("?")[0];
		sent.push({
			method,
			path,
			body: typeof init.body === "string" ? JSON.parse(init.body) : undefined,
		});
		const key = `${method} ${path}`;
		if (!(key in routes)) return Response.json({ detail: `no route ${key}` }, { status: 404 });
		const answer = routes[key];
		return answer instanceof Response ? answer.clone() : Response.json(answer);
	});
	return sent;
}

// Renders a component that loads data, with a cache of its own.
export function mount<P extends Record<string, unknown>>(
	component: Component<P>,
	props: P,
	context: Record<string, unknown> = {}
) {
	return render(Query, {
		props: { component: component as unknown as Component<Record<string, unknown>>, props },
		context: new Map(Object.entries(context)),
	});
}

afterEach(() => {
	cleanup();
	tokenStore.clear();
});
