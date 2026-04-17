import cloudflareAccessPlugin from "@cloudflare/pages-plugin-cloudflare-access";
import type { PluginData } from "@cloudflare/pages-plugin-cloudflare-access";
import {
  runPagesAccessMiddleware,
  type PagesAccessEnv,
} from "../../../packages/edge-auth/cloudflare-pages-access";

type Context = {
  env: PagesAccessEnv;
  data: PluginData;
  next: () => Promise<Response>;
  request: Request;
};

export async function onRequest(context: Context) {
  return runPagesAccessMiddleware(context, (configuredContext, options) => {
    return cloudflareAccessPlugin(options)(configuredContext);
  });
}
