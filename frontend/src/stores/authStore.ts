import { create } from 'zustand';

export type AuthStatus = 'unknown' | 'authenticated' | 'unauthenticated';

interface AuthState {
  /** Session presence is established by the httpOnly cookie via /auth/me. */
  status: AuthStatus;
  username: string | null;
  mustChangePassword: boolean;
  isAuthenticated: () => boolean;
  login: (username: string, mustChange: boolean) => void;
  logout: () => void;
  setMustChangePassword: (v: boolean) => void;
}

export const useAuthStore = create<AuthState>()((set, get) => ({
  status: 'unknown',
  username: null,
  mustChangePassword: false,

  isAuthenticated: () => get().status === 'authenticated',

  login: (username, mustChange) =>
    set({ status: 'authenticated', username, mustChangePassword: mustChange }),

  logout: () =>
    set({ status: 'unauthenticated', username: null, mustChangePassword: false }),

  setMustChangePassword: (v) => set({ mustChangePassword: v }),
}));
