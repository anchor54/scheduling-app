import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable, StyleSheet, useWindowDimensions, View } from 'react-native';
import { api } from '@/lib/api';
import { count, duration, minutesNow, monthOf, shortDay, time } from '@/lib/format';
import { useMe } from '@/lib/session';
import { color, radius, space } from '@/lib/theme';
import type { ClassView, TeacherDay } from '@/lib/types';
import { Avatars, Button, Card, Icon, Load, Screen, Segments, Slides, T } from '@/ui';
import { Calendar, ScheduleStrip } from '@/ui/dates';
import { KIND, Notices } from '@/ui/shared';

const VIEWS = [['week', 'Week'], ['month', 'Month']] as const;

export default function Schedule() {
  const me = useMe();
  const [view, setView] = useState<'week' | 'month'>('week');
  const [picked, setPicked] = useState<string | null>(null);
  const day = picked ?? me.today;
  const [month, setMonth] = useState(monthOf(day));
  const pick = (d: string | null) => { setPicked(d); setMonth(monthOf(d ?? me.today)); };
  // Hours opens a day here. `at` makes asking for the same day twice count.
  const asked = useLocalSearchParams<{ day?: string; at?: string }>();
  useEffect(() => { if (asked.day) { setPicked(asked.day); setMonth(monthOf(asked.day)); } }, [asked.day, asked.at]);
  const q = useQuery({ queryKey: ['day', day], queryFn: () => api.get<TeacherDay>(`/day?day=${day}`), placeholderData: (old) => old });
  // The dots are a hint. Without them the calendar still works, so a failure isn't shown.
  const marks = useQuery({ queryKey: ['days', month], queryFn: () => api.get<string[]>(`/days?month=${month}`), enabled: view === 'month', retry: false });
  const now = useNow(me.school.timezone);
  const cs = q.data?.day === day ? q.data.classes : undefined;
  const phase = (c: ClassView): Phase => c.day < me.today || (c.day === me.today && now >= c.start + c.length) ? 'done' : c.day === me.today && now >= c.start ? 'now' : 'next';
  return (
    <Screen refresh title={me.name} detail={shortDay(day)} action={<Segments options={VIEWS} value={view} onPick={(v) => { setMonth(monthOf(day)); setView(v); }} />}>
      <View style={s.dates}>
        {view === 'week' ? <ScheduleStrip day={day} onPick={pick} />
          : <Calendar flat day={day} from="2000-01-01" month={month} onMonth={setMonth} marks={marks.data} onPick={pick} />}
      </View>
      <View style={s.summary}>
        <T v="strong">{!cs ? ' ' : cs.length ? count(cs.length, 'class', 'classes') : 'No classes'}</T>
        <T v="small" muted style={{ flex: 1 }}>{cs?.length ? duration(cs.reduce((n, c) => n + c.length, 0)) : ''}</T>
        {(day !== me.today || (view === 'month' && month !== monthOf(me.today))) && (
          <Pressable accessibilityRole="button" onPress={() => pick(null)} hitSlop={14} style={({ pressed }) => pressed && { opacity: 0.6 }}><T v="smallStrong" style={{ textDecorationLine: 'underline' }}>Today</T></Pressable>
        )}
      </View>
      <Load query={q}>{(d) => (
        <View style={{ gap: space.s }}>
          <Notices items={d.notices} />
          {d.day === me.today && d.classes.length > 0 ? <Today classes={d.classes} phase={phase} /> : <Classes of={d.classes} phase={phase} />}
          {!d.classes.length && d.day >= me.today && <Empty />}
        </View>
      )}</Load>
    </Screen>
  );
}

/** Minutes after midnight at the school, kept up to date while the screen is open. */
function useNow(timeZone: string) {
  const [now, setNow] = useState(() => minutesNow(timeZone));
  useEffect(() => {
    const t = setInterval(() => setNow(minutesNow(timeZone)), 15_000);
    return () => clearInterval(t);
  }, [timeZone]);
  return now;
}

type Phase = 'done' | 'now' | 'next';
type PhaseOf = (c: ClassView) => Phase;
const toMark = (c: ClassView) => c.attendees.some((a) => a.status === 'booked');

const Classes = ({ of, phase, none }: { of: ClassView[]; phase: PhaseOf; none?: string }) => (
  <View style={{ gap: space.s }}>
    {of.map((c) => <ClassCard key={c.id} c={c} phase={phase(c)} />)}
    {!of.length && none ? <T muted>{none}</T> : null}
  </View>
);

/** Only today can have both kinds. A class counts as upcoming until it ends. */
function Today({ classes, phase }: { classes: ClassView[]; phase: PhaseOf }) {
  const done = classes.filter((c) => phase(c) === 'done');
  return (
    <Slides tabs={[
      { title: 'Upcoming', page: <Classes of={classes.filter((c) => phase(c) !== 'done')} phase={phase} none="No more classes today." /> },
      { title: 'Completed', alert: done.some(toMark) ? 'attendance not marked' : undefined, page: <Classes of={done} phase={phase} none="No classes finished yet today." /> },
    ]} />
  );
}

