import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import type { AuthConfig, Membership, User } from "./api";
import { isAppleModifierPlatform } from "./consolePreferences";
import { Icon } from "./icons";

export function Modal({
  title,
  onClose,
  children,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  const origin = useRef<HTMLElement | null>(null);
  const close = useRef(onClose);
  close.current = onClose;

  useEffect(() => {
    const element = dialog.current;
    const opening = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    if (!origin.current && opening && !element?.contains(opening)) origin.current = opening;
    if (element && typeof element.showModal === "function" && !element.open) {
      element.showModal();
    }
    const firstControl = element?.querySelector<HTMLElement>(
      "input:not([type='hidden']):not(:disabled), select:not(:disabled), textarea:not(:disabled), button:not([aria-label='Close dialog']):not(:disabled)",
    );
    firstControl?.focus();
    return () => {
      if (element?.open && typeof element.close === "function") element.close();
      const target = origin.current;
      requestAnimationFrame(() => {
        if (target?.isConnected && !document.querySelector("dialog[open]")) target.focus();
      });
    };
  }, []);

  return (
    <dialog
      ref={dialog}
      className="modal"
      aria-labelledby={titleID}
      onCancel={(event) => {
        event.preventDefault();
        close.current();
      }}
      onClick={(event) => {
        if (event.target === dialog.current) close.current();
      }}
    >
      <header>
        <h2 id={titleID}>{title}</h2>
        <button type="button" className="icon-button" onClick={onClose} aria-label="Close dialog">
          <Icon name="close" />
        </button>
      </header>
      {children}
    </dialog>
  );
}

export function ShortcutsModal({ onClose }: { onClose: () => void }) {
  const mod = isAppleModifierPlatform() ? "⌘" : "Ctrl";
  return (
    <Modal title="Keyboard shortcuts" onClose={onClose}>
      <p className="form-note">
        Single-key shortcuts apply when focus is outside text inputs, selectors, and open dialogs.
      </p>
      <div className="shortcuts-grid">
        <section className="shortcuts-group">
          <h3>Navigation &amp; search</h3>
          <dl className="shortcuts-list">
            <div>
              <dt>
                <kbd>{mod}</kbd>
                <kbd>K</kbd>
              </dt>
              <dd>Open workspace command palette</dd>
            </div>
            <div>
              <dt>
                <kbd>/</kbd>
              </dt>
              <dd>Focus active queue search</dd>
            </div>
            <div>
              <dt>
                <kbd>?</kbd>
              </dt>
              <dd>Open this shortcut reference</dd>
            </div>
            <div>
              <dt>
                <kbd>Esc</kbd>
              </dt>
              <dd>Close dialog, wallboard, or investigation</dd>
            </div>
          </dl>
        </section>
        <section className="shortcuts-group">
          <h3>Queue triage &amp; queries</h3>
          <dl className="shortcuts-list">
            <div>
              <dt>
                <kbd>j</kbd> / <kbd>k</kbd>
              </dt>
              <dd>Select next / previous queue record</dd>
            </div>
            <div>
              <dt>
                <kbd>r</kbd>
              </dt>
              <dd>Refresh active operational view</dd>
            </div>
            <div>
              <dt>
                <kbd>{mod}</kbd>
                <kbd>Enter</kbd>
              </dt>
              <dd>Execute AETHER log query</dd>
            </div>
            <div>
              <dt>
                <kbd>Tab</kbd>
              </dt>
              <dd>Accept log query completion</dd>
            </div>
          </dl>
        </section>
      </div>
    </Modal>
  );
}

export function AccountMenu({
  user,
  active,
  authMode,
  onSignOut,
  onOpenShortcuts,
}: {
  user: User;
  active?: Membership;
  authMode: AuthConfig["mode"];
  onSignOut: () => void;
  onOpenShortcuts: () => void;
}) {
  const [open, setOpen] = useState(false);
  const panelId = useId();
  const identitySource = authMode === "oidc" ? "OIDC identity" : "Local identity";
  const initials =
    user.name
      .split(/\s+/)
      .filter(Boolean)
      .map((word) => word[0])
      .slice(0, 2)
      .join("")
      .toUpperCase() || "OP";
  const siteSummary = active?.sites?.length ? active.sites.join(", ") : "All workspace sites";

  return (
    <div
      className="account-box"
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          e.preventDefault();
          e.stopPropagation();
          setOpen(false);
        }
      }}
    >
      {open ? (
        <div id={panelId} className="account-panel" role="region" aria-label="Session details">
          <div className="account-menu-meta">
            <span>Account</span>
            <bdi className="technical-value" dir="ltr">
              {user.username || user.name}
            </bdi>
          </div>
          <div className="account-menu-meta">
            <span>Auth mode</span>
            <span>{identitySource}</span>
          </div>
          <div className="account-menu-meta">
            <span>Role &amp; scope</span>
            <span>
              {active?.role || "member"} · {siteSummary}
            </span>
          </div>
          <div className="account-panel-actions">
            <button
              type="button"
              className="button subtle"
              onClick={() => {
                setOpen(false);
                onOpenShortcuts();
              }}
            >
              <Icon name="keyboard" width="15" height="15" />
              Shortcuts
            </button>
            <button type="button" className="button danger" onClick={onSignOut}>
              <Icon name="logout" width="15" height="15" />
              Sign out
            </button>
          </div>
        </div>
      ) : null}
      <button
        type="button"
        className="identity"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        aria-label={`${user.name} · Account and session menu`}
        onClick={() => setOpen((prev) => !prev)}
      >
        <span className="avatar" aria-hidden="true">
          {initials}
        </span>
        <span>
          <strong>{user.name}</strong>
          <small>
            {active?.role} · {identitySource}
          </small>
        </span>
        <Icon name="chevron" width="14" height="14" />
      </button>
    </div>
  );
}
