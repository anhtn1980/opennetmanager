export function fixture(value: string): unknown {
  return window.eval(value);
}
