import { demo } from "@kipit-labs/kipitidy/demo-vite";
import { mergeConfig } from "vite";

import app from "./vite.config";

export default mergeConfig(app, {
  plugins: [
    demo({
      id: "kipitshare",
      icon: "/icon.svg",
      light: { ink: "#0c2533", bar: "#0369a1" },
      dark: { ink: "#fafafa", bar: "#38bdf8" },
      serviceWorker: "/src/demo/sw.ts",
    }),
  ],
});
