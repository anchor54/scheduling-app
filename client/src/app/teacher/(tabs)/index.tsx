import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { count, longDay, time } from '@/lib/format';
import { useMe } from '@/lib/session';
import type { ClassView, TeacherDay } from '@/lib/types';
import { Load, Row, Screen } from '@/ui';
import { WeekStrip } from '@/ui/dates';
import { Notices } from '@/ui/shared';

const KIND = { weekly: '', makeup: ', make-up class', extra: ', extra class', demo: ', demo class' };
const who = (c: ClassView) => c.attendees.length === 1 ? c.attendees[0].name + KIND[c.attendees[0].kind] : `Group of ${c.attendees.length}`;

export default function Schedule() {
  const me = useMe();
  const [picked, setDay] = useState<string | null>(null);
  const day = picked ?? me.today;
  const q = useQuery({ queryKey: ['day', day], queryFn: () => api.get<TeacherDay>(`/day?day=${day}`), placeholderData: (old) => old });
  const cs = q.data?.day === day ? q.data.classes : undefined;
  const end = cs?.length ? cs[cs.length - 1].start + cs[cs.length - 1].length : 0;
  return (
    <Screen title={longDay(day)} detail={!cs ? ' ' : cs.length ? `${count(cs.length, 'class', 'classes')}, ${time(cs[0].start)} to ${time(end)}` : 'No classes'}>
      <WeekStrip day={day} onPick={setDay} />
      <View style={{ paddingTop: 8 }}>
        <Load query={q}>{(d) => (
          <>
            <Notices items={d.notices} />
            {d.classes.map((c, i) => (
              <Row key={c.id} title={time(c.start)} detail={who(c)} value={c.started && c.attendees.some((a) => a.status === 'booked') ? 'Mark attendance' : c.room} last={i === d.classes.length - 1}
                onPress={() => router.push(`/teacher/class/${c.id}`)} />
            ))}
          </>
        )}</Load>
      </View>
    </Screen>
  );
}
