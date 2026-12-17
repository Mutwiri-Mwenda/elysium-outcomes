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
    return value.origin;
  } catch {
    throw new Error(
      "OUTCOMES_API_URL must be a trusted HTTP(S) origin without credentials, path, query or fragment",
    );
  }
})();
const config: NextConfig = {
  devIndicators: false,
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
