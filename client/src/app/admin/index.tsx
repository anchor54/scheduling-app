import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, ScrollView, View } from 'react-native';
import { api } from '@/lib/api';
import { addDays, brief, count, first, list, longDay, minutesNow, shortDay, time } from '@/lib/format';
import { useAction, useMe } from '@/lib/session';
import { color, radius, space } from '@/lib/theme';
import type { ClassView, FreeDay, SchoolDay, StudentRow, TeacherRow } from '@/lib/types';
import { Button, Chip, Chips, Field, FieldGroup, IconButton, Load, Problem, Row, Sheet, T } from '@/ui';
import { Page, useWide } from '@/ui/admin';
import { Calendar, halfHours, Times } from '@/ui/dates';
import { classTitle } from '@/ui/shared';

const KIND = { weekly: '', makeup: 'Make-up', extra: 'Extra', demo: 'Demo' };
const ROW = 88; // one hour
const HEAD = 48;
const COL = 116;

export default function Schedule() {
  const me = useMe();
  const wide = useWide();
  const [day, setDay] = useState(me.today);
  const [picked, setPicked] = useState<number | null>(null);
  const [adding, setAdding] = useState(false);
  const [calendar, setCalendar] = useState(false);
  const q = useQuery({ queryKey: ['school-day', day], queryFn: () => api.get<SchoolDay>(`/admin/day?day=${day}`), placeholderData: (old) => old });
  const all = q.data?.teachers.flatMap((t) => t.classes) ?? [];
  const chosen = all.find((c) => c.id === picked);
  const go = (d: string) => { setDay(d); setPicked(null); };
  const panel = chosen && <Panel key={chosen.id} c={chosen} onGone={(d) => (d ? go(d) : setPicked(null))} />;
  return (
    <View style={{ flex: 1, flexDirection: 'row' }}>
      <View style={{ flex: 1 }}>
        <Page title={me.name} detail={longDay(day)} actions={
          <View style={[{ flexDirection: 'row', alignItems: 'center', gap: space.xs }, !wide && { width: '100%', marginLeft: -space.m }]}>
            <IconButton name="prev" label="Previous day" onPress={() => go(addDays(day, -1))} />
            <IconButton name="calendar" label="Choose a day" onPress={() => setCalendar(true)} />
            <IconButton name="next" label="Next day" onPress={() => go(addDays(day, 1))} />
            {!wide && <View style={{ flex: 1 }} />}
            <Button title="Add class" onPress={() => setAdding(true)} style={!wide && { marginRight: -space.m }} />
          </View>
        }>
          <Load query={q}>{(d) => <Timetable d={d} picked={picked} onPick={setPicked} />}</Load>
        </Page>
      </View>
      {wide && panel && <ScrollView style={{ width: 320, flexGrow: 0, flexShrink: 0, backgroundColor: color.surface, borderLeftWidth: 1, borderLeftColor: color.line }} contentContainerStyle={{ padding: 24, gap: 8 }}>{panel}</ScrollView>}
      {!wide && chosen && <Sheet open onClose={() => setPicked(null)} title={classTitle(chosen)}>{panel}</Sheet>}
      <Sheet open={calendar} onClose={() => setCalendar(false)} title="Choose a day"><Calendar day={day} from="2000-01-01" onPick={(d) => { go(d); setCalendar(false); }} /></Sheet>
      {adding && <AddClass day={day < me.today ? me.today : day} onClose={() => setAdding(false)} onDone={(c) => { setAdding(false); setDay(c.day); setPicked(c.id); }} />}
    </View>
  );
}

