import { useEffect } from 'react';
import { useAuthStore } from '../stores/authStore';
import { fetchMe } from '../api/auth';

/**
 * Auth convenience hook. The session is stored in an httpOnly cookie; this
 * hook refreshes server-side flags (such as must_change_password) whenever
 * the authenticated state changes.
 */
export function useAuth() {
  const store = useAuthStore();

  useEffect(() => {
    if (store.status !== 'authenticated') {
      return;
    }
    let cancelled = false;
    fetchMe()
      .then((me: { must_change_password?: boolean }) => {
        if (cancelled) return;
        if (me && me.must_change_password) {
          const live = useAuthStore.getState();
          if (!live.mustChangePassword) {
            live.setMustChangePassword(true);
          }
        }
      })
      .catch(() => {
        /* 401 handling lives in the axios interceptor */
      });
    return () => {
      cancelled = true;
    };
  }, [store.status]);

  return {
    isAuthenticated: store.isAuthenticated(),
    username: store.username,
    mustChangePassword: store.mustChangePassword,
    login: store.login,
    logout: store.logout,
  };
}
