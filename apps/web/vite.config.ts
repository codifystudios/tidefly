import { fileURLToPath, URL } from "node:url";

import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, lazyPlugins } from "vite-plus";

export default defineConfig(({ mode }) => {
	const apiTarget = process.env.VITE_API_TARGET ?? "http://localhost:8181";

	return {
		fmt: {
			useTabs: true,
			tabWidth: 2,
			printWidth: 100,
			trailingComma: "es5",
			endOfLine: "lf",
			sortImports: true,
			ignorePatterns: [
				"src/lib/api/schema.d.ts",
				"src/components/ui",
				"src/hooks",
				"src/index.css",
				"public",
				"build",
			],
		},
		lint: {
			plugins: ["typescript", "unicorn", "oxc", "import", "react", "jsx-a11y"],
			jsPlugins: [{ name: "vite-plus", specifier: "vite-plus/oxlint-plugin" }],
			categories: { correctness: "error" },
			options: { typeAware: true, typeCheck: true },
			env: { browser: true, node: true, es2024: true },
			rules: {
				"typescript/no-explicit-any": "warn",
				"typescript/no-non-null-assertion": "warn",
				"prefer-const": "error",
				"vite-plus/prefer-vite-plus-imports": "error",
				"react/rules-of-hooks": "error",
				"react/exhaustive-deps": "error",
			},
			ignorePatterns: ["src/components/ui", "src/hooks", "build"],
		},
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
				exclude: ["src/lib/api/schema.d.ts", "src/components/ui/**", "src/hooks/**"],
				reporter: ["text-summary", "lcov"],
			},
		},
		server: {
			...(mode === "development" && {
				proxy: {
					"/api": { target: apiTarget, changeOrigin: true, ws: true },
					"/webhooks": { target: apiTarget, changeOrigin: true },
					"/health": { target: apiTarget, changeOrigin: true },
				},
			}),
		},
	};
});
