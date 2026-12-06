import type { ErrorBody, ErrorEnvelope } from "./types";

/** The name the server gives the double-submit CSRF cookie. */
const csrfCookieName = "jellypick_csrf";

/** The header the server reads the CSRF token back from. */
const csrfHeaderName = "X-CSRF-Token";

/** The prefix every API route lives under. */
const apiPrefix = "/api/v1";

/** Methods that mutate state and therefore carry the CSRF token. */
const mutatingMethods = new Set(["POST", "PATCH", "PUT", "DELETE"]);

/** The error every failing request throws, carrying the server code. */
export class ApiError extends Error {
  /** The HTTP status the server answered with. */
  readonly status: number;
  /** The stable machine-readable code of the failure. */
  readonly code: string;
  /** The structured details the server attached, if any. */
  readonly details: unknown;

  constructor(status: number, body: ErrorBody) {
    super(body.message);
    this.name = "ApiError";
    this.status = status;
    this.code = body.code;
    this.details = body.details;
  }
}

/** Reads one cookie value, returning an empty string when it is absent. */
function readCookie(name: string): string {
  const prefix = `${name}=`;
  for (const part of document.cookie.split(";")) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      return decodeURIComponent(trimmed.slice(prefix.length));
    }
  }
  return "";
}

/** Parses a response body, falling back to null when it holds no JSON. */
async function parseBody(response: Response): Promise<unknown> {
  const text = await response.text();
  if (text.length === 0) {
    return null;
  }

  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

/** Turns a failing response into an ApiError, keeping the server wording. */
async function toApiError(response: Response): Promise<ApiError> {
  const parsed = (await parseBody(response)) as ErrorEnvelope | null;
  const body = parsed?.error;
  if (body && typeof body.code === "string" && typeof body.message === "string") {
    return new ApiError(response.status, body);
  }

  return new ApiError(response.status, {
    code: "unexpected_response",
    message: response.statusText || "the server returned an unexpected response",
  });
}

/** Sends one request and resolves with the parsed body, or throws an ApiError. */
export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const headers = new Headers({ Accept: "application/json" });
  const hasBody = body !== undefined;
  if (hasBody) {
    headers.set("Content-Type", "application/json");
  }
  if (mutatingMethods.has(method.toUpperCase())) {
    const token = readCookie(csrfCookieName);
    if (token.length > 0) {
      headers.set(csrfHeaderName, token);
    }
  }

  let response: Response;
  try {
    response = await fetch(`${apiPrefix}${path}`, {
      method,
      headers,
      credentials: "same-origin",
      body: hasBody ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError(0, {
      code: "network_error",
      message: "the server could not be reached",
    });
  }

  if (!response.ok) {
    throw await toApiError(response);
  }

  return (await parseBody(response)) as T;
}

/** Sends a GET request. */
export function get<T>(path: string): Promise<T> {
  return request<T>("GET", path);
}

/** Sends a POST request. */
export function post<T>(path: string, body?: unknown): Promise<T> {
  return request<T>("POST", path, body);
}

/** Sends a PATCH request. */
export function patch<T>(path: string, body?: unknown): Promise<T> {
  return request<T>("PATCH", path, body);
}

/** Sends a PUT request. */
export function put<T>(path: string, body?: unknown): Promise<T> {
  return request<T>("PUT", path, body);
}

/** Sends a DELETE request. */
export function del<T>(path: string): Promise<T> {
  return request<T>("DELETE", path);
}