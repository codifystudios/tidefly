// A server for the dashboard: it answers the routes a test names and keeps the
// requests they sent.
import { cleanup, configure, render } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, vi } from "vite-plus/test";

import { App } from "@/App.tsx";
import { tokenStore } from "@/lib/api/client.ts";

export type Sent = { method: string; path: string; query: string; body: unknown };

export function serve(routes: Record<string, unknown>): Sent[] {
	const sent: Sent[] = [];
	vi.stubGlobal("fetch", async (input: string, init: RequestInit = {}) => {
		const method = init.method ?? "GET";
		const [path, query = ""] = input.split("?");
		sent.push({
			method,
			path,
			query,
			body: typeof init.body === "string" ? JSON.parse(init.body) : undefined,
		});
		const key = `${method} ${path}`;
		if (!(key in routes)) return Response.json({ detail: `no route ${key}` }, { status: 404 });
		const answer = routes[key];
		return answer instanceof Response ? answer.clone() : Response.json(answer);
	});
	return sent;
}

// The first test of a file also loads the pages.
configure({ asyncUtilTimeout: 15_000 });

export const admin = {
	id: "u1",
	email: "a@example.com",
	name: "Ada",
	role: "admin",
	project_ids: [] as string[],
};

export const member = { ...admin, role: "member", project_ids: ["p1"] };

// The routes a signed in user needs before any page shows.
export const signedIn = (user: object = admin, data: object = {}) => ({
	"POST /api/v1/auth/refresh": { access_token: "t" },
	"GET /api/v1/dashboard/overview": {
		user,
		containers: [],
		images: [],
		volumes: [],
		networks: [],
		notifications: [],
		projects: [],
		...data,
	},
});

export function open(path: string) {
	window.history.pushState({}, "", path);
	return render(createElement(App));
}

vi.mock("reconnecting-websocket", () => ({
	default: class {
		addEventListener() {}
		close() {}
		send() {}
	},
}));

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
