// For tests and local development only; application code must not import this.
// With Prism instead (`make api-mock`): createApiClient({ baseUrl: 'http://127.0.0.1:4010' });
// Prism accepts the request fixtures and answers from the contract, not from these.
export * from './fixtures';
export { createFakeApi, jsonResponse, problemResponse, type FakeApi, type FakeHandler } from './fake';
