import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./styles.css";
import "./log-intelligence.css";
import "./typography.css";
import "./command-palette.css";
import "./operations-wallboard.css";
import "./console-usability.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
