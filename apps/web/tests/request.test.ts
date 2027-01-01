import { describe, expect, it } from "vite-plus/test";

import {
	configValid,
	deployRequest,
	imageName,
	type DeployForm,
} from "#lib/features/containers/deploy/request.ts";
import { envComplete, envRows, envVars } from "#lib/features/containers/EnvEditor.svelte";

const form: DeployForm = {
	source: "image",
	image: " nginx:1.29 ",
	repoUrl: "https://git.example.com/shop/web.git",
	branch: "main",
	gitIntegrationId: "git-1",
	dockerfile: "FROM nginx\n",
	compose: "services: {}\n",
	projectId: "p1",
	serviceName: " web ",
	expose: false,
	port: "",
	domain: "",
	protocol: "http",
	env: [
		{ id: 1, name: " MODE ", secret: false, text: "live" },
		{ id: 2, name: "TOKEN", secret: true, text: "api-token" },
	],
};
const env = [
	{ name: "MODE", value: "live" },
	{ name: "TOKEN", secret: "api-token" },
];

describe("the request of a deploy", () => {
	it("sends only what the source needs", () => {
		const common = { name: "web", project_id: "p1", expose: false, env };
		expect(deployRequest(form)).toStrictEqual({
			...common,
			port: undefined,
			domain: undefined,
			protocol: undefined,
			image: "nginx:1.29",
		});
		expect(deployRequest({ ...form, source: "git" })).toMatchObject({
			git_url: form.repoUrl,
			branch: "main",
			git_integration_id: "git-1",
		});
		expect(deployRequest({ ...form, source: "git" })).not.toHaveProperty("image");
		expect(deployRequest({ ...form, source: "dockerfile" })).toMatchObject({
			dockerfile: "FROM nginx",
			env,
		});
	});

	it("leaves routes and variables to a Compose file", () => {
		const request = deployRequest({ ...form, source: "compose", expose: true, port: "80" });
		expect(request).toMatchObject({ compose: "services: {}", stack_name: "web", port: 80 });
		expect(request.protocol).toBeUndefined();
		expect(request).not.toHaveProperty("env");
	});

	it("sends the route of an exposed service", () => {
		const exposed = { ...form, expose: true, port: "5432", domain: " db.example.com " };
		expect(deployRequest({ ...exposed, protocol: "tcp" })).toMatchObject({
			expose: true,
			port: 5432,
			domain: "db.example.com",
			protocol: "tcp",
		});
	});
});

describe("what may be deployed", () => {
	it("needs a project and a name", () => {
		expect(configValid(form)).toBe(true);
		expect(configValid({ ...form, projectId: "" })).toBe(false);
		expect(configValid({ ...form, serviceName: "  " })).toBe(false);
	});

	it("needs a port once exposed, and a name for TCP", () => {
		const exposed = { ...form, expose: true, port: "80" };
		expect(configValid(exposed)).toBe(true);
		expect(configValid({ ...exposed, port: "" })).toBe(false);
		expect(configValid({ ...exposed, port: "0" })).toBe(false);
		expect(configValid({ ...exposed, protocol: "tcp" })).toBe(false);
		expect(configValid({ ...exposed, protocol: "tcp" }, "example.com")).toBe(true);
		expect(configValid({ ...exposed, protocol: "tcp", domain: "db.example.com" })).toBe(true);
	});

	it("needs complete variables, except for Compose", () => {
		const open = { ...form, env: [{ id: 1, name: "TOKEN", secret: true, text: "" }] };
		expect(configValid(open)).toBe(false);
		expect(configValid({ ...open, source: "compose" })).toBe(true);
	});

	it("names a service after its image", () => {
		expect(imageName("ghcr.io/acme/My_App:2.0")).toBe("my-app");
		expect(imageName("postgres@sha256:abc")).toBe("postgres");
		expect(imageName("localhost:5000/web")).toBe("web");
	});
});

describe("the variables of a service", () => {
	it("survive a round trip through the form", () => {
		expect(envVars(envRows(env))).toStrictEqual(env);
	});

	it("are complete with a name and a chosen secret", () => {
		expect(envComplete([{ id: 1, name: "EMPTY", secret: false, text: "" }])).toBe(true);
		expect(envComplete([{ id: 1, name: " ", secret: false, text: "x" }])).toBe(false);
		expect(envComplete([{ id: 1, name: "TOKEN", secret: true, text: "" }])).toBe(false);
	});
});
