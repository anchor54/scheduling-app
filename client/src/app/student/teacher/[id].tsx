import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { addDays, MONDAY_FIRST, money, shortDay, time, WEEKDAYS, weekdayOf, weekTime } from '@/lib/format';
import { useAction, useMe } from '@/lib/session';
import type { DayTimes, Home, TeacherCard, Weekly, WeekTime } from '@/lib/types';
import { Button, Chip, Load, Problem, Screen, Sheet, T } from '@/ui';
import { DayStrip, Times } from '@/ui/dates';

export default function Teacher() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const me = useMe();
  const [demo, setDemo] = useState(false);
  const [week, setWeek] = useState<WeekTime | null>(null);
  const [slot, setSlot] = useState<{ day: string; start?: number } | null>(null);
  const [booked, setBooked] = useState('');
  const all = useQuery({ queryKey: ['teachers'], queryFn: () => api.get<TeacherCard[]>('/teachers') });
  const home = useQuery({ queryKey: ['home'], queryFn: () => api.get<Home>('/home') });
  const times = useQuery({ queryKey: ['times', 'teacher', id], queryFn: () => api.get<DayTimes[]>(`/times?teacher=${id}`), enabled: demo });
  const teacherId = Number(id);
  const weekly = useAction((w: WeekTime) => api.put<Weekly>('/weekly', { teacherId, ...w }), (w) => {
    let day = w.from > me.today ? w.from : me.today;
    while (weekdayOf(day) !== w.weekday) day = addDays(day, 1);
    setBooked(`Your first class is ${shortDay(day)}, and it repeats every week.`);
  });
  const single = useAction((x: { day: string; start: number }) => api.post('/bookings/demo', { teacherId, ...x }), () => router.dismissTo('/student'));
  const t = all.data?.find((x) => x.id === teacherId);
  const had = home.data?.weekly;
  const canDemo = !!home.data?.canDemo && !had;

  const footer = demo
    ? <><Problem text={single.error} /><Button title={slot?.start !== undefined ? `Book demo, ${shortDay(slot.day)}, ${time(slot.start)}` : 'Pick a time'} disabled={slot?.start === undefined} busy={single.busy} onPress={() => single.run({ day: slot!.day, start: slot!.start! })} /></>
    : <><Problem text={weekly.error} />{week && had && <T v="small" muted>This replaces {weekTime(had)} with {had.teacher.name}.</T>}<Button title={week ? `Book ${weekTime(week)}` : 'Pick a time'} disabled={!week} busy={weekly.busy} onPress={() => weekly.run(week!)} /></>;

  // The fee is charged for every month with a weekly class, so say so before anyone books.
  const fee = !demo && me.school.monthlyFee > 0 ? `\n${money(me.school.monthlyFee, me.school.currency)} a month, paid at the school` : '';
  return (
    <Screen back title={t?.name} detail={t && `${t.instrument}, ${me.school.classMin === 60 ? 'one-hour' : `${me.school.classMin}-minute`} classes${fee}`} footer={t && footer}>
      <Load query={all}>{() => !t ? <T muted>This teacher has left the school.</T> : (
        <View style={{ gap: 24 }}>
          {canDemo && (
            <View style={{ flexDirection: 'row', gap: 8 }}>
              <Chip style={{ flex: 1 }} label="Weekly class" on={!demo} onPress={() => setDemo(false)} />
              <Chip style={{ flex: 1 }} label="Demo class" on={demo} onPress={() => setDemo(true)} />
            </View>
          )}
          {!demo && t.weeklyTimes.length === 0 && <T muted>{t.name} has no weekly times free right now.</T>}
          {!demo && MONDAY_FIRST.filter((d) => t.weeklyTimes.some((x) => x.weekday === d)).map((d) => (
            <View key={d} style={{ gap: 12 }}>
              <T v="strong">{WEEKDAYS[d]}s</T>
              <Times starts={t.weeklyTimes.filter((x) => x.weekday === d).map((x) => x.start)} value={week?.weekday === d ? week.start : undefined} onPick={(start) => setWeek({ weekday: d, start })} />
            </View>
          ))}
          {demo && <Load query={times}>{(ds) => {
            const day = slot?.day ?? ds.find((d) => d.teachers.length)?.day;
            if (!day) return <T muted>No free times in the next few weeks.</T>;
            return (
              <View style={{ gap: 20 }}>
                <DayStrip days={ds.map((d) => ({ day: d.day, free: d.teachers.length > 0 }))} day={day} onPick={(d) => setSlot({ day: d })} />
                <Times starts={ds.find((d) => d.day === day)?.teachers[0]?.starts ?? []} value={slot?.start} onPick={(start) => setSlot({ day, start })} />
              </View>
            );
          }}</Load>}
        </View>
      )}</Load>
      <Sheet open={!!booked} onClose={() => router.dismissTo('/student')} title="You're booked" detail={week && t ? `${weekTime(week)} with ${t.name}. ${booked}` : ''}
        footer={<Button title="Done" onPress={() => { setBooked(''); router.dismissTo('/student'); }} />} />
    </Screen>
  );
}
