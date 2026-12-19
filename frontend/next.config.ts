import type { NextConfig } from "next";
const apiOrigin = (() => {
  try {
    const value = new URL(
      process.env.OUTCOMES_API_URL || "http://127.0.0.1:8080",
    );
    if (
      !["http:", "https:"].includes(value.protocol) ||
      !value.hostname ||
      value.username ||
      value.password ||
      value.search ||
      value.hash ||
      (value.pathname !== "/" && value.pathname !== "")
    )
      throw new Error();
    if (process.env.VERCEL && value.origin !== "https://api.kataret.xyz")
      throw new Error();
    return value.origin;
  } catch {
    throw new Error(
      "OUTCOMES_API_URL must be a trusted HTTP(S) origin without credentials, path, query or fragment",
    );
  }
})();
const config: NextConfig = {
  devIndicators: false,
  poweredByHeader: false,
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          {
            key: "Content-Security-Policy",
            value:
              "default-src 'self'; script-src 'self' 'unsafe-inline'" +
              (process.env.NODE_ENV === "development" ? " 'unsafe-eval'" : "") +
              "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'",
          },
          { key: "Referrer-Policy", value: "no-referrer" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          {
            key: "Permissions-Policy",
            value: "camera=(), microphone=(), geolocation=()",
          },
        ],
      },
    ];
  },
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: `${apiOrigin}/api/:path*`,
      },
    ];
  },
};
export default config;
