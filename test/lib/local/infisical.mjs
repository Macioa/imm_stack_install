/**
 * The local Infisical of the cloud tests, with a new project for this run. The sample logs in to it
 * and loads its settings each time it starts, as it would from Infisical cloud.
 *
 * It holds one made-up setting, and the sign-in and payment keys from Infisical cloud when its CLI
 * is logged in on this computer. Values go from there to this project in memory, are never
 * printed, and are deleted with the project when the run ends.
 *
 * @module test/lib/local/infisical
 * @example
 * ```js
 * import { connectInfisical } from "./infisical.mjs";
 * const { infisical, names, setting, stop } = await connectInfisical();
 * ```
 */
import { LOCAL, projectFor, startInfisical, stopInfisical } from "../../cloud/lib/infisical.mjs";
import { readProviderKeys } from "./provider_keys.mjs";

const ENVIRONMENT = "dev";
const SETTING = "read from the local Infisical";

const connectInfisical = async () => {
  const project = await projectFor(await startInfisical(), "local"),
    _saved = await project.save(ENVIRONMENT, { ...readProviderKeys(), E2E_SETTING: SETTING });
  return {
    infisical: {
      INFISICAL_SITE_URL: LOCAL,
      INFISICAL_PROJECT_ID: project.id,
      INFISICAL_CLIENT_ID: project.clientId,
      INFISICAL_CLIENT_SECRET: project.clientSecret,
    },
    names: await project.names(ENVIRONMENT),
    setting: SETTING,
    stop: () => project.remove().finally(stopInfisical),
  };
};

export { connectInfisical };
