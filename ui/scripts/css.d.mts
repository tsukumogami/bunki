// Types for css.mjs, so the page tests can import it under tsc.

export class CssError extends Error {
  constructor(file: string, line: number, message: string);
  file: string;
  line: number;
}

export interface Declaration {
  property: string;
  value: string;
  line: number;
}

export type CssNode =
  | { type: "import"; path: string; line: number }
  | { type: "rule"; selectors: string[]; declarations: Declaration[]; media: string | null; line: number }
  | { type: "font-face"; declarations: Declaration[]; line: number }
  | { type: "keyframes"; name: string; frames: { selector: string; declarations: Declaration[]; line: number }[]; line: number };

export function readStylesheet(source: string, file: string): CssNode[];

export interface Token {
  kind: "colour" | "alias" | "length" | "font";
  value: string;
  to?: string;
  line: number;
}

export interface Tokens {
  light: Map<string, Token>;
  dark: Map<string, Token>;
}

export function tokenValue(name: string, value: string, file: string, line: number): Omit<Token, "line">;
export function readTokens(source: string, file: string): Tokens;
export function resolveColours(tokens: Tokens, mode: "light" | "dark", file: string): Map<string, string>;
export function readDesignTokens(html: string, file: string): Tokens;
export function compareTokens(design: Tokens, ours: Tokens): string[];
export function contrastRatio(a: string, b: string): number;

export const FLOORS: { text: number; mark: number };

export interface ContrastPair {
  fg: string;
  bg: string;
  kind: "text" | "mark";
}

export interface ContrastConfig {
  pairs: ContrastPair[];
  decorative: string[];
}

export function checkContrast(source: string, config: unknown, file: string): { lines: string[]; failures: string[] };

export interface SpacingException {
  file: string;
  selector: string;
  property: string;
  value: string;
}

export interface LintOptions {
  tokens: Set<string>;
  exceptions: SpacingException[];
}

export function lintCss(file: string, source: string, options: LintOptions): { problems: string[]; used: Set<number> };
export function lintSheets(sheets: { file: string; text: string }[], options: LintOptions): string[];
export const MACHINE: Set<string>;
export function lintType(sheets: { file: string; text: string }[], tokensSource: string, tokensFile: string): string[];
