import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, useWindowDimensions, View } from 'react-native';
import { api } from '@/lib/api';
import { addDays, addMonths, count, dateOf, dayRange, duration, longDay, MONDAY_FIRST, mondayOf, monthName, monthOf, shortDay, span, WEEKDAYS } from '@/lib/format';
import { useMe } from '@/lib/session';
import { color, radius, space } from '@/lib/theme';
import type { DayTaught } from '@/lib/types';
import { Card, IconButton, Load, Row, Screen, Segments, T } from '@/ui';

const VIEWS = [['week', 'Week'], ['month', 'Month']] as const;
const BLANK = '\u00a0'; // keeps a line's height while it has nothing to say
const sum = (ds: DayTaught[], k: 'classes' | 'minutes') => ds.reduce((n, d) => n + d[k], 0);

/** Only finished classes count, on every part of this screen. */
export default function HoursScreen() {
  const me = useMe();
  const [view, setView] = useState<'week' | 'month'>('week');
  const [day, setDay] = useState(me.today); // any day in the week or month on screen
  const week = view === 'week';
  const from = week ? mondayOf(day) : monthOf(day) + '-01';
  const to = week ? addDays(from, 6) : addDays(addMonths(monthOf(day), 1) + '-01', -1);
  const now = me.today >= from && me.today <= to;
  const q = useQuery({ queryKey: ['taught', from, to], queryFn: () => api.get<DayTaught[]>(`/taught?from=${from}&to=${to}`) });
  const go = (n: number) => setDay(week ? addDays(day, 7 * n) : addMonths(monthOf(day), n) + '-01');
  const days = Array.from({ length: week ? 7 : dateOf(to) }, (_, i) => addDays(from, i));
  const taught = q.data ?? [];
  // Coming back to the current month or week lands on today.
  const show = (v: 'week' | 'month') => { if (now) setDay(me.today); setView(v); };
  return (
    <Screen refresh title={me.name} detail="Hours" action={<Segments options={VIEWS} value={view} onPick={show} />}>
      <View style={{ gap: space.xl }}>
        <View style={s.card}>
          <View style={s.period}>
            <IconButton on name="prev" label={week ? 'Previous week' : 'Previous month'} onPress={() => go(-1)} />
            <T v="strong" on center style={{ flex: 1 }}>{week ? dayRange(from, to) : monthName(monthOf(day), me.today)}</T>
            <IconButton on name="next" label={week ? 'Next week' : 'Next month'} disabled={to >= me.today} onPress={() => go(1)} />
          </View>
          <View style={s.total}>
            <T v="display" on style={{ fontSize: 32, lineHeight: 40 }}>{q.data ? duration(sum(taught, 'minutes')) : BLANK}</T>
            <T v="small" on style={s.soft}>{q.data ? count(sum(taught, 'classes'), 'class', 'classes') : BLANK}</T>
          </View>
          {week ? <Bars days={days} taught={taught} today={q.data ? me.today : ''} /> : <Heat days={days} taught={taught} today={q.data ? me.today : ''} />}
        </View>
        <Load query={q}>{(ds) => ds.length === 0 ? <T muted>{now ? `No classes finished yet this ${view}.` : `No classes taught this ${view}.`}</T> : (
          <View style={{ gap: space.m }}>
            <T v="strong">{week ? 'Day by day' : 'Week by week'}</T>
            <Card style={{ paddingVertical: 0, paddingHorizontal: space.l }}>
              {week
                ? ds.map((d, i) => (
                  <Row key={d.day} tight title={shortDay(d.day)} detail={`${count(d.classes, 'class', 'classes')}, ${span(d.start, d.end)}`} value={duration(d.minutes)} last={i === ds.length - 1}
                    onPress={() => router.navigate({ pathname: '/teacher', params: { day: d.day, at: Date.now() } })} />
                ))
                : weeksOf(ds, from, to).map((w, i, all) => (
                  <Row key={w.from} tight title={dayRange(w.from, w.to)} detail={count(sum(w.days, 'classes'), 'class', 'classes') + (me.today >= w.from && me.today <= w.to ? ' so far' : '')} value={duration(sum(w.days, 'minutes'))} last={i === all.length - 1}
                    onPress={() => { setDay(w.days[0].day); setView('week'); }} />
                ))}
            </Card>
          </View>
        )}</Load>
      </View>
    </Screen>
  );
}

/** The weeks that have classes, cut off at the ends of the month. */
function weeksOf(ds: DayTaught[], from: string, to: string) {
  const weeks = new Map<string, DayTaught[]>();
  for (const d of ds) weeks.set(mondayOf(d.day), [...(weeks.get(mondayOf(d.day)) ?? []), d]);
  return [...weeks].map(([m, days]) => ({ days, from: m < from ? from : m, to: addDays(m, 6) > to ? to : addDays(m, 6) }));
}

