import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { apiFetch, tokenStore } from "@/lib/api/client.ts";

import { admin, open, serve, signedIn } from "./setup.ts";
import { click, press, type } from "./ui.ts";

const refused = () => Response.json({ detail: "no session" }, { status: 401 });
const paths = (sent: { method: string; path: string }[]) =>
	sent.map((r) => `${r.method} ${r.path}`);

describe("signing in", () => {
	async function signIn(path: string) {
		const sent = serve({
			...signedIn(),
			"POST /api/v1/auth/refresh": refused(),
			"POST /api/v1/auth/login": { access_token: "t", user: admin },
		});
		open(path);
		type(await screen.findByLabelText("Email"), "a@example.com");
		type(screen.getByLabelText("Password"), "a-password");
		click("Login");
		return sent;
	}

	it("sends what was typed and opens the dashboard", async () => {
		const sent = await signIn("/login");
		await screen.findByRole("heading", { name: "Dashboard" });
		expect(sent.find((r) => r.path.endsWith("login"))?.body).toStrictEqual({
			email: "a@example.com",
			password: "a-password",
		});
	});

	// A link must not send a person who just signed in to another site.
	for (const target of ["https://evil.example/x", "//evil.example/x", "/\\evil.example"]) {
		it(`does not follow a redirect to ${target}`, async () => {
			await signIn(`/login?redirect=${encodeURIComponent(target)}`);
			await screen.findByRole("heading", { name: "Dashboard" });
			expect(window.location.pathname).toBe("/dashboard");
		});
	}
});

describe("signing out", () => {
	it("ends the session and drops the token", async () => {
		const routes: Record<string, unknown> = { ...signedIn(), "POST /api/v1/auth/logout": {} };
		const sent = serve(routes);
		open("/dashboard");
		fireEvent.mouseDown(await screen.findByRole("button", { name: "Account menu" }));
		fireEvent.click(screen.getByRole("button", { name: "Account menu" }));
		// The plane takes the cookie away with the session.
		routes["POST /api/v1/auth/refresh"] = refused();
		fireEvent.click(await screen.findByRole("menuitem", { name: /Logout/ }));
		await waitFor(() => expect(paths(sent)).toContain("POST /api/v1/auth/logout"));
		await waitFor(() => expect(tokenStore.get()).toBeNull());
	});
});

describe("a session that ran out", () => {
	const request = () =>
		new Request(`${window.location.origin}/api/v1/thing`, {
			method: "POST",
			body: JSON.stringify({ a: 1 }),
		});
	// The route refuses as often as said and then answers.
	const routes = (refusals: number, refresh: unknown) => {
		let calls = 0;
		return {
			"POST /api/v1/auth/refresh": refresh,
			get "POST /api/v1/thing"() {
				return calls++ < refusals ? refused() : { ok: true };
			},
		};
	};

	it("is renewed once and the request repeated as it was", async () => {
		tokenStore.set("old");
		const sent = serve(routes(1, { access_token: "new" }));
		const response = await apiFetch(request());
		expect(response.status).toBe(200);
		expect(paths(sent)).toStrictEqual([
			"POST /api/v1/thing",
			"POST /api/v1/auth/refresh",
			"POST /api/v1/thing",
		]);
		expect(sent[2].body).toStrictEqual({ a: 1 });
	});

	it("fails when it cannot be renewed", async () => {
		tokenStore.set("old");
		serve(routes(1, refused()));
		await expect(apiFetch(request())).rejects.toThrow("Session expired");
		expect(tokenStore.get()).toBeNull();
	});
});

describe("a password that is due", () => {
	it("is only sent once it is long enough and typed twice", async () => {
		const sent = serve({
			...signedIn({ ...admin, force_password_change: true }),
			"POST /api/v1/auth/change-password": {},
		});
		open("/change-password");
		const save = await screen.findByRole("button", { name: "Set new password" });
		type(screen.getByLabelText("Current password"), "temp-1");
		type(screen.getByLabelText("New password"), "short");
		type(screen.getByLabelText("Confirm new password"), "short");
		screen.getByText("Must be at least 8 characters");
		expect(save).toHaveProperty("disabled", true);
		type(screen.getByLabelText("New password"), "long-enough");
		screen.getByText("Passwords do not match");
		expect(save).toHaveProperty("disabled", true);
		type(screen.getByLabelText("Confirm new password"), "long-enough");
		await press("Set new password");
		await waitFor(() =>
			expect(sent.find((r) => r.path.endsWith("change-password"))?.body).toStrictEqual({
				current_password: "temp-1",
				new_password: "long-enough",
			})
		);
	});
});
