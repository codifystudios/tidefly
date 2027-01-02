import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { live } from "@/lib/live.ts";

import { admin, open, serve, signedIn } from "./setup.ts";

const created = "2027-01-01T00:00:00Z";

const search = (value: string) =>
	fireEvent.change(screen.getByPlaceholderText(/^Search/), { target: { value } });

describe("the list of images", () => {
	it("is searched by tag and locks an image that is in use", async () => {
		const image = { size: 5e6, created };
		serve({
			...signedIn(),
			"GET /api/v1/images": [
				{ ...image, id: "sha256:aaaaaaaaaaaaaaaaaaaa", tags: ["nginx:1.29"] },
				{ ...image, id: "sha256:bbbbbbbbbbbbbbbbbbbb", tags: ["redis:8"] },
			],
			"GET /api/v1/images/sha256:aaaaaaaaaaaaaaaaaaaa/containers": [{ id: "c1", name: "web" }],
			"GET /api/v1/images/sha256:bbbbbbbbbbbbbbbbbbbb/containers": [],
		});
		open("/dashboard/images");
		await screen.findByRole("link", { name: "web" });
		expect(screen.getByRole("button", { name: "Delete nginx:1.29" })).toHaveProperty(
			"disabled",
			true
		);
		search("NGINX");
		expect(screen.queryByText("redis:8")).toBeNull();
		expect(screen.getByText("nginx:1.29")).toBeDefined();
	});
});

describe("the list of volumes", () => {
	it("is searched by name and driver and keeps a volume of unknown use", async () => {
		const volume = { driver: "local", mountpath: "/data", created_at: created };
		serve({
			...signedIn(),
			"GET /api/v1/volumes": [
				{ ...volume, name: "postgres-data" },
				{ ...volume, name: "uploads", driver: "nfs" },
			],
		});
		open("/dashboard/volumes");
		await screen.findByText("uploads");
		// The lookup failed, so nothing says the volume is unused.
		expect(screen.getByRole("button", { name: "Delete uploads" })).toHaveProperty("disabled", true);
		search("POSTGRES");
		expect(screen.queryByText("uploads")).toBeNull();
		search("nfs");
		expect(screen.queryByText("postgres-data")).toBeNull();
		expect(screen.getByText("uploads")).toBeDefined();
	});
});

describe("the system tab", () => {
	it("draws the usage once metrics arrive", async () => {
		serve(signedIn({ ...admin, role: "member" }));
		open("/dashboard/monitoring");
		await screen.findByText("Waiting for measurements…");
		const metrics = { mem_percent: 40, disk_used: 512, disk_total: 2048 };
		act(() => {
			live.emit("system.metrics", { ...metrics, at: "2027-01-02T10:00:00Z", cpu_percent: 10 });
			live.emit("system.metrics", { ...metrics, at: "2027-01-02T10:00:15Z", cpu_percent: 20 });
		});
		expect(await screen.findByRole("img", { name: "CPU, now 20%" })).toBeDefined();
		expect(screen.getByRole("img", { name: "Memory, now 40%" })).toBeDefined();
		expect(screen.getByRole("img", { name: "Disk, now 25%" })).toBeDefined();
		// A member sees no logs, so none are asked for.
		expect(screen.queryByRole("tab", { name: "Audit Log" })).toBeNull();
		live.disconnect();
	});
});

describe("the users", () => {
	it("are searched by name and address", async () => {
		const person = (id: string, name: string, email: string) => ({
			id,
			name,
			email,
			role: "member",
			created_at: "2026-01-01T00:00:00Z",
		});
		serve({
			...signedIn(),
			"GET /api/v1/admin/users": {
				users: [person("1", "Grace", "grace@navy.test"), person("2", "Ada", "ada@engine.test")],
			},
		});
		open("/dashboard/users");
		await screen.findByText("Grace");
		const search = screen.getByPlaceholderText("Search users…");
		fireEvent.change(search, { target: { value: "engine" } });
		expect(screen.queryByText("Grace")).toBeNull();
		fireEvent.change(search, { target: { value: "gra" } });
		expect(screen.getByText("Grace")).toBeDefined();
		expect(screen.queryByText("Ada")).toBeNull();
	});
});

describe("the update notice", () => {
	// A fake plane that refuses: nothing is ever updated.
	it("shows a refusal instead of waiting for a restart", async () => {
		const plane = { name: "plane", current: "1.0.0", latest: "1.1.0", update_available: true };
		serve({
			...signedIn(admin, { version: { any_update_available: true, components: [plane] } }),
			"POST /api/v1/admin/system/update": Response.json({ detail: "not now" }, { status: 409 }),
		});
		open("/dashboard");
		fireEvent.click(await screen.findByRole("button", { name: "Update" }));
		fireEvent.click(await screen.findByRole("button", { name: "Update all" }));
		expect(await screen.findByText("not now")).toBeDefined();
	});
});

describe("the list of servers", () => {
	const worker = { status: "connected", cpu_percent: 1, mem_percent: 2, agent_version: "v0.1.0" };
	const page = (workers: object[], more: object = {}) =>
		serve({
			...signedIn(),
			"GET /api/v1/agent/workers": workers,
			"GET /api/v1/agent/tokens": [],
			"GET /api/v1/system/info": {},
			...more,
		});

	it("updates an older agent after asking", async () => {
		const sent = page([{ ...worker, id: "w1", name: "edge", update_available: true }], {
			"POST /api/v1/agent/workers/w1/update": new Response(null, { status: 204 }),
		});
		open("/dashboard/servers");
		fireEvent.click(await screen.findByRole("button", { name: "Update edge" }));
		fireEvent.click(await screen.findByRole("button", { name: "Update" }));
		await waitFor(() =>
			expect(sent.map((r) => `${r.method} ${r.path}`)).toContain(
				"POST /api/v1/agent/workers/w1/update"
			)
		);
	});

	it("says what an update does or did", async () => {
		page([
			{ ...worker, id: "w1", name: "edge", update_available: true, updating: true },
			{ ...worker, id: "w2", name: "core", update_error: "no space left on device" },
		]);
		open("/dashboard/servers");
		await screen.findByText("Updating…");
		expect(screen.getByText("no space left on device")).toBeDefined();
		expect(screen.queryByRole("button", { name: /^Update / })).toBeNull();
	});
});
