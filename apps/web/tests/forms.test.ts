import { fireEvent, screen, waitFor } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vite-plus/test";

import { authApi } from "#lib/api/v1/auth/index.ts";
import { auth } from "#lib/features/auth/auth.svelte.ts";
import ContainerVariables from "#lib/features/containers/ContainerVariables.svelte";
import DeployWizard from "#lib/features/containers/DeployWizard.svelte";
import TemplateDeployWizard from "#lib/features/containers/templates/TemplateDeployWizard.svelte";
import UsageChart from "#lib/features/monitoring/UsageChart.svelte";
import ProjectSecrets from "#lib/features/projects/ProjectSecrets.svelte";
import VolumesList from "#lib/features/volumes/VolumesList.svelte";

import { mount, serve } from "./setup.ts";

vi.mock("$app/navigation", () => ({ goto: vi.fn() }));

const button = (name: string | RegExp) => screen.getByRole("button", { name });
const click = (name: string | RegExp) => fireEvent.click(button(name));
const type = (field: HTMLElement, value: string) => fireEvent.input(field, { target: { value } });

const admin = { id: "u1", email: "a@example.com", name: "Ada", role: "admin" as const };
const member = { ...admin, role: "member" as const, project_ids: ["p1"] };
const projects = [
	{ id: "p1", name: "shop", color: "#000", network_name: "tf-shop" },
	{ id: "p2", name: "blog", color: "#000", network_name: "tf-blog" },
];
const secrets = [{ name: "api-token", version: 1, services: [] }];

function use(user: typeof admin | typeof member) {
	auth.setUser(user as never);
	return { dashboard: { data: { projects }, isPending: false } };
}

const deployRoutes = {
	"GET /api/v1/dashboard/overview": { user: admin, projects },
	"GET /api/v1/projects": projects,
	"GET /api/v1/agent/workers": [],
	"GET /api/v1/system/info": {},
	"GET /api/v1/projects/p1/secrets": secrets,
	"GET /api/v1/projects/p2/secrets": secrets,
};

// Goes through the wizard up to the variables of an image.
async function configure() {
	await click(/Container Image/);
	await type(screen.getByLabelText(/Image/), "ghcr.io/acme/web:2");
	await click("Continue");
	await fireEvent.click(await screen.findByRole("button", { name: /shop/ }));
}

async function addSecret() {
	await click("Add variable");
	await type(screen.getByLabelText("Variable name"), "TOKEN");
	await fireEvent.change(screen.getByLabelText("Kind of TOKEN"), { target: { value: "secret" } });
	const select = screen.getByLabelText("Secret for TOKEN");
	await waitFor(() => expect(select.textContent).toContain("api-token"));
	await fireEvent.change(select, { target: { value: "api-token" } });
}

describe("the deploy wizard", () => {
	it("sends the image with the chosen secret", async () => {
		const sent = serve({ ...deployRoutes, "POST /api/v1/manifest": {} });
		mount(DeployWizard, {}, use(admin));
		await configure();
		await addSecret();
		await click("Deploy");
		await screen.findByText("Service deployed");
		expect(sent.find((r) => r.method === "POST")?.body).toStrictEqual({
			name: "web",
			project_id: "p1",
			expose: false,
			image: "ghcr.io/acme/web:2",
			env: [{ name: "TOKEN", secret: "api-token" }],
		});
	});

	it("drops a secret when the project changes", async () => {
		serve(deployRoutes);
		mount(DeployWizard, {}, use(admin));
		await configure();
		await addSecret();
		await click(/blog/);
		await waitFor(() => expect(button("Deploy")).toHaveProperty("disabled", true));
	});

	it("shows why a deploy failed and lets it be repeated", async () => {
		serve({
			...deployRoutes,
			"POST /api/v1/manifest": Response.json({ detail: "name is taken" }, { status: 409 }),
		});
		mount(DeployWizard, {}, use(admin));
		await configure();
		await click("Deploy");
		await screen.findByText("name is taken");
		expect(button("Deploy")).toHaveProperty("disabled", false);
	});

	it("names a repository by its path, also in a group of a group", async () => {
		const sent = serve({
			...deployRoutes,
			"GET /api/v1/git/integrations": [{ id: "g1", name: "lab", provider: "gitlab" }],
			"GET /api/v1/git/integrations/g1/repositories": [
				{
					name: "Web App",
					full_name: "acme/team/web-app",
					default_branch: "main",
					clone_url: "https://gitlab.example.com/acme/team/web-app.git",
					private: true,
				},
			],
			"GET /api/v1/git/integrations/g1/repositories/acme%2Fteam/web-app/branches": [
				{ name: "main" },
			],
		});
		mount(DeployWizard, {}, use(admin));
		await click(/Git Repository/);
		await fireEvent.click(await screen.findByRole("button", { name: /lab/ }));
		await fireEvent.click(await screen.findByText("acme/team/web-app"));
		await waitFor(() => expect(sent.map((r) => r.path).join()).toContain("acme%2Fteam/web-app"));
		await screen.findByRole("button", { name: /main/ });
	});
});