function Timetable({ d, picked, onPick }: { d: SchoolDay; picked: number | null; onPick: (id: number) => void }) {
  const all = d.teachers.flatMap((t) => t.classes);
  if (!d.teachers.length) return <T muted>Nobody teaches on this day.</T>;
  if (!all.length) return <T muted>No classes booked. {list(d.teachers.map((t) => t.teacher.name))} {d.teachers.length > 1 ? 'are' : 'is'} working.</T>;
  const from = Math.floor(Math.min(...all.map((c) => c.start)) / 60);
  const to = Math.ceil(Math.max(...all.map((c) => c.start + c.length)) / 60);
  const hours = Array.from({ length: to - from }, (_, i) => from + i);
  return (
    // The hours stay in place while the teachers scroll sideways.
    <View style={{ flexDirection: 'row', borderRadius: radius.card, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, paddingBottom: space.s, overflow: 'hidden' }}>
      <View style={{ paddingTop: HEAD, paddingLeft: space.m, borderRightWidth: 1, borderRightColor: color.line }}>
        {hours.map((h) => <T key={h} v="small" muted style={{ width: 52, height: ROW, paddingTop: space.s }}>{brief(h * 60)}</T>)}
      </View>
      <ScrollView horizontal style={{ flex: 1 }} contentContainerStyle={{ flexGrow: 1 }}>
      <View style={{ flexGrow: 1, paddingHorizontal: space.s }}>
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.s, height: HEAD }}>
          {d.teachers.map((t) => <T key={t.teacher.id} v="smallStrong" lines={1} style={{ flex: 1, minWidth: COL, paddingHorizontal: space.s }}>{t.teacher.name}</T>)}
        </View>
        <View style={{ flexDirection: 'row', gap: space.s, height: hours.length * ROW }}>
          {hours.map((h, i) => <View key={h} style={{ position: 'absolute', top: i * ROW, left: 0, right: 0, borderTopWidth: 1, borderTopColor: color.line }} />)}
          {d.teachers.map((t) => (
            <View key={t.teacher.id} style={{ flex: 1, minWidth: COL }}>
              {t.classes.map((c) => {
                const on = c.id === picked;
                const height = (c.length / 60) * ROW - space.xs;
                const small = height < 60; // too short for two lines
                const one = c.attendees.length === 1 ? c.attendees[0] : null;
                return (
                  <Pressable key={c.id} accessibilityRole="button" accessibilityState={{ selected: on }} accessibilityLabel={`${classTitle(c)}, ${t.teacher.name}, ${list(c.attendees.map((a) => a.name))}`} onPress={() => onPick(c.id)}
                    style={{ position: 'absolute', left: 0, right: 0, top: ((c.start - from * 60) / 60) * ROW + space.xs / 2, height, borderRadius: radius.control, backgroundColor: on ? color.primary : color.tint, padding: space.s, justifyContent: small ? 'center' : 'flex-start', overflow: 'hidden' }}>
                    <T v="smallStrong" on={on} lines={1}>{one ? one.name : `Group of ${c.attendees.length}`}</T>
                    {!small && <T v="small" on={on} muted lines={1}>{[one ? KIND[one.kind] : '', c.room].filter(Boolean).join(', ')}</T>}
                  </Pressable>
                );
              })}
            </View>
          ))}
        </View>
      </View>
      </ScrollView>
    </View>
  );
}

const STATUS = { booked: '', attended: 'Attended', missed: 'Missed', cancelled: '', unmarked: '' };

