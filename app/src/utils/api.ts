import { HttpError } from "@/features/auth/auth-session";

type ApiOptions = {
  method?: string;
  body?: unknown;
  errorMessage?: string;
  signal?: AbortSignal;
};

type JsonErrorPayload = {
  message?: unknown;
  error_description?: unknown;
  error?: unknown;
};

const readApiErrorMessage = async (res: Response, fallback: string): Promise<string> => {
  const text = await res.text();
  if (!text) return fallback;
  try {
    const parsed = JSON.parse(text) as JsonErrorPayload;
    for (const field of [parsed.message, parsed.error_description, parsed.error]) {
      if (typeof field === "string" && field.trim() !== "") return field;
    }
  } catch {
    // Plain-text error body.
  }
  return text;
};

const apiRequest = async (url: string, options?: ApiOptions): Promise<Response> => {
  const init: RequestInit = { credentials: "same-origin" };
  if (options?.method) init.method = options.method;
  if (options?.signal) init.signal = options.signal;
  if (options?.body instanceof FormData) {
    init.body = options.body;
  } else if (options?.body !== undefined) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(options.body);
  }
  const res = await fetch(url, init);
  if (!res.ok) {
    const message = await readApiErrorMessage(
      res,
      options?.errorMessage || `Request failed (${res.status})`,
    );
    throw new HttpError(message, res.status);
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
