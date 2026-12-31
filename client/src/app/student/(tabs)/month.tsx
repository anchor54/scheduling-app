import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { addMonths, count, money, monthOf, plainDay, shortDay } from '@/lib/format';
import { useMe } from '@/lib/session';
import { color, space } from '@/lib/theme';
import type { ClassView, Credit, Month } from '@/lib/types';
import { Button, Card, Load, Row, Screen, Section, T } from '@/ui';
import { MonthPicker } from '@/ui/dates';
import { classTitle } from '@/ui/shared';

const STATUS = { booked: 'Booked', attended: 'Attended', missed: 'Missed', cancelled: 'Cancelled', unmarked: 'Done' };
const KIND = { weekly: '', makeup: ', make-up', extra: ', extra class', demo: ', demo' };
const REASON = { missed: 'missed', student_cancelled: 'you cancelled', teacher_cancelled: 'teacher cancelled' };

export default function MonthScreen() {
  const me = useMe();
  const thisMonth = monthOf(me.today);
  const [month, setMonth] = useState(thisMonth);
  const q = useQuery({ queryKey: ['month', month], queryFn: () => api.get<Month>(`/month?month=${month}`), placeholderData: (old) => old });
  return (
    <Screen refresh title={me.name} detail="This month">
      <MonthPicker month={month} onPick={setMonth} max={addMonths(thisMonth, 2)} />
      <Load query={q}>{(m) => {
        const next = m.classes.find((c) => c.status === 'booked' && !c.started);
        const unpaid = m.invoices.filter((i) => !i.paidDay);
        return (
          <View style={{ gap: space.section }}>
            <View>
              {m.count.total > 0 && <T muted>{m.count.left} of {count(m.count.total, 'weekly class', 'weekly classes')} left</T>}
              {m.classes.length === 0 && <T muted>No classes this month.</T>}
              {m.classes.map((c: ClassView, i) => (
                <Row key={c.bookingId} title={classTitle(c)} detail={c.teacher.name + KIND[c.kind ?? 'weekly']} last={i === m.classes.length - 1}
                  value={c === next && month === thisMonth ? 'Next' : STATUS[c.status]} onPress={() => router.push(`/student/class/${c.bookingId}`)} />
              ))}
            </View>
            <Card style={{ paddingVertical: 0 }}>
              {m.credits.length > 0 && <Credits items={m.credits} />}
              <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 16 }}>
                <View style={{ flex: 1 }}>
                  <T v="strong">Extra class</T>
                  <T v="small" muted>{money(m.extraFee, me.school.currency)} each</T>
                </View>
                <Button look="secondary" title="Book" onPress={() => router.push('/student/pick?mode=extra')} />
              </View>
            </Card>
            {unpaid.length > 0 && (
              <Section rows label="To pay at the school">
                {unpaid.map((i, n) => <Row key={i.id} title={i.description} detail={`Due ${plainDay(i.dueDay)}`} value={money(i.amount, me.school.currency)} last={n === unpaid.length - 1} />)}
              </Section>
            )}
          </View>
        );
      }}</Load>
    </Screen>
  );
}

function Credits({ items }: { items: Credit[] }) {
  return (
    <View style={{ gap: 12, paddingVertical: 16, borderBottomWidth: 1, borderBottomColor: color.line }}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
        <T v="strong" style={{ flex: 1 }}>{count(items.length, 'make-up credit')}</T>
        <Button look="secondary" title="Book" onPress={() => router.push('/student/pick?mode=makeup')} />
      </View>
      <View style={{ gap: 4 }}>
        {items.map((c) => (
          <View key={c.id} style={{ flexDirection: 'row', justifyContent: 'space-between', gap: 12 }}>
            <T v="small" muted style={{ flexShrink: 1 }}>{shortDay(c.classDay)}, {REASON[c.reason]}</T>
            <T v="small">{c.useBy ? `Use by ${shortDay(c.useBy).slice(4)}` : 'No end date'}</T>
          </View>
        ))}
      </View>
    </View>
  );
}
