import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { admin, member, open, serve, signedIn } from "./setup.ts";

const button = (name: string | RegExp) => screen.getByRole("button", { name });
const click = (name: string | RegExp) => fireEvent.click(button(name));
const press = async (name: string | RegExp) =>
	fireEvent.click(await screen.findByRole("button", { name }));
const type = (field: HTMLElement, value: string) => fireEvent.change(field, { target: { value } });

const projects = [
	{ id: "p1", name: "shop", color: "#000", network_name: "tf-shop" },
	{ id: "p2", name: "blog", color: "#000", network_name: "tf-blog" },
];
const secrets = [{ name: "api-token", version: 1, services: [] }];

const routes = (user = admin) => ({
	...signedIn(user, { projects }),
	"GET /api/v1/projects": projects,
	"GET /api/v1/agent/workers": [],
	"GET /api/v1/system/info": {},
	"GET /api/v1/projects/p1/secrets": secrets,
	"GET /api/v1/projects/p2/secrets": secrets,
});

// The sidebar names the projects too, the wizard shows their network.
const project = /tf-shop/;

// Goes through the wizard up to the variables of an image.
async function configure() {
	open("/dashboard/containers/new");
	await press(/Container Image/);
	type(screen.getByLabelText("Image"), "ghcr.io/acme/web:2");
	click("Continue");
	await press(project);
}

// Opens a list and takes one of its entries, as a pointer would.
async function choose(label: string, option: string) {
	const trigger = screen.getByLabelText(label);
	fireEvent.mouseDown(trigger);
	const entry = await screen.findByRole("option", { name: option });
	fireEvent.pointerDown(entry, { pointerType: "mouse" });
	fireEvent.mouseUp(entry);
	fireEvent.click(entry);
	await waitFor(() => expect(trigger.textContent).toContain(option));
}

async function addSecret() {
	click("Add variable");
	type(screen.getByLabelText("Variable name"), "TOKEN");
	await choose("Kind of TOKEN", "Secret");
	await choose("Secret for TOKEN", "api-token");
}

