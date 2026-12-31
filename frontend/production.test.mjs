import { test } from "node:test";
import assert from "node:assert/strict";
process.env.VERCEL = "1";
process.env.NODE_ENV = "production";
test("production requires the Kataret API origin and same-origin browser reads", async () => {
  for (const [i, origin] of [
    "",
    "http://api.kataret.xyz",
    "https://api.kataret.xyz.example",
    "https://user@api.kataret.xyz",
    "https://api.kataret.xyz/path",
    "https://api.kataret.xyz?token=redacted",
  ].entries()) {
    process.env.OUTCOMES_API_URL = origin;
    await assert.rejects(
      import("./next.config.ts?invalid=" + i),
      /trusted HTTP/,
    );
  }
  process.env.OUTCOMES_API_URL = "https://api.kataret.xyz";
  const { default: config } = await import("./next.config.ts?production");
  assert.deepEqual(await config.rewrites(), [
    {
      source: "/api/:path*",
      destination: "https://api.kataret.xyz/api/:path*",
    },
  ]);
  const [{ headers }] = await config.headers();
  const csp = headers.find((h) => h.key === "Content-Security-Policy").value;
  assert.match(csp, /connect-src 'self';/);
  assert.match(csp, /frame-ancestors 'none';/);
  assert.doesNotMatch(csp, /unsafe-eval/);
});
