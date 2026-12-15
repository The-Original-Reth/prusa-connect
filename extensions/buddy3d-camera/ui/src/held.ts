// The one store and the bound `t`, held for the module's components. The host
// arrives before any component is mounted, so there is no component for
// `setContext` to hang them on.
import type { ModuleHost } from '@prusa/connect-ui/slots';

import { Buddy3d } from './buddy3d.svelte';

interface Held {
  readonly host: ModuleHost;
  readonly store: Buddy3d;
  readonly t: ModuleHost['t'];
  readonly namespace: string;
}

let current: Held | undefined;

export const hold = (host: ModuleHost): void => {
  current = {
    host,
    store: new Buddy3d(host),
    t: host.t,
    namespace: host.namespace,
  };
};

export const held = (): Held => {
  if (current === undefined)
    throw new Error('buddy3d-camera: the module was not set up');

  return current;
};
