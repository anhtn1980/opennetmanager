export function fixture(value: string) {
  return new window.Function(value);
}
