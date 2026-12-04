// Synthetic data only (M1_PLAN §2.2): example.net, all-zero style UUIDs and
// passwords that say what they are. Nothing here is a credential.
import type { components } from '../gen/schema';

type Schemas = components['schemas'];

const createdAt = '2026-01-01T00:00:00Z';

export const setupStatusFixture: Schemas['SetupStatus'] = { setup_required: false };

export const loginRequestFixture: Schemas['LoginRequest'] = {
  username: 'example-admin',
  password: 'not-a-real-password',
};

export const stepUpRequestFixture: Schemas['StepUpRequest'] = {
  password: loginRequestFixture.password,
};

export const stepUpResultFixture: Schemas['StepUpResult'] = {
  step_up_until: '2026-01-01T00:05:00Z',
};

/** Answer of both `login` and `getMe`. */
export const meFixture: Schemas['Me'] = {
  user: {
    id: '00000000-0000-4000-8000-000000000001',
    username: loginRequestFixture.username,
    display_name: 'Example Admin',
    email: 'admin@example.net',
    status: 'active',
    locale: 'en',
    roles: [{ role: 'admin', site_id: null }],
    last_login_at: createdAt,
    password_changed_at: null,
    mfa_enrolled: false,
    created_at: createdAt,
    updated_at: createdAt,
  },
  permissions: ['self', 'site.read', 'inventory.read'],
  auth_method: 'session',
  session: {
    id: 'example-session-id',
    created_at: createdAt,
    last_seen_at: createdAt,
    expires_at: '2026-01-01T12:00:00Z',
    idle_expires_at: '2026-01-01T00:30:00Z',
    step_up_until: null,
    mfa_passed: false,
  },
  token_id: null,
};

export const systemInfoFixture: Schemas['SystemInfo'] = {
  version: '0.0.0-mock',
  api_version: '0.1.0',
  instance_id: '00000000-0000-4000-8000-000000000002',
  tls_certificate_sha256: null,
  server_time: createdAt,
  features: [],
};
