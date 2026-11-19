import React from "react";
import ReactDOM from "react-dom/client";

/* Authoritative CSS cascade order:
   1. tokens.css + fonts.css + base shell styles (styles.css)
   2. Feature workspace modules
   3. Centralized semantic typography (typography.css)
   4. Accessibility, focus, touch-target, density & design-system rules */
import "./styles.css";
import "./metric-explorer.css";
import "./command-palette.css";
import "./dashboard-workspace.css";
import "./discovery.css";
import "./sentinel.css";
import "./flow-investigation.css";
import "./network-investigation.css";
import "./log-intelligence.css";
import "./operator-exploration.css";
import "./operations-wallboard.css";
import "./topology.css";
import "./typography.css";
import "./console-usability.css";
import "./design-system.css";

import { App } from "./App";
import { ErrorBoundary } from "./ErrorBoundary";
import { readInitialDirection, readInitialTheme, readInitialTimezone, syncDocumentPreferences } from "./consolePreferences";

// Apply stored or OS-preferred theme, direction, and clock mode immediately before first paint.
readInitialTimezone();
syncDocumentPreferences(readInitialTheme(), readInitialDirection());

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <ErrorBoundary label="AETHER ATLAS console">
      <App />
    </ErrorBoundary>
  </React.StrictMode>,
);
