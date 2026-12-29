// Types for testwatch.mjs, so the page tests can import it under tsc.

export function readParents(text: string): Map<number, number>;
export function readTop(text: string): Map<number, number>;
export function readStatus(text: string): { parent: number; memory: number };
export function parents(): Map<number, number>;
export function memory(pids: number[]): Map<number, number>;
export function under(started: Map<number, number>, pid: number): number[];
