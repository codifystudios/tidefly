import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { applyTheme } from "@/lib/theme.ts";

import { App } from "./App.tsx";

import "./index.css";

applyTheme();

const root = document.getElementById("root");
if (!root) throw new Error("index.html has no #root");

createRoot(root).render(
	<StrictMode>
		<App />
	</StrictMode>
);
