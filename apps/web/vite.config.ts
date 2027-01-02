import { fileURLToPath, URL } from "node:url";

import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, lazyPlugins, type UserConfig } from "vite-plus";

import fmt from "./.oxfmtrc.json" with { type: "json" };
import lint from "./.oxlintrc.json" with { type: "json" };

export default defineConfig(({ mode }) => {
	const apiTarget = process.env.VITE_API_TARGET ?? "http://localhost:8181";

	return {
		// One source for the editor and for vp: .oxfmtrc.json and .oxlintrc.json.
		// JSON only knows strings, vp wants its own unions.
		fmt: fmt as UserConfig["fmt"],
		lint: lint as unknown as UserConfig["lint"],
		plugins: lazyPlugins(() => [react(), tailwindcss()]),
		resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
		cacheDir: "node_modules/.vite",
		build: { outDir: "build" },
		test: {
			environment: "jsdom",
			// Otherwise the router is loaded twice, and one copy has no context.
			server: { deps: { inline: [/@refinedev/] } },
			testTimeout: 30_000,
			restoreMocks: true,
			unstubGlobals: true,
			coverage: {
				include: ["src/**/*.{ts,tsx}"],
				exclude: ["src/lib/api/generated/**", "src/components/ui/**", "src/hooks/**"],
				reporter: ["text-summary", "lcov"],
				// What is reached today; raise it when tests are added.
				thresholds: { statements: 55, branches: 46, functions: 47, lines: 56 },
			},
		},
		server: {
			...(mode === "development" && {
				proxy: {
					"/api": { target: apiTarget, changeOrigin: true, ws: true },
					"/webhooks": { target: apiTarget, changeOrigin: true },
					"/health": { target: apiTarget, changeOrigin: true },
					"/docs": { target: apiTarget, changeOrigin: true },
					"/openapi.json": { target: apiTarget, changeOrigin: true },
				},
			}),
		},
	};
});
