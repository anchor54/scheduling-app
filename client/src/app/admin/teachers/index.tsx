import { useQuery } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, ScrollView, View } from 'react-native';
import { api } from '@/lib/api';
import { count, duration, hoursSummary, monthOf } from '@/lib/format';
import { useMe } from '@/lib/session';
import { color, radius, space } from '@/lib/theme';
import type { ClassView, School, TeacherDetail, TeacherRow } from '@/lib/types';
import { Button, Card, Load, Row, T, useRefresh } from '@/ui';
import { EditPerson, InviteSheet, Page, useWide } from '@/ui/admin';
import { MonthPicker } from '@/ui/dates';
import { classTitle, classWho } from '@/ui/shared';

export default function Teachers() {
  const me = useMe();
  const { id } = useLocalSearchParams<{ id?: string }>();
  const wide = useWide();
  const [invite, setInvite] = useState(false);
  const refresher = useRefresh();
  const q = useQuery({ queryKey: ['admin-teachers'], queryFn: () => api.get<TeacherRow[]>('/admin/teachers') });
  const school = useQuery({ queryKey: ['school'], queryFn: () => api.get<School>('/admin/school') });
  const on = Number(id) || (wide ? q.data?.[0]?.id : undefined);
  const people = (
    <View style={{ gap: 16 }}>
      {/* The list is narrow beside a teacher's details, so there the button goes below the title. */}
      <View style={{ flexDirection: wide ? 'column' : 'row', alignItems: wide ? 'stretch' : 'center', gap: wide ? space.l : space.s }}>
        <View style={{ flexGrow: 1, flexShrink: 1, gap: space.xs }}>
          <T v="title">{me.name}</T>
          <T muted>Teachers</T>
        </View>
        <Button title="Add teacher" onPress={() => setInvite(true)} />
      </View>
      <Load query={q}>{(ts) => (
        // Pulled out so the names, not the selected background, line up with the heading.
        <View style={{ gap: space.xs, marginHorizontal: -space.l }}>
          {ts.length === 0 && <T muted style={{ paddingHorizontal: space.l }}>No teachers yet. Add one to get started.</T>}
          {ts.map((t) => (
            <Pressable key={t.id} accessibilityRole="button" accessibilityState={{ selected: t.id === on }} onPress={() => (wide ? router.setParams({ id: String(t.id) }) : router.push(`/admin/teachers?id=${t.id}`))}
              style={{ paddingHorizontal: 16, paddingVertical: 12, borderRadius: radius.control, backgroundColor: t.id === on ? color.tint : undefined }}>
              <T v="strong">{t.name}</T>
              <T v="small" muted>{t.instrument}, {count(t.students, 'student')}</T>
            </Pressable>
          ))}
        </View>
      )}</Load>
      <InviteSheet role="teacher" code={school.data?.teacherCode} open={invite} onClose={() => setInvite(false)} />
    </View>
  );
  if (!wide) return on ? <Detail key={on} id={on} back /> : <ScrollView refreshControl={refresher} contentContainerStyle={{ padding: space.card, paddingTop: space.xl }}>{people}</ScrollView>;
  return (
    <View style={{ flex: 1, flexDirection: 'row' }}>
      <ScrollView style={{ width: 300, flexGrow: 0, flexShrink: 0, borderRightWidth: 1, borderRightColor: color.line }} contentContainerStyle={{ padding: 20, paddingTop: 24 }}>{people}</ScrollView>
      <View style={{ flex: 1 }}>{on ? <Detail key={on} id={on} /> : null}</View>
    </View>
  );
}

const came = (c: ClassView) => c.attendees.some((a) => a.status === 'booked') ? 'Not marked' : `${c.attendees.filter((a) => a.status === 'attended').length} of ${c.attendees.length} attended`;

function Detail({ id, back }: { id: number; back?: boolean }) {
  const me = useMe();
  const now = monthOf(me.today);
  const [month, setMonth] = useState(now);
  const [edit, setEdit] = useState(false);
  const q = useQuery({ queryKey: ['teacher', id, month], queryFn: () => api.get<TeacherDetail>(`/admin/teachers/${id}?month=${month}`), placeholderData: (old) => old });
  return (
    <Page title={q.data?.name ?? ' '} back={back ? () => router.replace('/admin/teachers') : undefined} actions={q.data && <Button look="secondary" title="Edit details" onPress={() => setEdit(true)} />}>
      <Load query={q}>{(t) => (
        <View style={{ gap: 24 }}>
          <View>
            <Row title={[t.phone, t.email].filter(Boolean).join(', ')} detail="Contact" />
            <Row title={hoursSummary(t.availability.hours).join('\n') || 'No hours yet'} detail={`Availability, every ${t.availability.repeatWeeks === 2 ? 'two weeks' : 'week'}`} />
            <Row title={[t.room || 'No room set', `up to ${count(t.capacity, 'student')} in a class`].join(', ')} detail="Room" last />
          </View>
          <Card style={{ paddingBottom: 0 }}>
            <MonthPicker month={month} onPick={setMonth} max={now} />
            <T muted>{t.hours.classes ? `${count(t.hours.classes, 'class', 'classes')} taken, ${duration(t.hours.minutes)}` : 'No classes taken'}</T>
            {t.taken.map((c, i) => <Row key={c.id} title={classTitle(c)} detail={classWho(c)} value={came(c)} last={i === t.taken.length - 1} />)}
            {!t.taken.length && <View style={{ height: 20 }} />}
          </Card>
        </View>
      )}</Load>
      {edit && q.data && <EditPerson role="teacher" person={q.data} onClose={() => setEdit(false)} />}
    </Page>
  );
}
