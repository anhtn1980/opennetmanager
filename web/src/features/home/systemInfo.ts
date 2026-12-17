import type { ApiClient, components } from '../../api/client';

export type SystemInfo = components['schemas']['SystemInfo'];

export type InfoResult = { ok: true; info: SystemInfo } | { ok: false };

// One request per client: the version and certificate do not change while the
// page is open, and React asks again on every render that suspends. A failure
// is kept too, until the visitor asks again through forgetSystemInfo.
const asked = new WeakMap<ApiClient, Promise<InfoResult>>();

/** `getSystemInfo`, shared by every render. Never rejects. */
export function systemInfo(client: ApiClient): Promise<InfoResult> {
  let result = asked.get(client);
  if (result === undefined) {
    result = client.api.GET('/api/v1/system/info').then(
      ({ data }): InfoResult => (data === undefined ? { ok: false } : { ok: true, info: data }),
      (): InfoResult => ({ ok: false }),
    );
    asked.set(client, result);
  }
  return result;
}

export function forgetSystemInfo(client: ApiClient): void {
  asked.delete(client);
}
