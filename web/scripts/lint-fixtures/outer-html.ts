export function fixture(el: HTMLElement, value: string) {
  el['outerHTML'] += value;
}
