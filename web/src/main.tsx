import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

const container = document.getElementById('root');
if (container === null) {
  throw new Error('missing #root element');
}

// Placeholder only: the application shell, routing and i18n arrive with
// CARD-M1-42. It renders no text, so there is nothing to translate yet.
createRoot(container).render(
  <StrictMode>
    <main data-testid="app-placeholder" />
  </StrictMode>,
);
