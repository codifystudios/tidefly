<script lang="ts">
import { Trash2Icon } from "@lucide/svelte";

import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts";
import { Button } from "#lib/components/ui/button/index.ts";

let { name, disabled, ondelete }: { name: string; disabled: boolean; ondelete: () => void } =
	$props();
</script>

<AlertDialog.Root>
	<AlertDialog.Trigger>
		{#snippet child({ props })}
			<Button
				{...props}
				variant="ghost"
				size="icon"
				class="size-7 text-destructive hover:text-destructive cursor-pointer"
				{disabled}
			>
				<Trash2Icon class="size-3" />
			</Button>
		{/snippet}
	</AlertDialog.Trigger>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Delete "{name}"?</AlertDialog.Title>
			<AlertDialog.Description>
				This will permanently remove the container. Any data not stored in a volume will be lost.
			</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				class="bg-destructive text-destructive-foreground hover:bg-destructive/90"
				onclick={() => ondelete()}
			>
				Delete
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
