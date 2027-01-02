import { describe, expect, it, vi } from "vite-plus/test";

import { ApiError, tokenStore } from "@/lib/api/client.ts";
import { containersApi } from "@/lib/api/v1/containers/index.ts";
import { imagesApi } from "@/lib/api/v1/images/index.ts";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";
import { isAdminPage } from "@/lib/features/auth/access.ts";

import "./setup.ts";

// Answers each call with the next response and keeps what was asked.
function answers(...responses: Response[]) {
	const calls: { path: string; token?: string; body?: string }[] = [];
	vi.stubGlobal("fetch", async (path: string, init: RequestInit = {}) => {
		const headers = init.headers as Record<string, string> | undefined;
		calls.push({ path, token: headers?.Authorization, body: init.body as string | undefined });
		return responses.shift();
	});
	return calls;
}

describe("a request", () => {
	it("gets a token first", async () => {
		tokenStore.clear();
		const calls = answers(Response.json({ access_token: "a" }), Response.json([]));
		await expect(projectsApi.list()).resolves.toStrictEqual([]);
		expect(calls.map((c) => [c.path, c.token])).toStrictEqual([
			["/api/v1/auth/refresh", undefined],
			["/api/v1/projects", "Bearer a"],
		]);
	});

	it("is repeated once with a new token and the same body", async () => {
		tokenStore.set("old");
		const calls = answers(
			new Response(null, { status: 401 }),
			Response.json({ access_token: "new" }),
			new Response(null, { status: 204 })
		);
		await projectsApi.setSecret("p1", "token", "s3cret");
		expect(calls.at(-1)).toStrictEqual({
			path: "/api/v1/projects/p1/secrets/token",
			token: "Bearer new",
			body: '{"value":"s3cret"}',
		});
	});

	// Firefox has no Request.body.
	it("sends the body where a request does not show it", async () => {
		tokenStore.set("a");
		vi.spyOn(Request.prototype, "body", "get").mockReturnValue(undefined as unknown as null);
		const calls = answers(new Response(null, { status: 204 }));
		await projectsApi.setSecret("p1", "token", "s3cret");
		expect(calls[0].body).toBe('{"value":"s3cret"}');
	});

	it("fails with what the API says", async () => {
		tokenStore.set("a");
		answers(Response.json({ detail: "image is in use" }, { status: 409 }));
		const refused = imagesApi.delete("sha256:abc");
		await expect(refused).rejects.toBeInstanceOf(ApiError);
		await expect(refused).rejects.toMatchObject({ message: "image is in use", status: 409 });
	});

	it("keeps a colon in a path and leaves out empty parameters", async () => {
		tokenStore.set("a");
		const calls = answers(new Response(null, { status: 204 }), Response.json({}));
		await imagesApi.delete("sha256:a/b@c");
		await containersApi.get("c1", "");
		expect(calls.map((c) => c.path)).toStrictEqual([
			"/api/v1/images/sha256:a%2Fb@c?force=false",
			"/api/v1/containers/c1",
		]);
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
