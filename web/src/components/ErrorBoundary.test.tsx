import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { ErrorBoundary } from './ErrorBoundary';

// Without a DOM React does not run boundaries, so the two halves are checked.
describe('ErrorBoundary', () => {
  it('renders its children', () => {
    const html = renderToStaticMarkup(
      <ErrorBoundary fallback={<p id="fallback" />}>
        <p id="child" />
      </ErrorBoundary>,
    );
    expect(html).toBe('<p id="child"></p>');
  });

  it('switches to the fallback after an error', () => {
    const fallback = <p id="fallback" />;
    const boundary = new ErrorBoundary({ fallback, children: null });
    boundary.state = ErrorBoundary.getDerivedStateFromError();
    expect(boundary.render()).toBe(fallback);
  });
});
