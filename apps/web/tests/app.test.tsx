import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vite-plus/test";

import { App } from "@/App.tsx";

import { serve } from "./setup.ts";

vi.mock("reconnecting-websocket", () => ({
	default: class {
		addEventListener() {}
		close() {}
		send() {}
	},
}));

const admin = { id: "u1", email: "a@example.com", name: "Ada", role: "admin", project_ids: [] };

const overview = (user: object, containers: object[] = []) => ({
	user,
	containers,
	images: [],
	volumes: [],
	networks: [],
	notifications: [],
	projects: [],
});

const signedIn = (user: object = admin, containers: object[] = []) => ({
	"POST /api/v1/auth/refresh": { access_token: "t" },
	"GET /api/v1/dashboard/overview": overview(user, containers),
});

function open(path: string) {
	window.history.pushState({}, "", path);
	render(<App />);
}

const type = (label: string, value: string) =>
	fireEvent.change(screen.getByLabelText(label), { target: { value } });

describe("a visitor without a session", () => {
	it("gets the login page without asking for anything else", async () => {
		const sent = serve({ "POST /api/v1/auth/refresh": new Response(null, { status: 401 }) });
		open("/dashboard/containers");
		await screen.findByRole("button", { name: "Login" });
		expect(window.location.pathname).toBe("/login");
		expect(sent.every((r) => r.path === "/api/v1/auth/refresh")).toBe(true);
	});

	it("is told why signing in failed", async () => {
		serve({
			"POST /api/v1/auth/refresh": new Response(null, { status: 401 }),
			"POST /api/v1/auth/login": Response.json({ detail: "account locked" }, { status: 401 }),
		});
		open("/login");
		await screen.findByRole("button", { name: "Login" });
		type("Email", "a@example.com");
		type("Password", "secret-password");
		fireEvent.click(screen.getByRole("button", { name: "Login" }));
		expect((await screen.findByRole("alert")).textContent).toBe("account locked");
	});
});

describe("a member", () => {
	it("is sent away from a page of administrators", async () => {
		const sent = serve(signedIn({ ...admin, role: "member" }));
		open("/dashboard/users");
		await screen.findByRole("heading", { name: "Dashboard" });
		expect(window.location.pathname).toBe("/dashboard");
		expect(sent.some((r) => r.path.startsWith("/api/v1/admin"))).toBe(false);
		expect(screen.queryByRole("link", { name: "Settings" })).toBeNull();
	});

	it("has to set a password first when it is due", async () => {
		serve(signedIn({ ...admin, role: "member", force_password_change: true }));
		open("/dashboard");
		await screen.findByRole("heading", { name: "Set a new password" });
	});
});

describe("the list of containers", () => {
	const container = { image: "nginx:1", created: "2027-01-01T00:00:00Z", labels: {} };
	const containers = [
		{ ...container, id: "a", name: "web", status: "running" },
		{ ...container, id: "b", name: "batch", status: "exited", worker_id: "w1" },
	];

	it("is searched and starts a container on its worker", async () => {
		const sent = serve({
			...signedIn(admin, containers),
			"POST /api/v1/containers/b/start": new Response(null, { status: 204 }),
		});
		open("/dashboard/containers");
		await screen.findByRole("link", { name: "web" });
		fireEvent.change(screen.getByPlaceholderText(/Search/), { target: { value: "BAT" } });
		expect(screen.queryByRole("link", { name: "web" })).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "Start batch" }));
		await waitFor(() =>
			expect(sent.map((r) => `${r.method} ${r.path}`)).toContain("POST /api/v1/containers/b/start")
		);
	});

	it("asks before it deletes", async () => {
		serve(signedIn(admin, containers));
		open("/dashboard/containers");
		fireEvent.click(await screen.findByRole("button", { name: "Delete web" }));
		const dialog = await screen.findByRole("alertdialog");
		expect(within(dialog).getByText('Delete "web"?')).toBeDefined();
	});
});
