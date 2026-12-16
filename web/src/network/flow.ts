import { compile } from 'zerotier-rule-compiler/rule-compiler.js';

export function compileRules(source: string) {
  const rules: unknown[] = [];
  const caps: Record<string, { id: number; default: boolean; rules: unknown[] }> = {};
  const tags: Record<string, { id: number; default?: number }> = {};
  const error = compile(source, rules, caps, tags);
  if (error) {
    // The upstream lexer counts columns from zero on the first line and one thereafter.
    const [line, offset, message] = error;
    return { error: [Math.max(1, line), Math.max(1, line === 1 ? offset + 1 : offset), message] as const, policy: null };
  }

  const byID = (a: { id: number }, b: { id: number }) => a.id - b.id;
  const policy = JSON.stringify({
    rules,
    capabilities: Object.values(caps).sort(byID),
    tags: Object.values(tags).sort(byID).map((tag) => ({ id: tag.id, default: tag.default ?? null })),
  });
  return { error: null, policy };
}
