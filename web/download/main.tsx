import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import "./index.css";
import { saveLinks } from "../src/demo/save";
import { DownloadPage } from "./DownloadPage";

// No theme switch for a recipient: the system's.
document.documentElement.classList.toggle("dark", matchMedia("(prefers-color-scheme: dark)").matches);

// The demo's links to files need the page's help.
if (import.meta.env.MODE === "demo") saveLinks(`main a[href^="${import.meta.env.BASE_URL}"]`);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <DownloadPage />
  </StrictMode>,
);
