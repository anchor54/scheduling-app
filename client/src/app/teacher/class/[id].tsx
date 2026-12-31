import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { count, first, list } from '@/lib/format';
import { useAction } from '@/lib/session';
import { color } from '@/lib/theme';
import type { ClassView } from '@/lib/types';
import { Button, Chip, goBack, Load, Problem, Screen, Sheet, T } from '@/ui';
import { classDetail, classTitle } from '@/ui/shared';

const KIND = { weekly: '', makeup: 'Make-up class', extra: 'Extra class', demo: 'Demo class' };

export default function Class() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const [ask, setAsk] = useState(false);
  const q = useQuery({ queryKey: ['class', id], queryFn: () => api.get<ClassView>(`/classes/${id}`) });
  const mark = useAction((m: { bookingId: number; present: boolean }) => api.put(`/classes/${id}/attendance`, [m]));
  const cancel = useAction(() => api.post(`/classes/${id}/cancel`), () => { setAsk(false); goBack(); });
  const c = q.data;
  const open = c && !c.started && c.status !== 'cancelled';
  const paid = c?.attendees.filter((a) => a.kind !== 'demo').map((a) => first(a.name)) ?? [];
  const move = () => { setAsk(false); router.push(`/teacher/move/${id}`); };
  return (
    <Screen back title={c && classTitle(c)} detail={c && classDetail(c)}
      footer={open && <><Button look="secondary" title="Reschedule" onPress={move} /><Button look="quiet" title="Cancel class" onPress={() => setAsk(true)} /></>}>
      <Load query={q}>{(c) => (
        <View>
          <T v="smallStrong" muted>{c.status === 'cancelled' ? 'This class was cancelled.' : count(c.attendees.length, 'attendee')}</T>
          <Problem text={mark.error} />
          {c.attendees.map((a, i) => (
            <View key={a.bookingId} style={{ flexDirection: 'row', alignItems: 'center', gap: 8, paddingVertical: 14, minHeight: 72, borderBottomWidth: i === c.attendees.length - 1 ? 0 : 1, borderBottomColor: color.line }}>
              <View style={{ flex: 1 }}>
                <T v="strong">{a.name}</T>
                {KIND[a.kind] ? <T v="small" muted>{KIND[a.kind]}</T> : null}
              </View>
              {c.started && (['Present', 'Absent'] as const).map((x) => {
                const present = x === 'Present';
                return <Chip key={x} label={x} name={`${a.name}: ${x}`} on={a.status === (present ? 'attended' : 'missed')} disabled={mark.busy} onPress={() => mark.run({ bookingId: a.bookingId, present })} />;
              })}
            </View>
          ))}
          {open && <T v="small" muted>You can mark attendance once the class starts.</T>}
        </View>
      )}</Load>
      {c && (
        <Sheet open={ask} onClose={() => setAsk(false)} title={`Cancel ${classTitle(c)}?`}
          detail={paid.length ? `${list(paid)} will ${paid.length > 1 ? 'each ' : ''}get a make-up credit to book another time.` : 'The student will be told.'}>
          <Problem text={cancel.error} />
          <View style={{ gap: 8 }}>
            <Button title="Reschedule instead" onPress={move} />
            <Button look="secondary" title="Cancel class" onPress={() => cancel.run(undefined)} busy={cancel.busy} />
            <Button look="quiet" title="Keep class" onPress={() => setAsk(false)} />
          </View>
        </Sheet>
      )}
    </Screen>
  );
}
