import "./console.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { ErrorBoundary } from "./ErrorBoundary";

// Apply the saved or system theme before the first React paint, including login.
let initialTheme: string | null = null;
try { initialTheme = localStorage.getItem("aether-atlas:theme"); } catch { /* Browser setting unavailable. */ }
const light = initialTheme === "light" || (initialTheme !== "dark" && matchMedia("(prefers-color-scheme: light)").matches);
document.documentElement.classList.add(light ? "theme-light" : "theme-dark");
document.querySelector('meta[name="theme-color"]')?.setAttribute("content", getComputedStyle(document.documentElement).getPropertyValue("--bg").trim());

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ErrorBoundary label="AETHER ATLAS console">
      <App />
    </ErrorBoundary>
  </StrictMode>,
);
