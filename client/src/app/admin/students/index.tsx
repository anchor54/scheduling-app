import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, TextInput, View } from 'react-native';
import { api } from '@/lib/api';
import { count, monthName, monthOf, shortDay, time, WEEKDAYS } from '@/lib/format';
import { useMe } from '@/lib/session';
import { color } from '@/lib/theme';
import type { School, StudentRow } from '@/lib/types';
import { Button, Card, Load, Row, s, T } from '@/ui';
import { hover, InviteSheet, Page, tableRow, useWide } from '@/ui/admin';

const weekly = (x: StudentRow) => x.weekly ? `${x.weekly.teacher.name}, ${WEEKDAYS[x.weekly.weekday].slice(0, 3)} ${time(x.weekly.start)}` : x.next ? `Next class ${shortDay(x.next)}` : 'Not booked yet';
const left = (x: StudentRow) => [String(x.count.left), x.credits ? `${x.credits} make-up` : ''].filter(Boolean).join(' + ');
const leftLine = (x: StudentRow) => `${count(x.count.left, 'class', 'classes')} left${x.credits ? `, ${x.credits} make-up` : ''}`;
const attended = (x: StudentRow) => x.count.marked ? `${x.count.attended} of ${x.count.marked}` : 'None yet';
const payment = (x: StudentRow) => ({ paid: 'Paid', none: 'None yet', unpaid: `Due ${shortDay(x.dueDay || '2000-01-01').slice(4)}`, overdue: `Due since ${shortDay(x.dueDay || '2000-01-01').slice(4)}` })[x.payment];

export default function Students() {
  const me = useMe();
  const wide = useWide();
  const [find, setFind] = useState('');
  const [invite, setInvite] = useState(false);
  const q = useQuery({ queryKey: ['students'], queryFn: () => api.get<StudentRow[]>('/admin/students') });
  const school = useQuery({ queryKey: ['school'], queryFn: () => api.get<School>('/admin/school') });
  const search = (
        <TextInput accessibilityLabel="Search by name" placeholder="Search by name" placeholderTextColor={color.muted} value={find} onChangeText={setFind} style={[s.input, wide && { width: 280 }]} />
  );
  return (
    <Page title={me.name} detail="Students" actions={
      <>
        {wide && search}
        <Button title="Add student" onPress={() => setInvite(true)} />
      </>
    }>
      {!wide && search}
      <Load query={q}>{(all) => {
        const shown = all.filter((x) => x.name.toLowerCase().includes(find.trim().toLowerCase()));
        if (!shown.length) return <T muted>{all.length ? 'No student with that name.' : 'No students yet. Add one to get started.'}</T>;
        const open = (x: StudentRow) => router.push(`/admin/students/${x.id}`);
        if (!wide) return <View>{shown.map((x, i) => <Row key={x.id} title={x.name} detail={`${weekly(x)}\n${leftLine(x)}`} value={payment(x)} onPress={() => open(x)} last={i === shown.length - 1} />)}</View>;
        return (
          <Card style={{ paddingVertical: 0 }}>
            <View style={tableRow(false)}>
              {['Name', 'Weekly class', 'Classes left', `Attended in ${monthName(monthOf(me.today), me.today)}`, 'Payment'].map((h, i) => <T key={h} v="small" muted style={{ flex: FLEX[i] }}>{h}</T>)}
            </View>
            {shown.map((x, i) => (
              <Pressable key={x.id} accessibilityRole="link" accessibilityLabel={x.name} onPress={() => open(x)} style={({ pressed }) => [tableRow(i === shown.length - 1), hover, pressed && { opacity: 0.6 }]}>
                <T v="strong" style={{ flex: FLEX[0] }}>{x.name}</T>
                <T muted={!x.weekly} style={{ flex: FLEX[1] }}>{weekly(x)}</T>
                <T style={{ flex: FLEX[2] }}>{left(x)}</T>
                <T muted={!x.count.marked} style={{ flex: FLEX[3] }}>{attended(x)}</T>
                <T v={x.payment === 'overdue' ? 'strong' : 'body'} muted={x.payment === 'none'} style={{ flex: FLEX[4] }}>{payment(x)}</T>
              </Pressable>
            ))}
          </Card>
        );
      }}</Load>
      <InviteSheet role="student" code={school.data?.studentCode} open={invite} onClose={() => setInvite(false)} />
    </Page>
  );
}
const FLEX = [1.3, 1.8, 1, 1.2, 1.2];
