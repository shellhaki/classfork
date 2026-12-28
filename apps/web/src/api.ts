import type { ApiError, ErrorCode } from "@classfork/shared";

export class CallFailed extends Error {
  readonly code: ErrorCode;
  constructor(code: ErrorCode, message: string) {
    super(message);
    this.code = code;
  }
}

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const answer = await fetch(`/api${path}`, {
    method,
    headers: body === undefined ? {} : { "content-type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!answer.ok) {
    const fail = (await answer.json().catch(() => null)) as ApiError | null;
    throw new CallFailed(fail?.error.code ?? "machine-failed",
      fail?.error.message ?? "Something went wrong. Try again.");
  }
  return answer.status === 204 ? (undefined as T) : ((await answer.json()) as T);
}
