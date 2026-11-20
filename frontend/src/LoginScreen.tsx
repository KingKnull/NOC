import { useState, type FormEvent } from "react";
import { request, type AuthConfig, type User } from "./api";
import { PRODUCT_DESCRIPTOR, PRODUCT_NAME } from "./brand";
import type { ThemeMode } from "./consolePreferences";
import { Icon } from "./icons";

export function Brand() {
  return (
    <div className="brand">
      <div className="brand-mark" aria-hidden="true">
        <svg viewBox="0 0 40 40" fill="none" focusable="false">
          <path
            d="M5 29L13 11L21 29M21 29L29 11L37 29M8 23H18M24 23H34"
            stroke="currentColor"
            strokeWidth="2.5"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      </div>
      <span className="brand-copy">
        <strong>
          AETHER <span className="brand-atlas">ATLAS</span>
        </strong>
        <small>{PRODUCT_DESCRIPTOR}</small>
      </span>
    </div>
  );
}

export function LoginScreen({
  config,
  onLogin,
  theme,
  onToggleTheme,
  sessionNotice,
}: {
  config: AuthConfig;
  onLogin: (user: User) => void;
  theme: ThemeMode;
  onToggleTheme: () => void;
  sessionNotice?: string;
}) {
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setPending(true);
    const fields = new FormData(event.currentTarget);
    try {
      onLogin(
        await request<User>("/auth/login", {
          method: "POST",
          body: {
            username: fields.get("username"),
            password: fields.get("password"),
          },
        }),
      );
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setPending(false);
    }
  }

  return (
    <main className={`login-page theme-${theme}`} dir="ltr">
      <section className="login-form">
        <div className="login-header-bar">
          <Brand />
          <div className="login-preferences">
            <button
              type="button"
              className="preference-button"
              aria-pressed={theme === "light"}
              onClick={onToggleTheme}
              aria-label={`${theme === "dark" ? "Light" : "Dark"} theme. Switch theme`}
              title={`Switch to ${theme === "dark" ? "light" : "dark"} theme`}
            >
              <Icon name={theme === "dark" ? "sun" : "moon"} width="15" height="15" />
              {theme === "dark" ? "Light" : "Dark"} theme
            </button>
          </div>
        </div>
        <div className="login-copy">
          <span className="eyebrow">{PRODUCT_DESCRIPTOR}</span>
          <h1>
            <span>See Everything.</span>
            <span>Understand Everything.</span>
            <span className="login-headline-accent">Control Everything.</span>
          </h1>
          <p>Sign in to {PRODUCT_NAME}, your on-premises infrastructure intelligence platform.</p>
        </div>
        {sessionNotice ? (
          <div className="warning-banner" role="status">
            <Icon name="clock" />
            <span>{sessionNotice}</span>
          </div>
        ) : null}
        {config.mode === "oidc" ? (
          <a className="button primary login-button" href={config.login_url}>
            <Icon name="lock" />
            Sign in with identity provider (OIDC)
            <Icon name="arrow" />
          </a>
        ) : (
          <form onSubmit={submit}>
            <label>
              Local account
              <input name="username" autoComplete="username" required placeholder="operator@local" />
            </label>
            <label>
              Password
              <input
                name="password"
                type="password"
                autoComplete="current-password"
                required
                placeholder="Enter your password"
              />
            </label>
            {error && (
              <div className="form-error" role="alert">
                {error}
              </div>
            )}
            <button className="button primary login-button" disabled={pending}>
              {pending ? "Signing in…" : "Enter command center"}
              <Icon name="arrow" />
            </button>
            {config.development ? (
              <p className="form-note">
                Development credentials are stored in the installation&apos;s local credentials file.
              </p>
            ) : null}
          </form>
        )}
        <footer>
          <Icon name="shield" />
          <span>
            {config.mode === "oidc" ? "Federated OIDC" : "Local identity"} · Local data · Local control
          </span>
          {config.version ? <span className="version">v{config.version}</span> : null}
        </footer>
      </section>
      <section className="login-visual" aria-label="Network operations illustration">
        <div className="visual-grid" />
        <span className="eyebrow visual-caption">SIGNAL → CONTEXT → RESPONSE</span>
        <div className="network-illustration">
          <div className="visual-node top">
            <Icon name="network" />
            <span>Infrastructure</span>
          </div>
          <div className="visual-spine" />
          <div className="visual-node central">
            <Brand />
            <span>Operational intelligence</span>
          </div>
          <div className="visual-branches">
            <div className="visual-node">
              <Icon name="pulse" />
              <span>Detect</span>
            </div>
            <div className="visual-node">
              <Icon name="incident" />
              <span>Coordinate</span>
            </div>
            <div className="visual-node">
              <Icon name="shield" />
              <span>Verify</span>
            </div>
          </div>
        </div>
        <div className="login-capabilities" aria-hidden="true">
          <span>Metrics</span>
          <span>Log Intelligence</span>
          <span>Topology</span>
          <span>Flow Analytics</span>
          <span>Sentinel Fleet</span>
          <span>Zero Cloud Dependency</span>
        </div>
        <p className="visual-foot">
          An on-premises operating platform
          <br />
          built around the people who run your network.
        </p>
      </section>
    </main>
  );
}
