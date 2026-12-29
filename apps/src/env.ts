import { defineEnvVars } from '@sveltejs/kit/env';

const DEFAULT_API_BASE_URL = 'https://api.mahasigma.cloud';

/**
 * SvelteKit 3 env contract: variables are declared here and imported from
 * `$app/env/public` (public) or `$app/env/private` (server only).
 * Only PUBLIC_API_BASE_URL is exposed to the app; it is public and inlined at build time.
 */
export const variables = defineEnvVars({
  PUBLIC_API_BASE_URL: {
    public: true,
    static: true,
    description: 'Base URL API Mahasigma (tanpa slash di akhir), misal https://api.mahasigma.cloud',
    schema: (value) => {
      const trimmed = value?.trim();
      return (trimmed || DEFAULT_API_BASE_URL).replace(/\/+$/, '');
    }
  }
});
