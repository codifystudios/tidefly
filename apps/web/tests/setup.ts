// A server for the dashboard: it answers the routes a test names and keeps the
// requests they sent.
import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vite-plus/test";

import { tokenStore } from "@/lib/api/client.ts";

export type Sent = { method: string; path: string; body: unknown };

export function serve(routes: Record<string, unknown>): Sent[] {
	const sent: Sent[] = [];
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

// jsdom has neither, the layout asks for both.
window.matchMedia ??= (query) =>
	({
		matches: false,
		media: query,
		addEventListener: () => {},
		removeEventListener: () => {},
	}) as unknown as MediaQueryList;
globalThis.ResizeObserver ??= class {
	observe() {}
	unobserve() {}
	disconnect() {}
};

afterEach(() => {
	cleanup();
	tokenStore.clear();
});
