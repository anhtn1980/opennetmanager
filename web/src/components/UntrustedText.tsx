import { visibleText } from './visibleText';

/**
 * Renders a device-, plugin- or network-sourced string as text only (SEC-020).
 * Markup stays literal, control characters are shown instead of obeyed, and
 * `<bdi>` keeps right-to-left text from reordering the text around it.
 */
export function UntrustedText({ value }: { value: string | null | undefined }) {
  return <bdi className="untrusted">{visibleText(value ?? '')}</bdi>;
}
