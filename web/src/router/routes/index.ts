import type { CustomRoute, ElegantConstRoute, ElegantRoute } from '@elegant-router/types';
import { generatedRoutes } from '../elegant/routes';
import { layouts, views } from '../elegant/imports';
import { transformElegantRoutesToVueRoutes } from '../elegant/transform';

/**
 * custom routes
 *
 * @link https://github.com/soybeanjs/elegant-router?tab=readme-ov-file#custom-route
 */
const customRoutes: CustomRoute[] = [];

/** create routes when the auth route mode is static */
export function createStaticRoutes() {
  const constantRoutes: ElegantRoute[] = [];

  const authRoutes: ElegantRoute[] = [];

  [...customRoutes, ...generatedRoutes].forEach(item => {
    let routeItem: ElegantRoute = item;
    // The firewalld edition currently supports inbound ports only.
    if (routeItem.name === 'route') return;
    if (routeItem.name === 'policy' && routeItem.children) {
      routeItem = { ...routeItem, children: routeItem.children.filter(child => child.name === 'policy_input' || child.name === 'policy_output') } as ElegantRoute;
    }
    if (routeItem.meta?.constant) {
      constantRoutes.push(routeItem);
    } else {
      authRoutes.push(routeItem);
    }
  });

  return {
    constantRoutes,
    authRoutes
  };
}

/**
 * Get auth vue routes
 *
 * @param routes Elegant routes
 */
export function getAuthVueRoutes(routes: ElegantConstRoute[]) {
  return transformElegantRoutesToVueRoutes(routes, layouts, views);
}
