/**
 * Sign-in gateway integration (REQ-0014). Behind the household gateway, Lumen ties its viewer
 * profile to the signed-in account; served directly, nothing changes.
 */
export interface GatewayIdentity {
  user: string;
  name: string;
  color: string;
  admin: boolean;
  kids: boolean;
  theme: string;
  units: string;
  lang: string;
  profileId: string;
}

/** Ask the Lumen server whether a gateway account is signed in. */
export async function fetchGatewayIdentity(): Promise<GatewayIdentity | null> {
  try {
    const res = await fetch('api/identity', { cache: 'no-store' });
    if (!res.ok) return null;
    const data = await res.json();
    return data?.signedIn && data.identity?.profileId ? (data.identity as GatewayIdentity) : null;
  } catch {
    return null;
  }
}

/** Load the gateway's shared account menu (<gate-user-menu>), only when a gateway is present. */
export function loadGatewayMenu(): void {
  const src = '/_gate/static/sso.js';
  import(/* @vite-ignore */ src).catch(() => {
    // The menu is optional; Lumen keeps working without it.
  });
}

/** Map gateway avatar colours onto Lumen's profile badge palette. */
export function lumenColor(color: string): string {
  switch (color) {
    case 'rose':
    case 'fuchsia':
      return 'rose';
    case 'orange':
    case 'amber':
      return 'amber';
    case 'lime':
    case 'emerald':
    case 'teal':
      return 'emerald';
    case 'violet':
    case 'indigo':
      return 'purple';
    default:
      return 'sky';
  }
}
