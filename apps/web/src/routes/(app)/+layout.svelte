<script lang="ts">
import { goto } from "$app/navigation";
import type { Snippet } from "svelte";
import { onMount } from "svelte";

import { auth } from "#lib/features/auth/auth.svelte.ts";

let { children }: { children: Snippet } = $props();
let ready = $state(false);

onMount(async () => {
	await auth.init();
	if (!auth.isAuthenticated) {
		await goto("/login");
		return;
	}
	ready = true;
});

$effect(() => {
	if (auth.mustChangePassword) {
		goto("/change-password");
	}
});
</script>

{#if ready}
	{@render children()}
{/if}
