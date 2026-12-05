import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import "./index.css";
import { DownloadPage } from "./DownloadPage";

// No theme switch for a recipient: the system's.
document.documentElement.classList.toggle("dark", matchMedia("(prefers-color-scheme: dark)").matches);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <DownloadPage />
  </StrictMode>,
);
