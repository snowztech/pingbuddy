import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@snowztech/ui/fonts.css";
import "@snowztech/ui/styles.css";
import "./style.css";
import { App } from "./app";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
