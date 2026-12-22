/// <reference types="vite/client" />

declare module "@/lib/inspector-known-limits.mjs" {
  export * from "@/lib/inspector-known-limits";
}

declare module "@/lib/inspector-mailto-report.mjs" {
  export * from "@/lib/inspector-mailto-report";
}

interface ImportMetaEnv {
  readonly VITE_RUNTIME_BASE?: string;
  readonly VITE_AWS_REGION?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
