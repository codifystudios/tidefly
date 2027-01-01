import adapter from "@sveltejs/adapter-node";
import { sveltekit } from "@sveltejs/kit/vite";
import { vitePreprocess } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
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
			svelte: { indentScriptAndStyle: false },
			ignorePatterns: [
				"src/lib/api/schema.d.ts",
				"src/lib/components/ui",
				"src/routes/layout.css",
				"src/lib/assets/**/*.svg",
				"static/**/*.svg",
				"build",
				".svelte-kit",
			],
		},
		lint: {
			plugins: ["typescript", "unicorn", "oxc", "import"],
			jsPlugins: [{ name: "vite-plus", specifier: "vite-plus/oxlint-plugin" }],
			categories: { correctness: "error" },
			options: { typeAware: true },
			env: { browser: true, node: true, es2024: true },
			rules: {
				"typescript/no-explicit-any": "warn",
				"typescript/no-non-null-assertion": "warn",
				"prefer-const": "error",
				"vite-plus/prefer-vite-plus-imports": "error",
			},
			overrides: [
				{
					// oxlint reads only the script of a component, not what its markup uses.
					files: ["**/*.svelte"],
					rules: {
						"no-unused-vars": "off",
						"prefer-const": "off",
						"no-unassigned-vars": "off",
					},
					globals: {
						$state: "readonly",
						$derived: "readonly",
						$effect: "readonly",
						$props: "readonly",
						$bindable: "readonly",
						$inspect: "readonly",
						$host: "readonly",
					},
				},
			],
			ignorePatterns: ["src/lib/components/ui", "build", ".svelte-kit"],
		},
		plugins: lazyPlugins(() => [
			tailwindcss(),
			sveltekit({ preprocess: vitePreprocess(), adapter: adapter() }),
		]),
		cacheDir: "node_modules/.vite",
		// Components run as in the browser, not as on the server.
		...(mode === "test" && { resolve: { conditions: ["browser"] } }),
		test: {
			environment: "jsdom",
			include: ["tests/**/*.test.ts"],
			restoreMocks: true,
			unstubGlobals: true,
			coverage: {
				include: ["src/lib/**/*.{ts,svelte}"],
				exclude: ["src/lib/api/schema.d.ts", "src/lib/components/ui/**"],
				reporter: ["text-summary", "lcov"],
			},
		},
		server: {
			...(mode === "development" && {
				proxy: {
					"/api": { target: apiTarget, changeOrigin: true, ws: true },
					"/webhooks": { target: apiTarget, changeOrigin: true },
				},
			}),
		},
	};
});
