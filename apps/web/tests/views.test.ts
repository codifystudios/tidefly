import { fireEvent, screen, waitFor } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vite-plus/test";

import { auth } from "#lib/features/auth/auth.svelte.ts";
import DeployWizard from "#lib/features/containers/DeployWizard.svelte";
import ImageList from "#lib/features/images/ImageList.svelte";
import SystemTab from "#lib/features/monitoring/SystemTab.svelte";
import UsersList from "#lib/features/users/UsersList.svelte";

import { mount, serve } from "./setup.ts";

const live = vi.hoisted(() => ({ metrics: (() => {}) as (payload: unknown) => void }));
vi.mock("$app/navigation", () => ({ goto: vi.fn() }));
vi.mock("#lib/stores/ws.svelte.ts", () => ({
	wsStore: {
		on: (...[, fn]: [string, (payload: unknown) => void]) => {
			live.metrics = fn;
			return () => {};
		},
	},
}));

const admin = { id: "u1", email: "a@example.com", name: "Ada", role: "admin" };
const created = "2027-01-01T00:00:00Z";

const search = (value: string) =>
	fireEvent.input(screen.getByPlaceholderText(/Search/), { target: { value } });

describe("the Compose file of the wizard", () => {
	it("can be deployed as it is filled in", async () => {
		const projects = [{ id: "p1", name: "shop", color: "#000", network_name: "tf-shop" }];
		const sent = serve({
			"GET /api/v1/dashboard/overview": { user: admin, projects },
			"GET /api/v1/projects": projects,
			"GET /api/v1/agent/workers": [],
			"GET /api/v1/system/info": {},
			"POST /api/v1/manifest": {},
		});
		auth.setUser(admin as never);
		mount(DeployWizard, {}, { dashboard: { data: { projects } } });
		await fireEvent.click(screen.getByRole("button", { name: /Docker Compose/ }));
		await fireEvent.click(screen.getByRole("button", { name: "Continue" }));
		await fireEvent.click(await screen.findByRole("button", { name: /shop/ }));
		await fireEvent.input(screen.getByLabelText(/Service Name/), { target: { value: "stack" } });
		await fireEvent.click(screen.getByRole("button", { name: "Deploy" }));
		await screen.findByText("Service deployed");
		expect(sent.find((r) => r.method === "POST")?.body).toMatchObject({
			compose: expect.stringMatching(/^services:/),
			stack_name: "stack",
		});
	});
});

describe("the list of images", () => {
	it("is searched by tag", async () => {
		const image = { size: 5e6, created };
		serve({
			"GET /api/v1/images": [
				{ ...image, id: "sha256:aaaaaaaaaaaaaaaaaaaa", tags: ["nginx:1.29"] },
				{ ...image, id: "sha256:bbbbbbbbbbbbbbbbbbbb", tags: ["redis:8"] },
			],
		});
		auth.setUser(admin as never);
		mount(ImageList, {});
		await screen.findByText("redis:8");
		await search("NGINX");
		expect(screen.queryByText("redis:8")).toBeNull();
		expect(screen.getByText("nginx:1.29")).toBeDefined();
	});
});

describe("the list of users", () => {
	it("is searched by name and address", async () => {
		const user = { role: "member", created_at: created, project_ids: [] };
		serve({
			"GET /api/v1/admin/users": {
				users: [
					{ ...user, id: "u2", name: "Grace", email: "grace@example.com" },
					{ ...user, id: "u3", name: "Alan", email: "turing@example.com" },
				],
			},
			"GET /api/v1/projects": [],
		});
		auth.setUser(admin as never);
		mount(UsersList, {});
		await screen.findByText("Grace");
		await search("turing");
		await waitFor(() => expect(screen.queryByText("Grace")).toBeNull());
		expect(screen.getByText("Alan")).toBeDefined();
	});
});

describe("the system tab", () => {
	it("draws the usage once metrics arrive", async () => {
		vi.stubGlobal(
			"ResizeObserver",
			class {
				observe() {}
				unobserve() {}
				disconnect() {}
			}
		);
		mount(SystemTab, {});
		const metrics = { mem_percent: 40, disk_used: 512, disk_total: 2048 };
		live.metrics({ ...metrics, cpu_percent: 10 });
		live.metrics({ ...metrics, cpu_percent: 20 });
		expect(await screen.findByRole("img", { name: "CPU, now 20%" })).toBeDefined();
		expect(screen.getByRole("img", { name: "Memory, now 40%" })).toBeDefined();
		expect(screen.getByRole("img", { name: "Disk, now 25%" })).toBeDefined();
	});
});
