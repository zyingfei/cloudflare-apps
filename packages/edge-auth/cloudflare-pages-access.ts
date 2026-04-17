export type CloudflareAccessDomain = `https://${string}.cloudflareaccess.com`;

export type PagesAccessEnv = {
  CF_ACCESS_TEAM_DOMAIN?: CloudflareAccessDomain;
  CF_ACCESS_AUD?: string;
};

type PagesAccessOptions = {
  aud: string;
  domain: CloudflareAccessDomain;
};

type PagesAccessContext = {
  env: PagesAccessEnv;
  next: () => Promise<Response>;
};

export function accessConfigured(env: PagesAccessEnv): env is Required<PagesAccessEnv> {
  return Boolean(env.CF_ACCESS_TEAM_DOMAIN && env.CF_ACCESS_AUD);
}

export function runPagesAccessMiddleware<TContext extends PagesAccessContext>(
  context: TContext,
  handleConfiguredContext: (context: TContext, options: PagesAccessOptions) => Promise<Response> | Response,
) {
  if (!accessConfigured(context.env)) {
    return context.next();
  }

  return handleConfiguredContext(context, {
    domain: context.env.CF_ACCESS_TEAM_DOMAIN,
    aud: context.env.CF_ACCESS_AUD,
  });
}
