/* eslint-disable import/first */
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { ApiError, type User } from "@business-os/shared";

const mockStorage: { token: string | null; user: User | null; cleared: number } = {
  token: null,
  user: null,
  cleared: 0,
};

let mockExpiredHandler: (() => void | Promise<void>) | null = null;

jest.mock("@/lib/secure-storage", () => ({
  loadSession: jest.fn(async () => ({ token: mockStorage.token, user: mockStorage.user })),
  saveSession: jest.fn(async (token: string, user: User) => {
    mockStorage.token = token;
    mockStorage.user = user;
  }),
  clearSession: jest.fn(async () => {
    mockStorage.token = null;
    mockStorage.user = null;
    mockStorage.cleared += 1;
  }),
}));

jest.mock("@/lib/endpoints", () => ({
  endpoints: {
    me: jest.fn(),
    login: jest.fn(),
    resendVerification: jest.fn(),
  },
  setSessionExpiredHandler: jest.fn((handler: (() => void | Promise<void>) | null) => {
    mockExpiredHandler = handler;
    return () => {
      if (mockExpiredHandler === handler) mockExpiredHandler = null;
    };
  }),
}));

import { endpoints } from "@/lib/endpoints";
import { AuthProvider, useAuth } from "../useAuth";

const mocked = endpoints as jest.Mocked<typeof endpoints>;

const cached: User = {
  id: "u1",
  business_id: "b1",
  name: "Amina",
  email: "amina@example.com",
  role: "owner",
  active: true,
};

beforeEach(() => {
  jest.clearAllMocks();
  mockStorage.token = null;
  mockStorage.user = null;
  mockStorage.cleared = 0;
  mockExpiredHandler = null;
});

async function renderAuth() {
  const hook = await renderHook(() => useAuth(), { wrapper: AuthProvider });
  await waitFor(() => expect(hook.result.current.loading).toBe(false));
  return hook;
}

describe("AuthProvider", () => {
  it("loads with no stored session", async () => {
    const { result } = await renderAuth();
    expect(result.current.user).toBeNull();
    expect(result.current.sessionExpired).toBe(false);
    expect(mocked.me).not.toHaveBeenCalled();
  });

  it("restores a stored session and refreshes the user from /auth/me", async () => {
    mockStorage.token = "jwt";
    mockStorage.user = cached;
    const fresh = { ...cached, name: "Amina Updated" };
    mocked.me.mockResolvedValue(fresh);

    const { result } = await renderAuth();
    expect(mocked.me).toHaveBeenCalledTimes(1);
    expect(result.current.user).toEqual(fresh);
    expect(mockStorage.user).toEqual(fresh);
  });

  it("keeps the cached user when /auth/me fails offline", async () => {
    mockStorage.token = "jwt";
    mockStorage.user = cached;
    mocked.me.mockRejectedValue(new ApiError("offline", { isNetwork: true }));

    const { result } = await renderAuth();
    expect(result.current.user).toEqual(cached);
    expect(result.current.sessionExpired).toBe(false);
    expect(mockStorage.cleared).toBe(0);
  });

  it("clears the session and flags expiry when /auth/me returns 401", async () => {
    mockStorage.token = "jwt";
    mockStorage.user = cached;
    mocked.me.mockRejectedValue(new ApiError("expired", { status: 401 }));

    const { result } = await renderAuth();
    expect(result.current.user).toBeNull();
    expect(result.current.sessionExpired).toBe(true);
    expect(mockStorage.cleared).toBe(1);
  });

  it("signs in, persists the session and signs out", async () => {
    mocked.login.mockResolvedValue({ token: "new-jwt", user: cached });
    const { result } = await renderAuth();

    await act(async () => {
      await result.current.signIn("amina@example.com", "secret");
    });
    expect(mocked.login).toHaveBeenCalledWith({ email: "amina@example.com", password: "secret" });
    expect(result.current.user).toEqual(cached);
    expect(mockStorage.token).toBe("new-jwt");

    await act(async () => {
      await result.current.signOut();
    });
    expect(result.current.user).toBeNull();
    expect(mockStorage.token).toBeNull();
  });

  it("reacts to protected 401s via the session-expired handler", async () => {
    mockStorage.token = "jwt";
    mockStorage.user = cached;
    mocked.me.mockResolvedValue(cached);
    const { result } = await renderAuth();
    expect(result.current.user).toEqual(cached);
    expect(mockExpiredHandler).not.toBeNull();

    await act(async () => {
      await mockExpiredHandler?.();
    });
    expect(result.current.user).toBeNull();
    expect(result.current.sessionExpired).toBe(true);
    expect(mockStorage.cleared).toBe(1);
  });
});
