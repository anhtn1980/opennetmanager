export function fixture(value: string) {
  return new Function(value);
}
