import type { NextConfig } from "next";
const config: NextConfig = { output: "standalone", poweredByHeader: false, outputFileTracingRoot: process.cwd(), turbopack: { root: process.cwd() } };
export default config;
