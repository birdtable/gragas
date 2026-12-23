// The one way a test says how the network answers (web.testing.12): a handler
// for one address, built from a reply. It reads no file, so a test in a browser
// takes it as one in Node does. No test writes a handler of its own.
import { http, HttpResponse, type RequestHandler } from "msw";

export type Reply =
  /** A contract document, served as JSON. */
  | Readonly<{ document: unknown }>
  /** A document's text, as it lies in its file. */
  | Readonly<{ text: string }>
  /** A status with no body. */
  | Readonly<{ status: number }>
  | "no network";

function response(reply: Reply): Response {
  if (reply === "no network") return HttpResponse.error();
  if ("status" in reply) {
    return new HttpResponse(null, { status: reply.status });
  }
  return new HttpResponse(
    "text" in reply ? reply.text : JSON.stringify(reply.document),
    { headers: { "Content-Type": "application/json" } },
  );
}

/**
 * Answers a GET of `url`. A reply that is a function is asked at each request,
 * with the last segment of the address: for a count, or for a whole folder.
 */
export function answers(
  url: string,
  reply: Reply | ((file: string) => Reply),
  options?: Readonly<{ once: boolean }>,
): RequestHandler {
  return http.get(
    url,
    ({ request }) => {
      const file = new URL(request.url).pathname.split("/").at(-1) ?? "";
      return response(typeof reply === "function" ? reply(file) : reply);
    },
    options,
  );
}
