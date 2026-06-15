import { Component, type ReactNode } from 'react';

// ErrorBoundary keeps a single bad render from blanking the whole window (a
// thrown error in React 18 unmounts the tree → white screen). It shows the
// message and a reload instead. Fallback text is plain (no i18n) so the boundary
// can never itself fail.
export class ErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  state: { error: Error | null } = { error: null };

  static getDerivedStateFromError(error: Error) {
    return { error };
  }

  componentDidCatch(error: Error) {
    // Surfaces in the webview devtools console for diagnosis.
    console.error('UI error:', error);
  }

  render() {
    if (this.state.error) {
      return (
        <div className="main">
          <div className="empty-state" style={{ gap: 12 }}>
            <div style={{ fontWeight: 600, color: 'var(--text)' }}>Something went wrong</div>
            <div className="lead" style={{ maxWidth: 480 }}>{String(this.state.error.message || this.state.error)}</div>
            <button className="btn btn-primary" onClick={() => window.location.reload()}>Reload</button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
