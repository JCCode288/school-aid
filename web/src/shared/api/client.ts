import createFetchClient, { type Middleware } from "openapi-fetch";
import createClient from "openapi-react-query";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public field?: string,
    public details?: unknown,
  ) {
    super(code);
  }
}

type Listener = (token: string | null) => void;

let accessToken: string | null = null;
let refreshing: Promise<string | null> | null = null;
const listeners = new Set<Listener>();
const channel = typeof BroadcastChannel !== "undefined" ? new BroadcastChannel("aid-session") : null;

export function currentToken() {
  return accessToken;
}

export function setToken(token: string | null, announce = true) {
  accessToken = token;
  listeners.forEach((l) => l(token));
  if (announce && token === null) channel?.postMessage("out");
}

export function onToken(l: Listener) {
  listeners.add(l);
  return () => {
    listeners.delete(l);
  };
}

channel?.addEventListener("message", (e) => {
  if (e.data === "out") setToken(null, false);
});

export function refresh(): Promise<string | null> {
  refreshing ??= fetch("/api/auth/refresh", { method: "POST", credentials: "same-origin" })
    .then(async (r) => {
      if (!r.ok) return null;
      const body = (await r.json()) as { access_token: string };
      setToken(body.access_token);
      return body.access_token;
    })
    .catch(() => null)
    .finally(() => {
      refreshing = null;
    });
  return refreshing;
}

const retained = new Map<string, Request>();

const auth: Middleware = {
  async onRequest({ request, id }) {
    if (accessToken) request.headers.set("Authorization", `Bearer ${accessToken}`);
    retained.set(id, request.clone());
    return request;
  },
  async onResponse({ response, id }) {
    const original = retained.get(id);
    retained.delete(id);
    if (response.status !== 401 || !original || original.url.endsWith("/auth/refresh") || original.url.endsWith("/auth/login")) return response;
    const body = (await response.clone().json().catch(() => ({}))) as { code?: string };
    if (body.code !== "token_expired") return response;
    const token = await refresh();
    if (!token) {
      setToken(null);
      return response;
    }
    original.headers.set("Authorization", `Bearer ${token}`);
    return fetch(original);
  },
};

export const fetchClient = createFetchClient<paths>({ baseUrl: "/api", credentials: "same-origin" });
fetchClient.use(auth);

export const $api = createClient(fetchClient);

export function toApiError(error: unknown, status = 0): ApiError {
  const e = error as { code?: string; field?: string; details?: unknown } | undefined;
  return new ApiError(status, e?.code ?? "internal_error", e?.field, e?.details);
}

export function list<T>(v: { items: T[] | null } | undefined): T[] {
  return v?.items ?? [];
}

export async function authFetch(url: string, init: RequestInit = {}): Promise<Response> {
  const send = (token: string | null) => {
    const headers = new Headers(init.headers);
    if (token) headers.set("Authorization", `Bearer ${token}`);
    return fetch(url, { ...init, headers, credentials: "same-origin" });
  };
  let res = await send(accessToken);
  if (res.status === 401) {
    const code = ((await res.clone().json().catch(() => ({}))) as { code?: string }).code;
    if (code === "token_expired") {
      const token = await refresh();
      if (token) res = await send(token);
    }
  }
  return res;
}

export async function download(path: string, fallbackName: string) {
  const res = await authFetch(`/api${path}`);
  if (!res.ok) throw toApiError(await res.json().catch(() => ({})), res.status);
  const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? fallbackName;
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

export function upload<T>(path: string, form: FormData, onProgress?: (fraction: number) => void): Promise<T> {
  const attempt = (token: string | null) =>
    new Promise<{ status: number; body: any }>((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", `/api${path}`);
      if (token) xhr.setRequestHeader("Authorization", `Bearer ${token}`);
      xhr.upload.onprogress = (e) => e.lengthComputable && onProgress?.(e.loaded / e.total);
      xhr.onerror = () => reject(new ApiError(0, "offline"));
      xhr.onload = () => resolve({ status: xhr.status, body: safeJson(xhr.responseText) });
      xhr.send(form);
    });
  return (async () => {
    let r = await attempt(accessToken);
    if (r.status === 401 && r.body?.code === "token_expired") {
      const token = await refresh();
      if (token) r = await attempt(token);
    }
    if (r.status >= 200 && r.status < 300) return r.body as T;
    throw toApiError(r.body, r.status);
  })();
}

function safeJson(s: string) {
  try {
    return JSON.parse(s);
  } catch {
    return {};
  }
}
