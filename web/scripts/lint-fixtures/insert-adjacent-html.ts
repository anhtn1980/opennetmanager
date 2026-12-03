export function fixture(el: HTMLElement, value: string) {
  el.insertAdjacentHTML('beforeend', value);
}
