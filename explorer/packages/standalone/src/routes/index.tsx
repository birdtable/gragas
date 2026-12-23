// The bare address goes to the rules table. It names no search key, so one is
// refused here rather than dropped by the redirect (web.states.6).
import { createFileRoute, redirect } from "@tanstack/react-router";
import * as z from "zod";

export const Route = createFileRoute("/")({
  validateSearch: z.strictObject({}),
  beforeLoad: () => {
    // eslint-disable-next-line @typescript-eslint/only-throw-error -- the router's redirect is thrown by design
    throw redirect({ to: "/rules", replace: true });
  },
});
