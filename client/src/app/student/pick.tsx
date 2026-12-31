import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { creditLine, money, shortDay, time } from '@/lib/format';
import { useAction, useMe } from '@/lib/session';
import { space } from '@/lib/theme';
import type { ClassView, DayTimes, Home } from '@/lib/types';
import { Button, Load, Problem, Screen, T } from '@/ui';
import { DayStrip, Times } from '@/ui/dates';
import { classTitle } from '@/ui/shared';

/** One screen for moving a class, using a credit and buying an extra class. */
export default function Pick() {
  const { mode, booking } = useLocalSearchParams<{ mode: 'move' | 'makeup' | 'extra'; booking?: string }>();
  const me = useMe();
  const [day, setDay] = useState('');
  const [slot, setSlot] = useState<{ teacherId: number; start: number } | null>(null);
  const times = useQuery({ queryKey: ['times', mode, booking], queryFn: () => api.get<DayTimes[]>(`/times${booking ? `?booking=${booking}` : ''}`), staleTime: 0 });
  const from = useQuery({ queryKey: ['booking', booking], queryFn: () => api.get<ClassView>(`/bookings/${booking}`), enabled: mode === 'move' });
  const home = useQuery({ queryKey: ['home'], queryFn: () => api.get<Home>('/home'), enabled: mode === 'makeup' });
  const go = useAction((b: { teacherId: number; day: string; start: number }) => api.post(mode === 'move' ? `/bookings/${booking}/move` : `/bookings/${mode}`, b), () => router.dismissTo('/student'));

  // A make-up can only be on a day when one of the credits still counts.
  const credits = home.data?.credits ?? [];
  const last = mode !== 'makeup' || credits.some((c) => !c.useBy) ? '' : credits[credits.length - 1]?.useBy ?? '';
  const days = times.data?.filter((d) => !last || d.day <= last);
  const shown = day || days?.find((d) => d.teachers.length)?.day || '';

  const title = { move: 'Pick a new time', makeup: 'Book your make-up', extra: 'Book an extra class' }[mode];
  const detail = {
    move: from.data ? `Moving ${classTitle(from.data)}` : ' ',
    makeup: credits.length ? creditLine(credits) : ' ',
    extra: `${money(me.school.extraFee, me.school.currency)}, paid at the school`,
  }[mode];
  const verb = mode === 'move' ? 'Move to' : 'Book';
  return (
    <Screen back title={title} detail={detail}
      footer={<><Problem text={go.error} /><Button title={slot ? `${verb} ${shortDay(shown)}, ${time(slot.start)}` : 'Pick a time'} disabled={!slot} busy={go.busy} onPress={() => go.run({ ...slot!, day: shown })} /></>}>
      <Load query={times}>{() => !shown ? <T muted>There are no open times in the next few weeks. Please ask the school.</T> : (
        <View style={{ gap: space.xl }}>
          <DayStrip days={days!.map((d) => ({ day: d.day, free: d.teachers.length > 0 }))} day={shown} onPick={(d) => { setDay(d); setSlot(null); go.reset(); }} />
          {days!.find((d) => d.day === shown)?.teachers.map((t) => (
            <View key={t.teacher.id} style={{ gap: 12 }}>
              <View>
                <T v="strong">{t.teacher.name}</T>
                <T v="small" muted>{t.own ? 'Your teacher' : 'Substitute for this class only'}</T>
              </View>
              <Times starts={t.starts} value={slot?.teacherId === t.teacher.id ? slot.start : undefined} onPick={(start) => { setSlot({ teacherId: t.teacher.id, start }); go.reset(); }} />
            </View>
          ))}
        </View>
      )}</Load>
    </Screen>
  );
}
