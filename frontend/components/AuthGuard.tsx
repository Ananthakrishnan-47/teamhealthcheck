'use client';

import { useEffect, useState } from 'react';
import { usePathname, useRouter } from 'next/navigation';
import { getCurrentUser, refreshCurrentUser } from '@/lib/auth';

const PUBLIC_PATHS = ['/', '/login', '/auth/callback'];

// The stored user is refreshed from the backend once per page load (a reload
// or a fresh tab), not on every client-side navigation.
let refreshedThisLoad = false;

export default function AuthGuard({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [authorized, setAuthorized] = useState(false);

  useEffect(() => {
    setAuthorized(false);
    let cancelled = false;

    const run = async () => {
      let user = getCurrentUser();
      const isPublicPath = PUBLIC_PATHS.includes(pathname);

      // Pick up role and pod changes from an org sync before any page reads the
      // cookie. If the refresh fails the cookie as it stands is used.
      if (user && !refreshedThisLoad && pathname !== '/login') {
        refreshedThisLoad = true;
        user = (await refreshCurrentUser()) ?? user;
        if (cancelled) return;
      }

      if (!user && !isPublicPath) {
        router.replace('/login');
        return;
      }

      if (user) {
        const hierarchyLevelId = user.hierarchyLevel || user.hierarchyLevelId;

        if (pathname === '/login') {
          if (hierarchyLevelId === 'admin' || hierarchyLevelId === 'level-admin') {
            router.replace('/admin');
          } else if (hierarchyLevelId === 'level-1' || hierarchyLevelId === 'level-2' || hierarchyLevelId === 'level-3') {
            router.replace('/manager');
          } else if (hierarchyLevelId === 'level-4') {
            router.replace('/dashboard');
          } else if (hierarchyLevelId === 'level-5') {
            router.replace('/home');
          } else {
            router.replace('/home');
          }
          return;
        }

        if (pathname === '/survey') {
          if (hierarchyLevelId !== 'level-4' && hierarchyLevelId !== 'level-5') {
            if (hierarchyLevelId === 'admin' || hierarchyLevelId === 'level-admin') {
              router.replace('/admin');
            } else {
              router.replace('/manager');
            }
            return;
          }
        }
      }

      setAuthorized(true);
    };

    run();
    return () => {
      cancelled = true;
    };
  }, [pathname, router]);

  if (!authorized) {
    return null;
  }

  return <>{children}</>;
}
