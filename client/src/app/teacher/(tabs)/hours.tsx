import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { count, dateOf, duration, monthOf, shortDay } from '@/lib/format';
import { useMe } from '@/lib/session';
import type { Hours } from '@/lib/types';
import { Load, Row, Screen, T } from '@/ui';
import { MonthPicker } from '@/ui/dates';

export default function HoursScreen() {
  const me = useMe();
  const now = monthOf(me.today);
  const [month, setMonth] = useState(now);
  const q = useQuery({ queryKey: ['hours', month], queryFn: () => api.get<Hours>(`/hours?month=${month}`), placeholderData: (old) => old });
  return (
    <Screen>
      <MonthPicker month={month} onPick={setMonth} max={now} />
      <Load query={q}>{(h) => (
        <View style={{ gap: 24 }}>
          <View>
            <T v="title" style={{ fontSize: 48, lineHeight: 56 }}>{duration(h.minutes)}</T>
            <T muted>{month === now ? 'Taught so far this month' : `Taught in ${count(h.classes, 'class', 'classes')}`}</T>
          </View>
          <View>
            {h.weeks.map((w, i) => (
              <Row key={w.from} title={w.from === w.to ? shortDay(w.from).slice(4) : `${dateOf(w.from)} to ${shortDay(w.to).slice(4)}`} detail={w.current ? 'This week so far' : count(w.classes, 'class', 'classes')} value={duration(w.minutes)} last={i === h.weeks.length - 1} />
            ))}
          </View>
        </View>
      )}</Load>
    </Screen>
  );
}
