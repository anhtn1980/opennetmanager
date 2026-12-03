export function fixture(el: HTMLElement, value: string) {
  Object.assign(el, { innerHTML: value });
}
