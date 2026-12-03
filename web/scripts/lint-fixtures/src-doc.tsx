export function Fixture({ value }: { value: string }) {
  return <iframe srcDoc={value} />;
}
