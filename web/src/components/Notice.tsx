import type { ReactNode } from 'react';

/** A titled message with optional actions: empty, loading and error pages. */
export function Notice({
  title,
  body,
  alert = false,
  children,
}: {
  title: string;
  body?: string;
  alert?: boolean;
  children?: ReactNode;
}) {
  return (
    <section className="notice" role={alert ? 'alert' : undefined}>
      <h1>{title}</h1>
      {body !== undefined && <p>{body}</p>}
      {children}
    </section>
  );
}
