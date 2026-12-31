import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { first, list, longDay, shortDay, time } from '@/lib/format';
import { useAction } from '@/lib/session';
import { space } from '@/lib/theme';
import type { ClassView, FreeDay } from '@/lib/types';
import { Button, Load, Problem, Screen, T } from '@/ui';
import { classTitle } from '@/ui/shared';
import { Times } from '@/ui/dates';

export default function Move() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const [slot, setSlot] = useState<{ day: string; start: number } | null>(null);
  const c = useQuery({ queryKey: ['class', id], queryFn: () => api.get<ClassView>(`/classes/${id}`) }).data;
  const free = useQuery({ queryKey: ['free'], queryFn: () => api.get<FreeDay[]>('/free'), staleTime: 0 });
  const go = useAction(() => api.patch(`/classes/${id}`, slot), () => router.dismissTo('/teacher'));
  const names = c?.attendees.map((a) => first(a.name)) ?? [];
  return (
    <Screen back title="Pick a new time" detail={c ? `Moving ${classTitle(c)}` : ' '} footer={
      <>
        <Problem text={go.error} />
        {names.length > 0 && <T v="small" muted>{list(names)} will be told. Anyone who can&apos;t make it can pick another time.</T>}
        <Button title={slot ? `Move to ${shortDay(slot.day)}, ${time(slot.start)}` : 'Pick a time'} disabled={!slot} busy={go.busy} onPress={() => go.run(undefined)} />
      </>
    }>
      <Load query={free}>{(days) => (
        <View style={{ gap: space.section }}>
          {days.length === 0 && <T muted>You have no free times in the next few weeks. You can add hours in Availability.</T>}
          {days.map((d) => (
            <View key={d.day} style={{ gap: 12 }}>
              <T v="strong">{longDay(d.day)}</T>
              <Times starts={d.starts} value={slot?.day === d.day ? slot.start : undefined} onPick={(start) => setSlot({ day: d.day, start })} />
            </View>
          ))}
        </View>
      )}</Load>
    </Screen>
  );
}
