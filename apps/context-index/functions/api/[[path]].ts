import type { PluginData } from "@cloudflare/pages-plugin-cloudflare-access";

const MAX_BODY_BYTES = 2 * 1024 * 1024;
const HOP_BY_HOP_HEADERS = new Set([
  "connection",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailer",
  "transfer-encoding",
  "upgrade",
]);

const STRIP_REQUEST_HEADERS = [
  "cookie",
  "origin",
  "referer",
  "cf-access-token",
  "cf-access-jwt-assertion",
  "cf-access-client-id",
  "cf-access-client-secret",
  "x-context-index-bff-token",
  "x-context-index-user-email",
  "x-context-index-user-subject",
  "x-context-index-auth-type",
];

type Env = {
  ORIGIN_URL?: string;
  CF_ACCESS_CLIENT_ID?: string;
  CF_ACCESS_CLIENT_SECRET?: string;
  BFF_SHARED_SECRET?: string;
};

type Context = {
  env: Env;
  data?: PluginData;
  request: Request;
};

function authType(payload: Record<string, unknown> | null | undefined) {
  return payload?.email ? "user" : "service";
}

export async function onRequest(context: Context) {
  const origin = context.env?.ORIGIN_URL;
  if (!origin) {
    return new Response("Missing ORIGIN_URL", { status: 500 });
  }

  if (["POST", "PUT", "PATCH"].includes(context.request.method)) {
    const contentLength = Number(context.request.headers.get("content-length") ?? "0");
    if (contentLength > MAX_BODY_BYTES) {
      return new Response("Request body too large", { status: 413 });
    }
  }

  const incoming = new URL(context.request.url);
  const upstream = new URL(origin);
  upstream.pathname = incoming.pathname;
  upstream.search = incoming.search;

  const headers = new Headers(context.request.headers);
  for (const header of HOP_BY_HOP_HEADERS) {
    headers.delete(header);
  }
  for (const header of STRIP_REQUEST_HEADERS) {
    headers.delete(header);
  }

  const accessPayload = context.data?.cloudflareAccess?.JWT?.payload;
  if (accessPayload) {
    const email = typeof accessPayload.email === "string" ? accessPayload.email : "";
    const subject = typeof accessPayload.sub === "string" ? accessPayload.sub : "";
    if (email) {
      headers.set("X-Context-Index-User-Email", email);
    }
    if (subject) {
      headers.set("X-Context-Index-User-Subject", subject);
    }
    headers.set("X-Context-Index-Auth-Type", authType(accessPayload));
  }

  if (context.env?.CF_ACCESS_CLIENT_ID && context.env?.CF_ACCESS_CLIENT_SECRET) {
    headers.set("CF-Access-Client-Id", context.env.CF_ACCESS_CLIENT_ID);
    headers.set("CF-Access-Client-Secret", context.env.CF_ACCESS_CLIENT_SECRET);
  }
  if (context.env?.BFF_SHARED_SECRET) {
    headers.set("X-Context-Index-Bff-Token", context.env.BFF_SHARED_SECRET);
  }

  const requestInit: RequestInit = {
    method: context.request.method,
    headers,
  };
  if (!["GET", "HEAD"].includes(context.request.method)) {
    requestInit.body = context.request.body;
  }

  const response = await fetch(upstream.toString(), requestInit);
  const responseHeaders = new Headers(response.headers);
  if (incoming.pathname.startsWith("/api/v1/impact") || incoming.pathname.startsWith("/api/v1/search")) {
    responseHeaders.set("Cache-Control", "public, max-age=60");
  }

  return new Response(response.body, {
    status: response.status,
    headers: responseHeaders,
  });
}
