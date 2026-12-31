import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { useAction, useMe } from '@/lib/session';
import type { ClassView } from '@/lib/types';
import { Button, goBack, Load, Problem, Row, Screen, Sheet, T } from '@/ui';
import { classDetail, classTitle } from '@/ui/shared';

const AFTER = {
  weekly: 'You will get a make-up credit. It lasts one month from the day of this class.',
  extra: 'You will get a make-up credit. It lasts one month from the day of this class.',
  makeup: 'You will get the credit you used back, with the same end date.',
  demo: 'You can book another demo any time.',
};
const STATUS = { attended: 'You were at this class.', missed: 'You missed this class.', cancelled: 'This class was cancelled.', unmarked: 'This class has finished.', booked: '' };

export default function Class() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const me = useMe();
  const [ask, setAsk] = useState(false);
  const q = useQuery({ queryKey: ['booking', id], queryFn: () => api.get<ClassView>(`/bookings/${id}`) });
  const cancel = useAction(() => api.post(`/bookings/${id}/cancel`), () => { setAsk(false); goBack(); });
  const c = q.data;
  const move = () => { setAsk(false); router.push(`/student/pick?mode=move&booking=${id}`); };
  const open = c?.status === 'booked' && !c.started;
  return (
    <Screen back title={c && classTitle(c)} detail={c && classDetail(c)}
      footer={open && <><Button title="Reschedule" onPress={move} /><Button look="quiet" title="Cancel class" onPress={() => setAsk(true)} /></>}>
      <Load query={q}>{(c) => (
        <View style={{ gap: 24 }}>
          {STATUS[c.status] ? <T muted>{STATUS[c.status]}</T> : null}
          <View><T v="smallStrong" muted>Teacher</T><Row title={c.teacher.name} last /></View>
          {c.attendees.length > 0 && (
            <View>
              <T v="smallStrong" muted>Attendees</T>
              {c.attendees.map((a, i) => <Row key={i} title={a.studentId === me.id ? `${a.name} (you)` : a.name} last={i === c.attendees.length - 1} />)}
            </View>
          )}
        </View>
      )}</Load>
      {c && (
        <Sheet open={ask} onClose={() => setAsk(false)} title={`Cancel ${classTitle(c)}?`} detail={AFTER[c.kind ?? 'weekly']}>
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