function Panel({ c, onGone }: { c: ClassView; onGone: (day?: string) => void }) {
  const [open, setOpen] = useState<'edit' | 'cancel' | null>(null);
  const cancel = useAction(() => api.post(`/classes/${c.id}/cancel`), () => onGone());
  const edit = c.started ? undefined : () => setOpen('edit');
  const paid = c.attendees.filter((a) => a.kind !== 'demo').map((a) => first(a.name));
  return (
    <>
      <T v="heading">{c.attendees.length === 1 ? c.attendees[0].name : `Group of ${c.attendees.length}`}</T>
      <View>
        <Row title={classTitle(c)} detail="Date and time" onPress={edit} />
        <Row title={c.teacher.name} detail={`Teacher, ${c.instrument}`} onPress={edit} />
        <Row title={c.room || 'Not set'} detail="Room" onPress={edit} last />
      </View>
      <View style={{ paddingTop: 8 }}>
        <T v="smallStrong" muted>{count(c.attendees.length, 'attendee')}</T>
        {c.attendees.map((a, i) => <Row key={a.bookingId} title={a.name} detail={KIND[a.kind]} value={STATUS[a.status]} onPress={() => router.push(`/admin/students/${a.studentId}`)} last={i === c.attendees.length - 1} />)}
      </View>
      {!c.started && <Button look="secondary" title="Cancel class" onPress={() => setOpen('cancel')} style={{ marginTop: 16 }} />}
      {open === 'edit' && <EditClass c={c} onClose={() => setOpen(null)} onDone={(d) => { setOpen(null); if (d !== c.day) onGone(d); }} />}
      <Sheet open={open === 'cancel'} onClose={() => setOpen(null)} title={`Cancel ${classTitle(c)}?`} detail={paid.length ? `${list(paid)} will ${paid.length > 1 ? 'each ' : ''}get a make-up credit with no end date.` : 'The student will be told.'} footer={<>
          <Problem text={cancel.error} />
          <Button title="Keep class" onPress={() => setOpen(null)} />
          <Button look="secondary" title="Cancel class" busy={cancel.busy} onPress={() => cancel.run(undefined)} />
        </>} />
    </>
  );
}

function WhenAndWho({ day, setDay, start, setStart, teacher, setTeacher, only }: { day: string; setDay: (d: string) => void; start?: number; setStart: (m: number) => void; teacher?: number; setTeacher: (id: number) => void; only?: string }) {
  const me = useMe();
  // Admins may book outside a teacher's hours, so free times are only the starting point.
  const [any, setAny] = useState(start !== undefined);
  const free = useQuery({ queryKey: ['free', teacher], queryFn: () => api.get<FreeDay[]>(`/free?teacher=${teacher}`), enabled: !any && !!teacher, staleTime: 0 });
  const ts = useQuery({ queryKey: ['admin-teachers'], queryFn: () => api.get<TeacherRow[]>('/admin/teachers') });
  const shown = ts.data?.filter((t) => !only || t.id === teacher || t.instrument.split(',').some((x) => x.trim().toLowerCase() === only.toLowerCase()));
  const now = day === me.today ? minutesNow(me.school.timezone) : -1;
  const starts = (any ? halfHours(420, 1290) : free.data?.find((d) => d.day === day)?.starts ?? []).filter((m) => m > now);
  return (
    <>
      <FieldGroup label="Teacher"><Chips>{shown?.map((t) => <Chip key={t.id} label={t.name} on={t.id === teacher} onPress={() => setTeacher(t.id)} />)}</Chips></FieldGroup>
      <FieldGroup label="Day"><Calendar day={day} from={me.today} onPick={setDay} /></FieldGroup>
      <FieldGroup label="Start time">
        <View style={{ flexDirection: 'row', gap: space.s, paddingBottom: space.s }}>
          <Chip style={{ flex: 1 }} label="Free times" on={!any} onPress={() => setAny(false)} />
          <Chip style={{ flex: 1 }} label="Any time" on={any} onPress={() => setAny(true)} />
        </View>
        {!any && !teacher ? <T muted>Choose a teacher first.</T>
          : !any && free.isPending ? <T muted>Loading…</T>
          : !any && free.error ? <Problem text={free.error.message} />
          : starts.length ? <Times starts={starts} value={start} onPick={setStart} />
          : <T muted>{any ? 'No times left on this day.' : 'No free times on this day. Try another day, or “Any time”.'}</T>}
      </FieldGroup>
    </>
  );
}

