import { HttpError } from "@/features/auth/auth-session";

type ApiOptions = {
  method?: string;
  body?: unknown;
  errorMessage?: string;
  signal?: AbortSignal;
};

const apiRequest = async (url: string, options?: ApiOptions): Promise<Response> => {
  const init: RequestInit = {};
  if (options?.method) init.method = options.method;
  if (options?.signal) init.signal = options.signal;
  if (options?.body !== undefined) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(options.body);
  }
  const res = await fetch(url, init);
  if (!res.ok) {
    const message = await res.text();
    throw new HttpError(message || options?.errorMessage || `Request failed (${res.status})`, res.status);
  }
  return res;
};

export const apiJson = async <T>(url: string, options?: ApiOptions): Promise<T> => {
  const res = await apiRequest(url, options);
  return res.json() as Promise<T>;
};

export const apiArray = async <T>(url: string, options?: ApiOptions): Promise<T[]> => {
  const data = await apiJson<unknown>(url, options);
  return Array.isArray(data) ? (data as T[]) : [];
};

export const apiVoid = async (url: string, options?: ApiOptions): Promise<void> => {
  await apiRequest(url, options);
};
