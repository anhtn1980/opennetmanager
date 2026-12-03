export function Fixture({ value }: { value: string }) {
  const props = { dangerouslySetInnerHTML: { __html: value } };
  return <div {...props} />;
}