function EditClass({ c, onClose, onDone }: { c: ClassView; onClose: () => void; onDone: (day: string) => void }) {
  const [day, setDay] = useState(c.day);
  const [start, setStart] = useState(c.start);
  const [teacherId, setTeacher] = useState(c.teacher.id);
  const [room, setRoom] = useState(c.room);
  const go = useAction(() => api.patch(`/classes/${c.id}`, { day, start, teacherId, room }), () => onDone(day));
  return (
    <Sheet open onClose={onClose} title="Edit class" detail={`${list(c.attendees.map((a) => first(a.name)))} will be told if the time or teacher changes.`}
      footer={<><Problem text={go.error} /><Button title={`Save, ${shortDay(day)}, ${time(start)}`} busy={go.busy} onPress={() => go.run(undefined)} /></>}>
      <WhenAndWho day={day} setDay={setDay} start={start} setStart={setStart} teacher={teacherId} setTeacher={setTeacher} only={c.instrument.split(',')[0].trim()} />
      <Field label="Room" value={room} onChangeText={setRoom} />
    </Sheet>
  );
}

function AddClass({ day: from, onClose, onDone }: { day: string; onClose: () => void; onDone: (c: ClassView) => void }) {
  const [find, setFind] = useState('');
  const [student, setStudent] = useState<StudentRow | null>(null);
  const [kind, setKind] = useState<'makeup' | 'extra' | 'demo'>('extra');
  const [day, setDay] = useState(from);
  const [start, setStart] = useState<number>();
  const [teacherId, setTeacher] = useState<number>();
  const all = useQuery({ queryKey: ['students'], queryFn: () => api.get<StudentRow[]>('/admin/students') });
  const pickDay = (d: string) => { setDay(d); setStart(undefined); };
  const pickTeacher = (id: number) => { setTeacher(id); setStart(undefined); };
  const go = useAction(() => api.post<ClassView>('/admin/classes', { studentId: student!.id, teacherId, day, start, kind }), onDone);
  const found = all.data?.filter((x) => x.name.toLowerCase().includes(find.trim().toLowerCase())) ?? [];
  const matches = found.slice(0, 6);
  if (!student) {
    return (
      <Sheet open onClose={onClose} title="Add a class" detail="Who is it for?">
        <Field label="Student" value={find} onChangeText={setFind} placeholder="Search by name" />
        <View>
          {all.data && !matches.length && <T muted>No student with that name.</T>}
          {matches.map((x, i) => <Row key={x.id} tight title={x.name} detail={`${x.instrument}, ${count(x.credits, 'make-up credit')}`} last={i === matches.length - 1}
            onPress={() => { setStudent(x); setTeacher(x.weekly?.teacher.id); setKind(x.credits ? 'makeup' : x.weekly ? 'extra' : 'demo'); }} />)}
          {found.length > matches.length && <T v="small" muted style={{ paddingTop: space.m }}>{found.length - matches.length} more. Type a name to find them.</T>}
        </View>
      </Sheet>
    );
  }
  return (
    <Sheet open onClose={onClose} title={`A class for ${student.name}`}
      footer={<><Problem text={go.error} /><Button title={start !== undefined ? `Add class, ${shortDay(day)}, ${time(start)}` : 'Pick a time'} disabled={start === undefined || !teacherId} busy={go.busy} onPress={() => go.run(undefined)} /></>}>
      <FieldGroup label="Kind of class">
        <Chips>
          {student.credits > 0 && <Chip label="Use a make-up credit" on={kind === 'makeup'} onPress={() => setKind('makeup')} />}
          <Chip label="Extra, paid" on={kind === 'extra'} onPress={() => setKind('extra')} />
          {!student.weekly && <Chip label="Demo" on={kind === 'demo'} onPress={() => setKind('demo')} />}
        </Chips>
      </FieldGroup>
      <WhenAndWho day={day} setDay={pickDay} start={start} setStart={setStart} teacher={teacherId} setTeacher={pickTeacher} only={student.instrument} />
    </Sheet>
  );
}
