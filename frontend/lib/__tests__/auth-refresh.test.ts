/**
 * After an org sync or an admin edit changes someone's role, the app must not
 * route them by the new role while their access token still carries the old
 * one: every request on the new page would be refused. refreshCurrentUser
 * therefore renews the token before it rewrites the `user` cookie.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { refreshCurrentUser, refreshAccessToken, getCurrentUser, getAccessToken, getRefreshToken } from '../auth';

const OLD_USER = { id: 'u1', username: 'lee', email: 'lee@x.com', fullName: 'Lee', hierarchyLevel: 'level-4', teamIds: ['kabini'] };
const NEW_USER = { ...OLD_USER, hierarchyLevel: 'level-3', teamIds: [] };

const json = (status: number, body: unknown) =>
  ({ ok: status >= 200 && status < 300, status, json: async () => body }) as Response;

const urlOf = (call: unknown[]) => String(call[0]);
const authHeaderOf = (call: unknown[]) => new Headers((call[1] as RequestInit | undefined)?.headers).get('Authorization');

const fetchMock = vi.fn();

beforeEach(() => {
  localStorage.clear();
  localStorage.setItem('accessToken', 'old-access');
  localStorage.setItem('refreshToken', 'refresh-1');
  document.cookie = `user=${encodeURIComponent(JSON.stringify(OLD_USER))}; path=/`;
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  vi.unstubAllGlobals();
  document.cookie = 'user=; path=/; max-age=0';
});

describe('refreshCurrentUser', () => {
  it('renews the access token first, then rewrites the cookie with the same fresh role', async () => {
    fetchMock.mockImplementation(async (url: string) =>
      url.endsWith('/api/v1/auth/refresh') ? json(200, { accessToken: 'new-access' }) : json(200, NEW_USER),
    );

    const user = await refreshCurrentUser();

    expect(fetchMock.mock.calls.map(urlOf)).toEqual(['/api/v1/auth/refresh', '/api/v1/auth/me']);
    // /auth/me is read with the renewed token, not the stale one.
    expect(authHeaderOf(fetchMock.mock.calls[1])).toBe('Bearer new-access');
    expect(getAccessToken()).toBe('new-access');
    expect(user?.hierarchyLevelId).toBe('level-3');
    expect(getCurrentUser()?.hierarchyLevelId).toBe('level-3');
  });

  it('keeps the cookie and the session as they are when the server refuses the renewal', async () => {
    fetchMock.mockResolvedValue(json(401, { error: 'expired' }));

    expect(await refreshCurrentUser()).toBeNull();

    expect(fetchMock).toHaveBeenCalledTimes(1); // /auth/me is never called
    expect(getCurrentUser()?.hierarchyLevelId).toBe('level-4');
    // Not logged out: the next real request's own 401 handling decides that.
    expect(getAccessToken()).toBe('old-access');
    expect(getRefreshToken()).toBe('refresh-1');
  });

  it('does not log the user out on a network error', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'));

    expect(await refreshCurrentUser()).toBeNull();
    expect(getCurrentUser()?.hierarchyLevelId).toBe('level-4');
    expect(getRefreshToken()).toBe('refresh-1');
  });

  it('keeps the old cookie if /auth/me fails after the token was renewed', async () => {
    fetchMock.mockImplementation(async (url: string) =>
      url.endsWith('/api/v1/auth/refresh') ? json(200, { accessToken: 'new-access' }) : json(500, {}),
    );

    expect(await refreshCurrentUser()).toBeNull();
    expect(getCurrentUser()?.hierarchyLevelId).toBe('level-4');
  });

  it('does nothing when no one is signed in', async () => {
    localStorage.removeItem('accessToken');
    expect(await refreshCurrentUser()).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe('refreshAccessToken (used when a request gets a 401)', () => {
  it('stores and returns the new token', async () => {
    fetchMock.mockResolvedValue(json(200, { accessToken: 'new-access' }));
    expect(await refreshAccessToken()).toBe('new-access');
    expect(getAccessToken()).toBe('new-access');
  });

  it('still ends the session when the renewal is refused', async () => {
    fetchMock.mockResolvedValue(json(401, {}));
    expect(await refreshAccessToken()).toBeNull();
    expect(getAccessToken()).toBeNull();
    expect(getRefreshToken()).toBeNull();
    expect(getCurrentUser()).toBeNull();
  });
});