/** A finished class is grey with a dashed edge, the one happening now is dark, and the rest are white. */
function ClassCard({ c, phase }: { c: ClassView; phase: Phase }) {
  const on = phase === 'now', done = phase === 'done';
  const { fontScale } = useWindowDimensions();
  const names = c.attendees.map((a) => a.name);
  const title = (c.instrument || 'Class') + (names.length === 1 ? KIND[c.attendees[0].kind] : ', group class');
  const who = names.length === 1 ? names[0] : count(names.length, 'student');
  const unmarked = phase !== 'next' && toMark(c);
  const [clock, half] = time(c.start).split(' ');
  const soft = on && { opacity: 0.75 }; // the quieter text, on dark
  const end = time(c.start + c.length);
  return (
    <Pressable accessibilityRole="button" onPress={() => router.push(`/teacher/class/${c.id}`)} style={({ pressed }) => [s.card, on && s.cardOn, done && s.cardDone, pressed && { opacity: 0.6 }]}
      accessibilityLabel={[`${time(c.start)} to ${end}`, on && 'happening now', done && 'finished', title, c.room, names.join(', '), unmarked && 'attendance not marked'].filter(Boolean).join(', ')}>
      <View style={{ width: Math.round(56 * Math.max(1, fontScale)) }}>
        <T v="strong" on={on} muted={done} lines={1} style={{ lineHeight: 20 }}>{clock}</T>
        <T v="caption" muted on={on} style={soft}>{half}</T>
        <View style={[s.line, soft]}>
          <View style={[s.dot, on && s.lineOn]} />
          <View style={[s.stem, on && s.lineOn]} />
          <View style={[s.tip, on && { borderColor: color.onPrimary }]} />
        </View>
        <T v="caption" muted on={on} lines={1} style={soft}>{end}</T>
      </View>
      <View style={{ flex: 1, justifyContent: 'center' }}>
        <View style={s.title}>
          <T v="strong" on={on} muted={done} style={{ flex: 1 }}>{title}</T>
          {unmarked ? <Icon name="warning" size={24} tint={on ? color.onPrimary : color.ink} /> : done && <Icon name="check" tint={color.muted} />}
        </View>
        <T v="small" muted on={on} style={soft}>{[`${c.length} min`, c.room].filter(Boolean).join(', ')}</T>
        <View style={s.who}>
          <Avatars names={names} on={on} ring={done ? color.page : undefined} />
          <T v="small" muted on={on} style={[{ flex: 1 }, soft]}>{who}</T>
        </View>
      </View>
      <View style={{ justifyContent: 'center' }}><Icon name="next" size={18} tint={on ? color.onPrimary : color.muted} /></View>
    </Pressable>
  );
}

/** A day with nothing booked yet, and how to get bookings. */
const Empty = () => (
  <Card tint style={{ alignItems: 'center', gap: space.m, padding: space.xl }}>
    <Icon name="calendar" size={28} tint={color.muted} />
    <T v="small" muted center>Students can book the free times in your availability.</T>
    <Button title="Open availability" onPress={() => router.navigate('/teacher/availability')} style={{ marginTop: space.xs }} />
  </Card>
);

const s = StyleSheet.create({
  // The line under the dates runs to both edges of the column.
  dates: { marginHorizontal: -space.card, paddingHorizontal: space.card, paddingBottom: space.l, borderBottomWidth: 1, borderBottomColor: color.line },
  summary: { flexDirection: 'row', alignItems: 'baseline', gap: space.s, paddingTop: space.xl, paddingBottom: space.m },
  card: { flexDirection: 'row', gap: space.m, padding: space.l, borderRadius: radius.card, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface },
  cardOn: { backgroundColor: color.primary, borderColor: color.primary },
  cardDone: { backgroundColor: color.page, borderStyle: 'dashed', borderColor: color.muted },
  title: { flexDirection: 'row', gap: space.s },
  lineOn: { backgroundColor: color.onPrimary },
  // From the start time down to the end time.
  line: { flex: 1, width: 7, minHeight: 24, marginVertical: space.xs, marginLeft: space.xs, alignItems: 'center' },
  dot: { width: 6, height: 6, borderRadius: 3, backgroundColor: color.muted },
  stem: { flex: 1, width: 1, backgroundColor: color.muted },
  tip: { width: 6, height: 6, marginTop: -6, borderRightWidth: 1, borderBottomWidth: 1, borderColor: color.muted, transform: [{ rotate: '45deg' }] },
  who: { flexDirection: 'row', alignItems: 'center', gap: space.s, paddingTop: space.xl },
});
