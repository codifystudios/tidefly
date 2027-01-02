// Dates as they are written in Germany, with two digits for day and month.
const day = { day: "2-digit", month: "2-digit", year: "numeric" } as const;
const time = { hour: "2-digit", minute: "2-digit", second: "2-digit" } as const;

export const formatDate = (at: string | number | Date) =>
	new Date(at).toLocaleDateString("de-DE", day);

export const formatDateTime = (at: string | number | Date) =>
	new Date(at).toLocaleString("de-DE", { ...day, ...time });
