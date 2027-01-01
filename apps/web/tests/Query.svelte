<script lang="ts">
import { QueryClient, QueryClientProvider } from "@tanstack/svelte-query";
import type { Component } from "svelte";

let {
	component: Subject,
	props,
}: { component: Component<Record<string, unknown>>; props: Record<string, unknown> } = $props();

const client = new QueryClient({
	defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
});
</script>

<QueryClientProvider {client}>
	<Subject {...props} />
</QueryClientProvider>
