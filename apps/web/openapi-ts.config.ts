import { defineConfig } from "@hey-api/openapi-ts";

export default defineConfig({
	input: "../../docs/openapi.json",
	output: "src/lib/api/generated",
	plugins: [
		// Calls return the data and throw on an error.
		{
			name: "@hey-api/client-fetch",
			throwOnError: true,
			runtimeConfigPath: "./src/lib/api/config.ts",
		},
		"@hey-api/typescript",
		{ name: "@hey-api/sdk", responseStyle: "data" },
	],
});
