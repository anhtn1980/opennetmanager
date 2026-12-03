export function Fixture({ text }: { text: string }) {
  return (
    <p className="value" data-testid="value">
      {text}
    </p>
  );
}