type ChartProps = { days: string[]; taught: DayTaught[]; today: string };
const spoken = (day: string, min: number) => `${longDay(day)}, ${min ? duration(min) : 'nothing taught'}`;

/** A bar for each day of a week. Days after `today` have none, which is all of them until the hours load. */
function Bars({ days, taught, today }: ChartProps) {
  const most = Math.max(60, ...taught.map((d) => d.minutes));
  return (
    <View style={{ flexDirection: 'row', gap: space.xs }}>
      {days.map((day) => {
        const min = taught.find((d) => d.day === day)?.minutes ?? 0, ahead = day > today;
        return (
          <View key={day} accessible={!ahead} accessibilityLabel={ahead ? undefined : spoken(day, min)} style={{ flex: 1, alignItems: 'center', gap: space.xs }}>
            <T v="caption" on lines={1} style={!min && s.faint}>{ahead ? BLANK : `${+(min / 60).toFixed(2)}h`}</T>
            <View style={{ height: 72, width: '100%', justifyContent: 'flex-end' }}>
              {!ahead && <View style={[{ height: min ? Math.max(8, Math.round(72 * min / most)) : 4, borderRadius: 4, backgroundColor: color.onPrimary }, !min && { opacity: 0.25 }]} />}
            </View>
            <T v="caption" on lines={1} style={!min && s.faint}>{WEEKDAYS[new Date(day + 'T00:00:00Z').getUTCDay()].slice(0, 3)}</T>
          </View>
        );
      })}
    </View>
  );
}

const SHADES = [0.1, 0.35, 0.65, 1];
/** A month where busier days are lighter. Days still to come have no square. */
function Heat({ days, taught, today }: ChartProps) {
  const { fontScale } = useWindowDimensions();
  const most = Math.max(60, ...taught.map((d) => d.minutes));
  const cells: (string | null)[] = [...Array.from({ length: MONDAY_FIRST.indexOf(new Date(days[0] + 'T00:00:00Z').getUTCDay()) }, () => null), ...days];
  while (cells.length % 7) cells.push(null);
  return (
    <View style={{ gap: space.xs }}>
      <View style={{ flexDirection: 'row', gap: space.xs }}>{MONDAY_FIRST.map((w) => <T key={w} v="caption" on center lines={1} style={[{ flex: 1 }, s.soft]}>{WEEKDAYS[w].slice(0, 3)}</T>)}</View>
      {Array.from({ length: cells.length / 7 }, (_, w) => (
        <View key={w} style={{ flexDirection: 'row', gap: space.xs }}>
          {cells.slice(w * 7, w * 7 + 7).map((day, i) => {
            if (!day) return <View key={i} style={{ flex: 1 }} />;
            const min = taught.find((d) => d.day === day)?.minutes ?? 0, ahead = day > today;
            const shade = min ? Math.max(1, Math.ceil(3 * min / most)) : 0;
            return (
              <View key={day} accessible={!ahead} accessibilityLabel={ahead ? undefined : spoken(day, min)} style={{ flex: 1, height: Math.round(32 * Math.max(1, fontScale)), alignItems: 'center', justifyContent: 'center' }}>
                {!ahead && <View style={[StyleSheet.absoluteFill, { borderRadius: 4, backgroundColor: color.onPrimary, opacity: SHADES[shade] }]} />}
                <T v="caption" on={shade < 2} style={!min && s.faint}>{dateOf(day)}</T>
              </View>
            );
          })}
        </View>
      ))}
      <View aria-hidden importantForAccessibility="no-hide-descendants" style={s.key}>
        <T v="caption" on style={s.soft}>0h</T>
        {SHADES.map((o) => <View key={o} style={{ width: 12, height: 12, borderRadius: 3, backgroundColor: color.onPrimary, opacity: o }} />)}
        <T v="caption" on style={s.soft}>{+(most / 60).toFixed(2)}h</T>
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  card: { padding: space.l, paddingTop: space.s, gap: space.l, borderRadius: radius.card, backgroundColor: color.primary },
  // Pulled out so the arrows, not their tap areas, line up with the edges of the text.
  period: { flexDirection: 'row', alignItems: 'center', marginHorizontal: -space.m },
  total: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'baseline', justifyContent: 'space-between', columnGap: space.s },
  soft: { opacity: 0.75 },
  faint: { opacity: 0.6 },
  key: { flexDirection: 'row', alignItems: 'center', justifyContent: 'flex-end', gap: space.xs, paddingTop: space.s },
});
