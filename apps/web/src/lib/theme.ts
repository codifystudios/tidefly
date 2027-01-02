export type Theme = "dark" | "light" | "system";

export function applyTheme(theme: Theme = (localStorage.getItem("theme") as Theme) ?? "dark") {
	const dark =
		theme === "dark" ||
		(theme === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
	document.documentElement.classList.toggle("dark", dark);
}

export function setTheme(theme: Theme) {
	localStorage.setItem("theme", theme);
	applyTheme(theme);
}
