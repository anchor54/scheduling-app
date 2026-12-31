import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { count, list, WEEKDAYS } from '@/lib/format';
import { useMe } from '@/lib/session';
import type { TeacherCard } from '@/lib/types';
import { Chip, Chips, Load, Row, Screen, T } from '@/ui';

export default function Teachers() {
  const me = useMe();
  const [pick, setPick] = useState<string | null>(null);
  const q = useQuery({ queryKey: ['teachers'], queryFn: () => api.get<TeacherCard[]>('/teachers') });
  return (
    <Screen back title="Choose a teacher">
      <Load query={q}>{(all) => {
        const names = [...new Map(all.flatMap((t) => t.instrument.split(',')).map((x) => [x.trim().toLowerCase(), x.trim()])).values()].filter(Boolean).sort();
        const mine = names.find((x) => x.toLowerCase() === me.instrument.trim().toLowerCase());
        const on = pick ?? mine ?? names[0];
        const shown = all.filter((t) => t.instrument.split(',').some((x) => x.trim().toLowerCase() === on?.toLowerCase()));
        return (
          <View style={{ gap: 12 }}>
            {names.length > 1 && <Chips>{names.map((x) => <Chip key={x} label={x} on={x === on} onPress={() => setPick(x)} />)}</Chips>}
            <View>
              {shown.length === 0 && <T muted>No teachers have joined yet.</T>}
              {shown.map((t, i) => (
                <Row key={t.id} title={t.name + (t.current ? ' (your teacher)' : '')} last={i === shown.length - 1}
                  detail={t.weekdays.length ? list(t.weekdays.map((d) => WEEKDAYS[d].slice(0, 3))) : 'No hours yet'}
                  value={t.weeklyTimes.length ? count(t.weeklyTimes.length, 'weekly time') : 'Full'}
                  onPress={() => router.push(`/student/teacher/${t.id}`)} />
              ))}
            </View>
          </View>
        );
      }}</Load>
    </Screen>
  );
}
