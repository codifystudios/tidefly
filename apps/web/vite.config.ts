import adapter from "@sveltejs/adapter-node";
import { sveltekit } from "@sveltejs/kit/vite";
import { vitePreprocess } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vite";

export default defineConfig(({ mode }) => {
	const apiTarget = process.env.VITE_API_TARGET ?? "http://localhost:8181";

	return {
		plugins: [
			tailwindcss(),
			sveltekit({
				preprocess: vitePreprocess(),
				adapter: adapter(),
			}),
		],
		cacheDir: "node_modules/.vite",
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
