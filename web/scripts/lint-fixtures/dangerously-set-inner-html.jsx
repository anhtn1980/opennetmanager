export function Fixture({ value }) {
  return <div dangerouslySetInnerHTML={{ __html: value }} />;
}
