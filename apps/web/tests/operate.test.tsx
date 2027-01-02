import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { live } from "@/lib/live.ts";

import { admin, open, serve, signedIn, type Sent } from "./setup.ts";
import { button, click, press, type } from "./ui.ts";

const container = {
	id: "c1",
	name: "web",
	image: "nginx",
	status: "running",
	labels: { "tidefly.service-id": "s1" },
	ports: [],
};
const page = { ...signedIn(), "GET /api/v1/containers/c1": container };
const bodies = (sent: Sent[], method: string) =>
	sent.filter((r) => r.method === method && !r.path.endsWith("refresh")).map((r) => r.body);

describe("access from outside", () => {
	const routes = (manifest: object, base = "") => ({
		...page,
		"GET /api/v1/system/info": { base_domain: base },
		"GET /api/v1/manifest/s1": {
			service: {
				id: "s1",
				name: "web",
				status: "running",
				public_url: "https://web.apps.test",
				manifest_json: JSON.stringify(manifest),
			},
		},
		"PUT /api/v1/manifest/s1/expose": {},
	});
	const access = "/dashboard/containers/c1?tab=access";

	it("is not opened without a domain", async () => {
		serve(routes({ spec: {} }));
		open(access);
		const expose = await screen.findByRole("button", { name: "Expose" });
		expect(expose).toHaveProperty("disabled", true);
		type(screen.getByLabelText("Domain"), "web.apps.test");
		expect(expose).toHaveProperty("disabled", false);
	});

	it("is opened as it was filled in", async () => {
		const sent = serve(routes({ spec: {} }, "apps.test"));
		open(access);
		type(await screen.findByLabelText("Container port"), "8080");
		type(screen.getByLabelText("Allowed addresses (optional)"), "203.0.113.7, 2001:db8::/32");
		await waitFor(() => expect(button("Expose")).toHaveProperty("disabled", false));
		click("Expose");
		await waitFor(() =>
			expect(bodies(sent, "PUT")).toStrictEqual([
				{
					enabled: true,
					protocol: "http",
					port: 8080,
					allow: ["203.0.113.7", "2001:db8::/32"],
				},
			])
		);
	});

	it("changes only the allowed addresses of an open service and closes it", async () => {
		const sent = serve(routes({ spec: { expose: { port: 80, allow: ["203.0.113.7"] } } }));
		open(access);
		type(await screen.findByLabelText("Allowed addresses"), "198.51.100.0/24");
		click("Save");
		await waitFor(() =>
			expect(bodies(sent, "PUT")).toStrictEqual([{ enabled: true, allow: ["198.51.100.0/24"] }])
		);
		await waitFor(() => expect(button("Close access")).toHaveProperty("disabled", false));
		click("Close access");
		await waitFor(() => expect(bodies(sent, "PUT")[1]).toStrictEqual({ enabled: false }));
	});
});

describe("a container of a worker", () => {
	const routes = {
		...page,
		"GET /api/v1/containers/c1/resources": {
			cpu_cores: 1,
			memory_mb: 512,
			restart_policy: "always",
			replicas: 1,
		},
		"PATCH /api/v1/containers/c1/resources": { message: "Limits applied" },
		"POST /api/v1/containers/c1/stop": {},
		"POST /api/v1/containers/c1/restart": {},
		"GET /api/v1/system/info": {},
	};
	const asked = (sent: Sent[]) =>
		sent.filter((r) => r.method !== "GET" && r.path.includes("/containers/")).map((r) => r.query);

	it("is stopped and restarted on that worker", async () => {
		const sent = serve(routes);
		open("/dashboard/containers/c1?worker=w1");
		await press("Restart");
		await waitFor(() => expect(button("Stop")).toHaveProperty("disabled", false));
		click("Stop");
		await waitFor(() => expect(asked(sent)).toStrictEqual(["worker=w1", "worker=w1"]));
	});

	it("keeps its other limits when one is changed, and is warned about a restart", async () => {
		const sent = serve(routes);
		open("/dashboard/containers/c1?worker=w1&tab=resources");
		type(await screen.findByLabelText("Memory in MB"), "192");
		await screen.findByText("Reducing memory restarts the container to apply the new limit.");
		click("Apply & Restart");
		await screen.findByText("Limits applied");
		expect(bodies(sent, "PATCH")[0]).toMatchObject({
			cpu_cores: 1,
			memory_mb: 192,
			restart_policy: "always",
			replicas: 1,
		});
		expect(asked(sent)).toStrictEqual(["worker=w1"]);
	});
});

describe("an update of Tidefly", () => {
	const version = {
		any_update_available: true,
		components: [{ name: "plane", current: "1.0.0", latest: "1.1.0", update_available: true }],
	};
	// The health check answers in turn with what is given, then with the last one.
	const routes = (trigger: Response, ...health: number[]) => {
		let calls = 0;
		return {
			...signedIn(admin, { version }),
			"POST /api/v1/admin/system/update": trigger,
			get "GET /health"() {
				return new Response(null, { status: health[Math.min(calls++, health.length - 1)] });
			},
		};
	};
	const gateway = () => new Response(null, { status: 502 });
	async function update() {
		open("/dashboard");
		await press(/^Update$/);
		await press("Update all");
	}

	it("is done once the plane went away and came back", async () => {
		serve(routes(gateway(), 502, 200));
		await update();
		await screen.findByText("The page reloads shortly.", undefined, { timeout: 8000 });
	});

	it("is not done while the old plane still answers", async () => {
		const sent = serve(routes(gateway(), 200));
		await update();
		await waitFor(
			() => expect(sent.filter((r) => r.path === "/health").length).toBeGreaterThan(1),
			{ timeout: 8000 }
		);
		expect(screen.queryByText("The page reloads shortly.")).toBeNull();
		screen.getByText("Do not close this page.");
	});

	it("shows why it failed", async () => {
		serve(routes(new Response(null, { status: 204 }), 200));
		await update();
		await screen.findByText("Do not close this page.");
		live.emit("deploy.failed", { deploy_id: "system-update", error: "the image is missing" });
		await screen.findByText("the image is missing");
		fireEvent.keyDown(document.body, { key: "Escape" });
	});
});
