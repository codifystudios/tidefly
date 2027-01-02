// What a test does with the page.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect } from "vite-plus/test";

export const button = (name: string | RegExp) => screen.getByRole("button", { name });
export const click = (name: string | RegExp) => fireEvent.click(button(name));
export const press = async (name: string | RegExp) =>
	fireEvent.click(await screen.findByRole("button", { name }));
export const type = (field: HTMLElement, value: string) =>
	fireEvent.change(field, { target: { value } });

// Opens a list and takes one of its entries, as a pointer would.
export async function choose(label: string, option: string) {
	const trigger = screen.getByLabelText(label);
	fireEvent.mouseDown(trigger);
	const entry = await screen.findByRole("option", { name: option });
	fireEvent.pointerDown(entry, { pointerType: "mouse" });
	fireEvent.mouseUp(entry);
	fireEvent.click(entry);
	await waitFor(() => expect(trigger.textContent).toContain(option));
}

// Answers the question a delete asks, with the button of that name.
export async function answer(name: string) {
	const dialog = await screen.findByRole("alertdialog");
	const entry = [...dialog.querySelectorAll("button")].find((b) => b.textContent === name);
	if (!entry) throw new Error(`the dialog has no button ${name}`);
	fireEvent.click(entry);
	await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
}
