import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { admin, open, serve, signedIn, type Sent } from "./setup.ts";
import { answer, button, click, press } from "./ui.ts";

const service = { "tidefly.service-id": "s1", "tidefly.service": "web" };
const container = (labels: Record<string, string>) => ({
	id: "c1",
	name: "web",
	image: "nginx",
	status: "running",
	labels,
	ports: [],
});
const deletes = (sent: Sent[]) => sent.filter((r) => r.method === "DELETE").map((r) => r.path);

describe("deleting a container", () => {
	const routes = (labels: Record<string, string>) => ({
		...signedIn(admin, { containers: [container(labels)] }),
		"GET /api/v1/containers/c1": container(labels),
		"DELETE /api/v1/manifest/s1": {},
	});

	for (const [where, path] of [
		["its page", "/dashboard/containers/c1"],
		["the list", "/dashboard/containers"],
	]) {
		it(`asks first and deletes the service, on ${where}`, async () => {
			const sent = serve(routes(service));
			open(path);
			await press(/^Delete/);
			await answer("Cancel");
			expect(deletes(sent)).toStrictEqual([]);
			await press(/^Delete/);
			await answer("Delete");
			await waitFor(() => expect(deletes(sent)).toStrictEqual(["/api/v1/manifest/s1"]));
		});

		// Nothing would be sent, and the page would act as if it were gone.
		it(`is not offered without a service, on ${where}`, async () => {
			serve(routes({ "tidefly.project": "p1" }));
			open(path);
			await screen.findByRole("button", { name: /^Stop/ });
			expect(screen.queryByRole("button", { name: /^Delete/ })).toBeNull();
		});
	}

	it("says why it was refused and stays", async () => {
		serve({
			...routes(service),
			"DELETE /api/v1/manifest/s1": Response.json({ detail: "still in use" }, { status: 409 }),
		});
		open("/dashboard/containers/c1");
		await press(/^Delete/);
		await answer("Delete");
		await screen.findByText("still in use");
		expect(window.location.pathname).toBe("/dashboard/containers/c1");
	});
});

describe("deleting a project", () => {
	it("asks first", async () => {
		const project = { id: "p1", name: "shop", color: "#000", network_name: "tf-shop" };
		const sent = serve({
			...signedIn(admin, { projects: [project] }),
			"GET /api/v1/projects": [project],
			"GET /api/v1/projects/p1": project,
			"GET /api/v1/projects/p1/containers": [],
			"GET /api/v1/projects/p1/secrets": [
				{ name: "free", version: 1, services: [] },
				{ name: "used", version: 1, services: [{ id: "s1", name: "web" }] },
			],
			"DELETE /api/v1/projects/p1": {},
			"DELETE /api/v1/projects/p1/secrets/free": {},
		});
		open("/dashboard/projects/p1");
		// A secret that a service reads stays.
		await screen.findByRole("button", { name: "Delete used" });
		expect(screen.getByRole("button", { name: "Delete used" })).toHaveProperty("disabled", true);
		click("Delete free");
		await waitFor(() => expect(deletes(sent)).toStrictEqual(["/api/v1/projects/p1/secrets/free"]));
		click("Delete");
		await answer("Cancel");
		expect(deletes(sent)).toHaveLength(1);
		click("Delete");
		await answer("Delete Project");
		await waitFor(() => expect(deletes(sent)).toContain("/api/v1/projects/p1"));
	});
});

describe("the account of a user", () => {
	const users = {
		users: [{ id: "u2", name: "Bob", email: "b@example.com", role: "member", created_at: "" }],
	};

	it("is deleted only after asking", async () => {
		const sent = serve({
			...signedIn(),
			"GET /api/v1/admin/users": users,
			"DELETE /api/v1/admin/users/u2": {},
		});
		open("/dashboard/users");
		await press("Delete Bob");
		await answer("Cancel");
		expect(deletes(sent)).toStrictEqual([]);
		await press("Delete Bob");
		await answer("Delete");
		await waitFor(() => expect(deletes(sent)).toStrictEqual(["/api/v1/admin/users/u2"]));
	});

	it("is created with the chosen role and shows the temporary password once", async () => {
		const sent = serve({
			...signedIn(),
			"GET /api/v1/admin/users": users,
			"POST /api/v1/admin/users": { temp_password: "tmp-pass-1", user: users.users[0] },
		});
		open("/dashboard/users");
		await press("New User");
		fireEvent.change(await screen.findByLabelText("Full name"), { target: { value: "Cleo" } });
		fireEvent.change(screen.getByLabelText("Email"), { target: { value: "c@example.com" } });
		click("Create User");
		await screen.findByText("tmp-pass-1");
		expect(sent.find((r) => r.method === "POST" && r.path.endsWith("users"))?.body).toStrictEqual({
			name: "Cleo",
			email: "c@example.com",
			role: "member",
		});
	});
});

// Images, volumes and networks share one table.
describe("deleting a volume", () => {
	it("is offered only for an unused one and asks first", async () => {
		const volume = (name: string) => ({ name, driver: "local", created_at: "" });
		const sent = serve({
			...signedIn(),
			"GET /api/v1/volumes": [volume("free"), volume("used")],
			"GET /api/v1/volumes/free/containers": [],
			"GET /api/v1/volumes/used/containers": [{ id: "c1", name: "web" }],
			"DELETE /api/v1/volumes/free": {},
		});
		open("/dashboard/volumes");
		await screen.findByRole("button", { name: "Delete free" });
		// Locked until it is known what uses the volume.
		await waitFor(() => expect(button("Delete free")).toHaveProperty("disabled", false));
		expect(screen.getByRole("button", { name: "Delete used" })).toHaveProperty("disabled", true);
		click("Delete free");
		await answer("Cancel");
		expect(deletes(sent)).toStrictEqual([]);
		click("Delete free");
		await answer("Delete");
		await waitFor(() => expect(deletes(sent)).toStrictEqual(["/api/v1/volumes/free"]));
	});
});

describe("removing a server", () => {
	it("revokes it only after asking", async () => {
		const sent = serve({
			...signedIn(),
			"GET /api/v1/agent/workers": [
				{ id: "w1", name: "edge", status: "connected", cpu_percent: 0, mem_percent: 0 },
			],
			"DELETE /api/v1/agent/workers/w1": {},
		});
		const revoked = () => deletes(sent);
		open("/dashboard/servers");
		await press("Revoke edge");
		await answer("Cancel");
		expect(revoked()).toStrictEqual([]);
		click("Revoke edge");
		await answer("Revoke");
		await waitFor(() => expect(revoked()).toStrictEqual(["/api/v1/agent/workers/w1"]));
	});
});
