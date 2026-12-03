export function Fixture({ value }: { value: string }) {
  return <div dangerouslySetInnerHTML={{ __html: value }} />;
}
