import type { Credit, Range, WeekTime } from './types';

export const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
export const MONDAY_FIRST = [1, 2, 3, 4, 5, 6, 0];
const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];

// Calendar days are handled in UTC so the phone's own time zone never shifts them.
const parse = (day: string) => new Date(day + 'T00:00:00Z');
const iso = (d: Date) => d.toISOString().slice(0, 10);

export const weekdayOf = (day: string) => parse(day).getUTCDay();
export const dateOf = (day: string) => parse(day).getUTCDate();
export const monthOf = (day: string) => day.slice(0, 7);
export const addDays = (day: string, n: number) => { const d = parse(day); d.setUTCDate(d.getUTCDate() + n); return iso(d); };
export const addMonths = (month: string, n: number) => { const d = parse(month + '-01'); d.setUTCMonth(d.getUTCMonth() + n); return iso(d).slice(0, 7); };
export const mondayOf = (day: string) => addDays(day, -((weekdayOf(day) + 6) % 7));

/** Tue 19 Jan */
export const shortDay = (day: string) => `${WEEKDAYS[weekdayOf(day)].slice(0, 3)} ${dateOf(day)} ${MONTHS[+day.slice(5, 7) - 1].slice(0, 3)}`;
/** 21 to 27 Dec, or 28 Dec to 3 Jan */
export const dayRange = (a: string, b: string) => {
  const [x, y] = [a, b].map((d) => shortDay(d).slice(4));
  return a === b ? x : `${monthOf(a) === monthOf(b) ? dateOf(a) : x} to ${y}`;
};
/** Tuesday 19 January */
export const longDay = (day: string) => `${WEEKDAYS[weekdayOf(day)]} ${dateOf(day)} ${MONTHS[+day.slice(5, 7) - 1]}`;
/** 19 January */
export const plainDay = (day: string) => `${dateOf(day)} ${MONTHS[+day.slice(5, 7) - 1]}`;
/** January, or January 2026 outside this year */
export const monthName = (month: string, today: string) => MONTHS[+month.slice(5, 7) - 1] + (month.slice(0, 4) === today.slice(0, 4) ? '' : ' ' + month.slice(0, 4));

/** 5:00 pm */
export const time = (min: number) => `${((Math.floor(min / 60) + 11) % 12) + 1}:${String(min % 60).padStart(2, '0')} ${min % 1440 < 720 ? 'am' : 'pm'}`;
/** 5 pm, or 5:30 pm */
export const brief = (min: number) => time(min).replace(':00', '');
/** Minutes after midnight right now, where the school is. */
export const minutesNow = (timeZone: string) => {
  const [h, m] = new Intl.DateTimeFormat('en-GB', { timeZone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(new Date()).split(':');
  return +h * 60 + +m;
};
/** 3 to 8 pm, or 10 am to 1 pm */
export const span = (a: number, b: number) => {
  const [x, y] = [brief(a), brief(b)];
  return `${x.slice(-2) === y.slice(-2) ? x.slice(0, -3) : x} to ${y}`;
};
/** Tuesdays, 5:00 pm */
export const weekTime = (w: WeekTime) => `${WEEKDAYS[w.weekday]}s, ${time(w.start)}`;

export const count = (n: number, one: string, many = one + 's') => `${n} ${n === 1 ? one : many}`;
export const list = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);
export const first = (name: string) => name.split(' ')[0];
export const duration = (minutes: number) => {
  const h = Math.floor(minutes / 60), m = minutes % 60;
  return !m ? count(h, 'hour') : h ? `${h} h ${m} min` : `${m} min`;
};
export const money = (minor: number, currency: string) =>
  new Intl.NumberFormat(undefined, { style: 'currency', currency, minimumFractionDigits: minor % 100 ? 2 : 0, maximumFractionDigits: 2 }).format(minor / 100);

/** Days with the same hours share a line: "Tue and Thu, 3 to 8 pm". */
export function hoursSummary(hours: Range[]): string[] {
  const groups = new Map<string, number[]>();
  for (const wd of MONDAY_FIRST) {
    const hs = hours.filter((h) => h.weekday === wd).sort((a, b) => a.start - b.start);
    // Split hours are kept short here, "10 to 1 and 2 to 5 pm"; the day itself shows them in full.
    const text = list(hs.map((h, i) => (i < hs.length - 1 ? span(h.start, h.end).replace(/ [ap]m/g, '') : span(h.start, h.end))));
    if (text) groups.set(text, [...(groups.get(text) ?? []), wd]);
  }
  return [...groups].map(([text, days]) => `${list(days.map((d) => WEEKDAYS[d].slice(0, 3)))}, ${text}`);
}

const REASON = { missed: 'which you missed', student_cancelled: 'which you cancelled', teacher_cancelled: 'which your teacher cancelled' };

/** The one line under "N make-up credits". Credits arrive with the first to end first. */
export function creditLine(cs: Credit[]): string {
  const [a] = cs;
  if (cs.length === 1) return `For ${shortDay(a.classDay)}, ${REASON[a.reason]}. ${a.useBy ? `Use it by ${plainDay(a.useBy)}.` : 'Use it any time.'}`;
  if (!a.useBy) return 'Use them any time.';
  const open = cs.filter((c) => !c.useBy).length;
  if (open === cs.length - 1) return `Use one by ${plainDay(a.useBy)}. ${open === 1 ? 'The other has' : 'The others have'} no end date.`;
  return `Use the first by ${plainDay(a.useBy)}.`;
}
