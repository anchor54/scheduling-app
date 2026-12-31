import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { list, money, monthName, monthOf, shortDay, weekTime } from '@/lib/format';
import { useAction, useMe } from '@/lib/session';
import type { StudentDetail } from '@/lib/types';
import { Button, Card, Load, Problem, Row, T } from '@/ui';
import { EditPerson, Page, useWide } from '@/ui/admin';
import { classTitle } from '@/ui/shared';

const STATUS = { booked: 'Not marked', attended: 'Attended', missed: 'Missed', cancelled: 'Cancelled', unmarked: 'Not marked' };

export default function Student() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const me = useMe();
  const wide = useWide();
  const [edit, setEdit] = useState(false);
  const [more, setMore] = useState(false);
  const q = useQuery({ queryKey: ['student', id], queryFn: () => api.get<StudentDetail>(`/admin/students/${id}`) });
  const pay = useAction((x: { id: number; paid: boolean }) => api.put(`/admin/invoices/${x.id}`, { paid: x.paid }));
  const col = wide ? { flex: 1, gap: 24 } : { gap: 24 };
  return (
    <Page title={q.data?.name ?? 'Student'} back={() => (router.canGoBack() ? router.back() : router.replace('/admin/students'))} actions={q.data && <Button look="secondary" title="Edit details" onPress={() => setEdit(true)} />}>
      <Load query={q}>{(x) => {
        const month = monthOf(me.today);
        const weekly = x.upcoming.filter((c) => c.kind === 'weekly' && monthOf(c.day) === month);
        const past = more ? x.past : x.past.slice(0, 4);
        return (
          <View style={{ flexDirection: wide ? 'row' : 'column', gap: 24, alignItems: wide ? 'flex-start' : 'stretch' }}>
            <View style={col}>
              <Card style={{ paddingBottom: 0 }}>
                <T v="heading">Classes left in {monthName(month, me.today)}</T>
                <Row title="Weekly classes" detail={weekly.length ? list(weekly.map((c) => shortDay(c.day).slice(4))) : undefined} value={String(x.count.left)} />
                <Row title="Make-up credits" value={String(x.creditList.length)}
                  detail={x.creditList.map((c) => `For ${shortDay(c.classDay).slice(4)}, ${c.useBy ? `use by ${shortDay(c.useBy).slice(4)}` : 'no end date'}`).join('\n') || undefined} />
                <Row title="Extra classes" detail={`Paid, ${money(x.extraFee, me.school.currency)} each`} value={String(x.extras)} last />
              </Card>
              <Card style={{ paddingBottom: 0 }}>
                <T v="heading">Details</T>
                <Row title={x.weekly ? weekTime(x.weekly) : 'No weekly class'} detail={x.weekly ? `${x.weekly.instrument} with ${x.weekly.teacher.name}` : x.instrument} />
                <Row title={x.phone || 'Not given'} detail="Phone" />
                <Row title={x.email} detail="Email" last />
              </Card>
            </View>
            <View style={col}>
              <Card style={{ paddingBottom: 0 }}>
                <T v="heading">Attendance</T>
                {x.past.length === 0 && <T muted style={{ paddingVertical: 16 }}>No classes yet.</T>}
                {past.map((c, i) => <Row key={c.bookingId} title={classTitle(c)} detail={c.teacher.name} value={STATUS[c.status]} last={i === past.length - 1 && past.length === x.past.length} />)}
                {past.length < x.past.length && <Button look="quiet" title="Show all" onPress={() => setMore(true)} />}
              </Card>
              <Card style={{ paddingBottom: 0 }}>
                <T v="heading">Payments</T>
                <Problem text={pay.error} />
                {x.invoices.length === 0 && <T muted style={{ paddingVertical: 16 }}>Nothing to pay yet.</T>}
                {x.invoices.map((i, n) => (
                  <Row key={i.id} title={i.description} last={n === x.invoices.length - 1}
                    detail={`${money(i.amount, me.school.currency)}, ${i.paidDay ? `paid ${shortDay(i.paidDay).slice(4)}` : `due ${shortDay(i.dueDay).slice(4)}`}`}>
                    <Button look={i.paidDay ? 'quiet' : 'secondary'} title={i.paidDay ? 'Undo' : 'Mark as paid'} disabled={pay.busy} onPress={() => pay.run({ id: i.id, paid: !i.paidDay })} />
                  </Row>
                ))}
              </Card>
            </View>
          </View>
        );
      }}</Load>
      {edit && q.data && <EditPerson role="student" person={q.data} onClose={() => setEdit(false)} />}
    </Page>
  );
}
