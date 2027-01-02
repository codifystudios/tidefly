import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { live } from "@/lib/live.ts";

import { admin, open, serve, signedIn } from "./setup.ts";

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
	const container = {
		image: "nginx:1",
		created: "2027-01-01T00:00:00Z",
		labels: { "tidefly.service-id": "s1" },
	};
	const containers = [
		{ ...container, id: "a", name: "web", status: "running" },
		{ ...container, id: "b", name: "batch", status: "exited", worker_id: "w1" },
	];

	it("is searched and starts a container on its worker", async () => {
		const sent = serve({
			...signedIn(admin, { containers }),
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

	it("shows what a container is after the plane said it changed", async () => {
		const list = [{ ...containers[0] }];
		serve(signedIn(admin, { containers: list }));
		open("/dashboard/containers");
		await screen.findByRole("button", { name: "Restart web" });
		list[0].status = "exited";
		live.emit("container.updated", { id: "a", status: "exited" });
		await screen.findByRole("button", { name: "Start web" });
		list[0].status = "running";
		live.emit("container.updated", { id: "a", status: "running" });
		await screen.findByRole("button", { name: "Restart web" });
	});

	it("asks before it deletes", async () => {
		serve(signedIn(admin, { containers }));
		open("/dashboard/containers");
		fireEvent.click(await screen.findByRole("button", { name: "Delete web" }));
		const dialog = await screen.findByRole("alertdialog");
		expect(within(dialog).getByText('Delete "web"?')).toBeDefined();
	});
});

describe("the guide on the dashboard", () => {
	it("can be hidden and brought back", async () => {
		serve({ ...signedIn(), "GET /api/v1/agent/workers": [] });
		open("/dashboard");
		await screen.findByText("Getting started");
		fireEvent.click(screen.getByRole("button", { name: "Hide the guide" }));
		expect(screen.queryByText("Getting started")).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "How it works" }));
		expect(screen.getByText("Getting started")).toBeTruthy();
	});
});
