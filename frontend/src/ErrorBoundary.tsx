import { Component, type ErrorInfo, type ReactNode } from "react";

type ErrorBoundaryProps = {
  children: ReactNode;
  resetKey?: string;
  label?: string;
  onReturnHome?: () => void;
};

type ErrorBoundaryState = {
  error: Error | null;
};

// Isolates unexpected render failures to the active workspace panel so an
// operator never loses navigation, session state, or other NOC queues.
export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  override state: ErrorBoundaryState = { error: null };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error };
  }

  override componentDidUpdate(prevProps: ErrorBoundaryProps): void {
    if (this.state.error && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ error: null });
    }
  }

  override componentDidCatch(error: Error, info: ErrorInfo): void {
    if (typeof console !== "undefined" && typeof console.error === "function") {
      console.error("[AETHER ATLAS] Workspace render boundary caught an error:", error, info.componentStack);
    }
  }

  private handleRetry = (): void => {
    this.setState({ error: null });
  };

  private handleReturn = (): void => {
    this.setState({ error: null });
    this.props.onReturnHome?.();
  };

  override render(): ReactNode {
    const { error } = this.state;
    if (!error) return this.props.children;
    const scope = this.props.label || "Console view";
    return (
      <section className="error-boundary-panel" role="alert" aria-live="assertive">
        <h2>{scope} encountered an unexpected display error</h2>
        <p>
          Underlying operational state and telemetry ingestion were not modified by this browser error. Retry this view or return to the Command center.
        </p>
        {error.message ? (
          <pre>
            <bdi className="technical-value" dir="ltr">{error.message}</bdi>
          </pre>
        ) : null}
        <div className="error-boundary-actions">
          <button type="button" className="button primary" onClick={this.handleRetry}>
            Retry view
          </button>
          {this.props.onReturnHome ? (
            <button type="button" className="button secondary" onClick={this.handleReturn}>
              Return to Command center
            </button>
          ) : null}
        </div>
      </section>
    );
  }
}
