import type { Affected, Range } from './types';

// Hours a teacher has chosen but not saved, kept while they decide about booked classes.
export type Draft = { hours: Range[]; repeatWeeks: number; until: string };
let pending: { draft: Draft; affected: Affected[] } | null = null;
let done = '';

export const setPending = (p: typeof pending) => { pending = p; };
export const getPending = () => pending;
export const setSaved = (message: string) => { done = message; pending = null; };
export const takeSaved = () => { const m = done; done = ''; return m; };
