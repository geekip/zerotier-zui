declare module 'zerotier-rule-compiler/rule-compiler.js' {
  export function compile(
    source: string,
    rules: unknown[],
    capabilities: Record<string, { id: number; default: boolean; rules: unknown[] }>,
    tags: Record<string, { id: number; default?: number }>,
  ): [number, number, string] | null;
}