describe("the deploy wizard", () => {
	it("sends the image with the chosen secret", async () => {
		const sent = serve({ ...routes(), "POST /api/v1/manifest": {} });
		await configure();
		await addSecret();
		click("Deploy");
		await screen.findByText("Service deployed");
		expect(
			sent.find((r) => r.method === "POST" && r.path.endsWith("manifest"))?.body
		).toStrictEqual({
			name: "web",
			project_id: "p1",
			expose: false,
			image: "ghcr.io/acme/web:2",
			env: [{ name: "TOKEN", secret: "api-token" }],
		});
	});

	it("drops a secret when the project changes", async () => {
		serve(routes());
		await configure();
		await addSecret();
		click(/tf-blog/);
		await waitFor(() => expect(button("Deploy")).toHaveProperty("disabled", true));
	});

	it("shows why a deploy failed and lets it be repeated", async () => {
		serve({
			...routes(),
			"POST /api/v1/manifest": Response.json({ detail: "name is taken" }, { status: 409 }),
		});
		await configure();
		click("Deploy");
		await screen.findByText("name is taken");
		expect(button("Deploy")).toHaveProperty("disabled", false);
	});

	it("has a Compose file that can be deployed as it is filled in", async () => {
		const sent = serve({ ...routes(), "POST /api/v1/manifest": {} });
		open("/dashboard/containers/new");
		await press(/Docker Compose/);
		click("Continue");
		await press(project);
		type(screen.getByLabelText("Service Name"), "stack");
		click("Deploy");
		await screen.findByText("Service deployed");
		expect(
			sent.find((r) => r.method === "POST" && r.path.endsWith("manifest"))?.body
		).toMatchObject({ compose: expect.stringMatching(/^services:/), stack_name: "stack" });
	});

	it("names a repository by its path, also in a group of a group", async () => {
		const sent = serve({
			...routes(),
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
		open("/dashboard/containers/new");
		await press(/Git Repository/);
		await press(/lab/);
		await press(/acme\/team\/web-app/);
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

	it("asks for a field only once it applies and shows the credentials", async () => {
		const sent = serve({
			...routes(member),
			"GET /api/v1/templates": [template],
			"GET /api/v1/templates/app": template,
			"POST /api/v1/manifest/from-template": { credentials: { password: "s3cret" } },
		});
		open("/dashboard/containers/templates");
		await press(/An app/);
		const deploy = await screen.findByRole("button", { name: "Deploy App" });
		expect(deploy).toHaveProperty("disabled", false);
		click(/Require a login/);
		expect(deploy).toHaveProperty("disabled", true);
		type(screen.getByLabelText(/^Login/), "ada");
		fireEvent.click(deploy);
		await screen.findByText("s3cret");
		expect(sent.find((r) => r.path.endsWith("from-template"))?.body).toStrictEqual({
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
		const manifest_json = JSON.stringify({
			spec: { container: { env: [{ name: "MODE", value: "test" }] } },
		});
		const labels = { "tidefly.service-id": "s1" };
		const sent = serve({
			...routes(),
			"GET /api/v1/containers/c1": {
				id: "c1",
				name: "web",
				status: "running",
				image: "nginx",
				created: "2027-01-01T00:00:00Z",
				labels,
			},
			"GET /api/v1/manifest/s1": {
				service: { project_id: "p1", status: "running", manifest_json },
			},
			"PATCH /api/v1/manifest/s1": {},
		});
		open("/dashboard/containers/c1?tab=variables");
		type(await screen.findByLabelText("Value of MODE"), "live");
		click("Save and replace containers");
		await screen.findByText(/Saved/);
		expect(sent.find((r) => r.method === "PATCH")?.body).toStrictEqual({
			env: [{ name: "MODE", value: "live" }],
		});
	});
});

describe("the secrets of a project", () => {
	const project = { ...projects[0], description: "", created_at: "2027-01-01T00:00:00Z" };
	const page = (user: typeof admin) => ({
		...routes(user),
		"GET /api/v1/projects/p1": project,
		"GET /api/v1/projects/p1/containers": [],
		"PUT /api/v1/projects/p1/secrets/db": {},
	});

	it("are set by an administrator", async () => {
		const sent = serve(page(admin));
		open("/dashboard/projects/p1");
		await screen.findByText("api-token");
		type(screen.getByLabelText("Secret name"), "db");
		type(screen.getByLabelText("Secret value"), "s3cret");
		click("Add secret");
		await waitFor(() =>
			expect(sent.find((r) => r.method === "PUT")?.body).toStrictEqual({ value: "s3cret" })
		);
	});

	it("are only listed to a member", async () => {
		serve(page(member));
		open("/dashboard/projects/p1");
		await screen.findByText("api-token");
		expect(screen.queryByLabelText("Secret value")).toBeNull();
		expect(screen.queryByRole("button", { name: /Delete|Edit/ })).toBeNull();
	});
});

describe("the mail settings", () => {
	it("keep the stored password when none is typed", async () => {
		const sent = serve({
			...signedIn(),
			"GET /api/v1/admin/settings": { smtp_host: "mail.test", smtp_port: 25 },
			"PATCH /api/v1/admin/settings": {},
		});
		open("/dashboard/settings");
		fireEvent.click(await screen.findByRole("tab", { name: "SMTP" }));
		fireEvent.change(await screen.findByLabelText("From Address"), {
			target: { value: "tidefly@mail.test" },
		});
		fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));
		await waitFor(() =>
			expect(sent.find((r) => r.method === "PATCH")?.body).toEqual({
				smtp_host: "mail.test",
				smtp_port: 25,
				smtp_username: "",
				smtp_from: "tidefly@mail.test",
				smtp_tls_enabled: false,
			})
		);
	});
});
