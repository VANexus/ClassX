import path from "node:path";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  transpilePackages: ["@socl-x/design-system"],
  basePath: process.env.NEXT_PUBLIC_BASE_PATH ?? "",
  cacheComponents: true,
  partialPrefetching: true,
  experimental: {
    serverActions: {
      bodySizeLimit: "16mb",
      allowedOrigins: ["172.18.88.5", "127.0.0.1:13100", "localhost:13100"],
    },
  },
  async rewrites() {
    const goApiBase = process.env.GO_API_BASE ?? "http://127.0.0.1:8080";
    return [
      {
        source: "/api/:path*",
        destination: `${goApiBase}/api/:path*`,
      },
    ];
  },
  turbopack: {
    root: path.resolve("."),
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
