// The calls behind the auth screens. Each returns `undefined` on success or the
// message to show; none keeps a password or the setup token.
import type { Services } from '../../app/services';
import type { Locale } from '../../i18n';
import { problemMessage, type Message } from './messages';

type Deps = Pick<Services, 'client' | 'session'>;

export async function signIn(
  { client, session }: Deps,
  credentials: { username: string; password: string },
): Promise<Message | undefined> {
  try {
    const { data } = await client.api.POST('/api/v1/auth/login', { body: credentials });
    if (data === undefined) return { key: 'errors.unexpected' };
    session.signedIn(data);
    return undefined;
  } catch (error) {
    return problemMessage(error, 'login');
  }
}

export interface SetupInput {
  setupToken: string;
  username: string;
  displayName: string;
  password: string;
  locale: Locale;
}

export async function completeSetup(
  { client, session }: Deps,
  input: SetupInput,
): Promise<Message | undefined> {
  try {
    const { data } = await client.api.POST('/api/v1/setup', {
      body: {
        setup_token: input.setupToken,
        admin: {
          username: input.username,
          display_name: input.displayName,
          password: input.password,
          locale: input.locale,
        },
      },
    });
    if (data === undefined) return { key: 'errors.unexpected' };
    session.signedIn(data);
    return undefined;
  } catch (error) {
    const message = problemMessage(error, 'setup');
    // Someone else finished setup meanwhile: ask the server where we stand,
    // which leads to the sign-in screen.
    if (message.key === 'errors.setupCompleted') void session.load();
    return message;
  }
}

export async function changePassword(
  { client }: Deps,
  passwords: { currentPassword: string; newPassword: string },
): Promise<Message | undefined> {
  try {
    await client.api.POST('/api/v1/auth/me/password', {
      body: { current_password: passwords.currentPassword, new_password: passwords.newPassword },
    });
    return undefined;
  } catch (error) {
    return problemMessage(error, 'password');
  }
}

/**
 * Ends the session on the server, then here. A session the server no longer
 * knows is signed out here too; any other failure leaves the user signed in,
 * so that they do not believe a live session was ended.
 */
export async function signOut({ client, session }: Deps): Promise<Message | undefined> {
  try {
    await client.api.POST('/api/v1/auth/logout');
  } catch (error) {
    const message = problemMessage(error, 'logout');
    if (message.key !== 'errors.expired') return message;
  }
  session.signedOut();
  return undefined;
}
