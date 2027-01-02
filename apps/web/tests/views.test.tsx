import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";

import { open, serve, signedIn } from "./setup.ts";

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
