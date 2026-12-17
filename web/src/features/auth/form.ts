// Reading the auth forms. The inputs are uncontrolled, so a password lives in
// the input alone; it is read once at submit and the input is emptied at once,
// before the request is sent (no password in the DOM after submit, none in
// React state, none in storage).

/** The part of a form element the readers need, so that tests can pass a stand-in. */
export interface FieldSource {
  elements: { namedItem(name: string): unknown };
}

interface ValueField {
  value: string;
}

function field(form: FieldSource, name: string): ValueField {
  const item = form.elements.namedItem(name);
  if (typeof item !== 'object' || item === null || typeof (item as ValueField).value !== 'string') {
    throw new Error(`form has no field ${name}`);
  }
  return item as ValueField;
}

/** A field that is not secret, such as the username. */
export function readText(form: FieldSource, name: string): string {
  return field(form, name).value;
}

/** Reads a secret field and empties it. */
export function takeSecret(form: FieldSource, name: string): string {
  const input = field(form, name);
  const value = input.value;
  input.value = '';
  return value;
}
