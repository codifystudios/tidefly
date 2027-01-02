import { describe, expect, it, vi } from "vite-plus/test";

import { request, tokenStore } from "@/lib/api/client.ts";
import { url } from "@/lib/api/typed.ts";
import { isAdminPage } from "@/lib/features/auth/access.ts";

import "./setup.ts";

// Answers each call with the next response and keeps what was asked.
function answers(...responses: Response[]) {
	const calls: { path: string; token?: string }[] = [];
	vi.stubGlobal("fetch", async (path: string, init: RequestInit = {}) => {
		const headers = init.headers as Record<string, string> | undefined;
		calls.push({ path, token: headers?.Authorization });
		return responses.shift();
	});
	return calls;
}

describe("a request", () => {
	it("gets a token first", async () => {
		const calls = answers(Response.json({ access_token: "a" }), Response.json({ ok: true }));
		await expect(request("/api/v1/x")).resolves.toStrictEqual({ ok: true });
		expect(calls).toStrictEqual([
			{ path: "/api/v1/auth/refresh", token: undefined },
			{ path: "/api/v1/x", token: "Bearer a" },
		]);
	});

	it("is repeated once with a new token", async () => {
		tokenStore.set("old");
		const calls = answers(
			new Response(null, { status: 401 }),
			Response.json({ access_token: "new" }),
			new Response(null, { status: 204 })
		);
		await expect(request("/api/v1/x")).resolves.toBeUndefined();
		expect(calls.at(-1)?.token).toBe("Bearer new");
	});

	it("fails with what the API says", async () => {
		tokenStore.set("a");
		answers(Response.json({ detail: "name is taken" }, { status: 409 }));
		await expect(request("/api/v1/x")).rejects.toMatchObject({
			message: "name is taken",
			status: 409,
		});
	});

	it("fills a path and leaves out empty parameters", () => {
		expect(
			url("/c/{id}", { path: { id: "a/b:c@d" }, query: { worker: "", all: false, n: 2 } })
		).toBe("/c/a%2Fb:c@d?all=false&n=2");
	});
});

describe("pages of administrators", () => {
	it("are closed to members", () => {
		for (const path of ["users", "settings", "backups", "servers/1/logs", "projects/new"]) {
			expect(isAdminPage(`/dashboard/${path}`)).toBe(true);
		}
		for (const path of ["projects/1", "containers", "serversx"]) {
			expect(isAdminPage(`/dashboard/${path}`)).toBe(false);
		}
	});
});