describe("a template", () => {
	const template = {
		slug: "app",
		name: "App",
		description: "An app",
		category: "web",
		versions: ["1"],
		default_version: "1",
		fields: [
			{ key: "service_name", label: "Name", type: "string", required: true, default: "app" },
			{ key: "auth", label: "Require a login", type: "boolean" },
			{ key: "user", label: "Login", type: "string", required: true, depends_on: "auth" },
		],
	};

	it("asks for a field only once it applies", async () => {
		const sent = serve({
			"GET /api/v1/system/info": {},
			"GET /api/v1/templates/app": template,
			"POST /api/v1/manifest/from-template": {},
		});
		mount(TemplateDeployWizard, { summaries: [template] as never }, use(member));
		await click(/App/);
		const deploy = await screen.findByRole("button", { name: "Deploy App" });
		expect(deploy).toHaveProperty("disabled", false);
		await click(/Require a login/);
		expect(deploy).toHaveProperty("disabled", true);
		await type(screen.getByLabelText(/^Login/), "ada");
		await fireEvent.click(deploy);
		await screen.findByText("Service Deployed");
		expect(sent.find((r) => r.method === "POST")?.body).toStrictEqual({
			slug: "app",
			version: "1",
			fields: { service_name: "app", auth: "true", user: "ada" },
			project_id: "p1",
			expose: false,
		});
	});
});

describe("the variables of a running service", () => {
	it("are saved as edited", async () => {
		const service = {
			project_id: "p1",
			status: "running",
			manifest_json: JSON.stringify({
				spec: { container: { env: [{ name: "MODE", value: "test" }] } },
			}),
		};
		const sent = serve({
			...deployRoutes,
			"GET /api/v1/manifest/s1": { service },
			"PATCH /api/v1/manifest/s1": {},
		});
		mount(ContainerVariables, { serviceId: "s1" });
		await type(await screen.findByLabelText("Value of MODE"), "live");
		await click("Save and replace containers");
		await screen.findByText(/Saved/);
		expect(sent.find((r) => r.method === "PATCH")?.body).toStrictEqual({
			env: [{ name: "MODE", value: "live" }],
		});
	});
});

describe("the secrets of a project", () => {
	it("are set by an administrator", async () => {
		const sent = serve({ ...deployRoutes, "PUT /api/v1/projects/p1/secrets/db": {} });
		use(admin);
		const view = mount(ProjectSecrets, { projectId: "p1" });
		await screen.findByText("api-token");
		const [name, value] = view.container.querySelectorAll("input");
		await type(name, "db");
		await type(value, "s3cret");
		await fireEvent.submit(view.container.querySelector("form") as HTMLFormElement);
		await waitFor(() =>
			expect(sent.find((r) => r.method === "PUT")?.body).toStrictEqual({ value: "s3cret" })
		);
	});

	it("are only listed to a member", async () => {
		serve(deployRoutes);
		use(member);
		const view = mount(ProjectSecrets, { projectId: "p1" });
		await screen.findByText("api-token");
		expect(view.container.querySelector("input")).toBeNull();
		expect(screen.queryByRole("button")).toBeNull();
	});
});

describe("a usage chart", () => {
	it("names the latest value", () => {
		vi.stubGlobal(
			"ResizeObserver",
			class {
				observe() {}
				unobserve() {}
				disconnect() {}
			}
		);
		mount(UsageChart, {
			label: "CPU",
			color: "red",
			points: [
				{ date: new Date("2027-01-01T10:00:00Z"), value: 10 },
				{ date: new Date("2027-01-01T10:01:00Z"), value: 42.5 },
			],
		});
		expect(screen.getByRole("img", { name: "CPU, now 42.5%" })).toBeDefined();
	});
});

describe("signing in", () => {
	it("says why the API refused", async () => {
		serve({
			"POST /api/v1/auth/login": Response.json(
				{ detail: "invalid email or password" },
				{ status: 401 }
			),
		});
		await expect(authApi.login({ email: "a@example.com", password: "x" })).rejects.toThrow(
			"invalid email or password"
		);
	});
});

describe("the search of a list", () => {
	it("narrows the volumes by name and driver", async () => {
		const volume = { driver: "local", mountpath: "/data", created_at: "2027-01-01T00:00:00Z" };
		serve({});
		use(admin);
		const volumes = [
			{ ...volume, name: "postgres-data" },
			{ ...volume, name: "uploads", driver: "nfs" },
		];
		mount(VolumesList, {}, { dashboard: { data: { volumes }, isPending: false } });
		await screen.findByText("uploads");
		const search = screen.getByPlaceholderText(/Search/);
		await type(search, "POSTGRES");
		expect(screen.queryByText("uploads")).toBeNull();
		await type(search, "nfs");
		expect(screen.queryByText("postgres-data")).toBeNull();
		expect(screen.getByText("uploads")).toBeDefined();
	});
});
