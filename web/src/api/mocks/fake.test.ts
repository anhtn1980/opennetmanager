import { describe, expect, it } from 'vitest';
import { ApiError, createApiClient } from '../client';
import {
  createFakeApi,
  loginRequestFixture,
  meFixture,
  setupStatusFixture,
  systemInfoFixture,
} from './index';

const baseUrl = 'http://onm.test';

describe('fake API', () => {
  it('answers the M1 operations with the fixtures', async () => {
    const fake = createFakeApi();
    const { api } = createApiClient({ baseUrl, fetch: fake.fetch });

    expect((await api.GET('/api/v1/setup')).data).toEqual(setupStatusFixture);
    const login = await api.POST('/api/v1/auth/login', { body: loginRequestFixture });
    expect(login.data).toEqual(meFixture);
    expect((await api.GET('/api/v1/auth/me')).data).toEqual(meFixture);
    expect((await api.GET('/api/v1/system/info')).data).toEqual(systemInfoFixture);

    expect(await fake.requests[1]?.json()).toEqual(loginRequestFixture);
  });

  it('answers any other request with 404 not-found', async () => {
    const { api } = createApiClient({ baseUrl, fetch: createFakeApi().fetch });

    const error = await api.GET('/api/v1/sites').catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 404, code: 'not-found' });
  });
});
