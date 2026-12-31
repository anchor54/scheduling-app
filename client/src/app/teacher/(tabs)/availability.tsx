import { useQuery, type UseQueryResult } from '@tanstack/react-query';
import { router, useFocusEffect } from 'expo-router';
import { useCallback, useEffect, useState } from 'react';
import { Pressable, View } from 'react-native';
import { api } from '@/lib/api';
import { setPending, takeSaved, type Draft } from '@/lib/draft';
import { count, MONDAY_FIRST, plainDay, shortDay, span, time, WEEKDAYS } from '@/lib/format';
import { useAction, useMe } from '@/lib/session';
import { color, control, radius, space } from '@/lib/theme';
import type { Availability, Range, SavedHours } from '@/lib/types';
import { Button, Chip, IconButton, Load, Option, Problem, Row, Screen, Section, Sheet, T } from '@/ui';
import { Calendar, halfHours, Times } from '@/ui/dates';

const repeats = (d: Draft) => `Every ${d.repeatWeeks === 2 ? 'two weeks' : 'week'}${d.until ? ` until ${shortDay(d.until).slice(4)}` : ''}`;
const same = (a: Draft, b: Draft) => JSON.stringify([sorted(a.hours), a.repeatWeeks, a.until]) === JSON.stringify([sorted(b.hours), b.repeatWeeks, b.until]);
const sorted = (h: Range[]) => [...h].sort((a, b) => a.weekday - b.weekday || a.start - b.start).map((x) => [x.weekday, x.start, x.end]);

export default function AvailabilityScreen() {
  const q = useQuery({ queryKey: ['availability'], queryFn: () => api.get<Availability>('/availability') });
  return q.data ? <Editor saved={q.data} /> : <Waiting query={q} />;
}
function Waiting({ query }: { query: UseQueryResult<Availability> }) {
  return <Screen title={useMe().name} detail="Availability"><Load query={query}>{() => null}</Load></Screen>;
}

function Editor({ saved }: { saved: Availability }) {
  const me = useMe();
  const length = me.school.classMin;
  const [edit, setEdit] = useState<Draft | null>(null);
  const [openDay, setOpenDay] = useState<number | null>(null);
  const [picking, setPicking] = useState<{ range: Range; edge: 'start' | 'end' } | null>(null);
  const [sheet, setSheet] = useState<'repeats' | 'off' | null>(null);
  const [message, setMessage] = useState('');
  const d: Draft = edit ?? saved;
  const dirty = !!edit && !same(edit, saved);

  const change = (x: Partial<Draft>) => { setMessage(''); save.reset(); setEdit({ hours: d.hours, repeatWeeks: d.repeatWeeks, until: d.until, ...x }); };
  const save = useAction(() => api.put<SavedHours>('/availability', edit), (r) => {
    if (r.saved) { setEdit(null); setOpenDay(null); setMessage('Your hours are saved.'); return; }
    setPending({ draft: edit!, affected: r.affected });
    router.push('/teacher/booked');
  });
  // Back from deciding about booked classes: show what happened.
  useFocusEffect(useCallback(() => {
    const m = takeSaved();
    if (m) { setEdit(null); setOpenDay(null); setMessage(m); }
  }, []));
  useEffect(() => { if (!message) return; const t = setTimeout(() => setMessage(''), 8000); return () => clearTimeout(t); }, [message]);

  const toggle = (weekday: number) => {
    if (d.hours.some((h) => h.weekday === weekday)) { change({ hours: d.hours.filter((h) => h.weekday !== weekday) }); setOpenDay(null); return; }
    const like = d.hours[d.hours.length - 1];
    change({ hours: [...d.hours, { weekday, start: like?.start ?? 900, end: like?.end ?? 1200 }] });
    setOpenDay(weekday);
  };
  const replace = (from: Range, to: Range | null) => change({ hours: d.hours.flatMap((h) => (h === from ? (to ? [to] : []) : [h])) });
  const more = (weekday: number) => {
    const end = Math.max(...d.hours.filter((h) => h.weekday === weekday).map((h) => h.end));
    const start = Math.min(end + 60, 1440 - length);
    change({ hours: [...d.hours, { weekday, start, end: Math.min(start + Math.max(120, length), 1440) }] });
  };

  return (
    <Screen refresh title={me.name} detail="Availability" footer={dirty ? <><Problem text={save.error} /><Button title="Save" busy={save.busy} onPress={() => save.run(undefined)} /><Button look="quiet" title="Discard changes" disabled={save.busy} onPress={() => { save.reset(); setEdit(null); setOpenDay(null); }} /></>
      : message ? <View accessibilityLiveRegion="polite" style={{ backgroundColor: color.primary, borderRadius: radius.control, padding: space.l }}><T v="small" on>{message}</T></View> : undefined}>
      <View style={{ gap: space.xl }}>
        {!d.hours.length && <T>No hours yet. Tap the days you teach.</T>}
        <View style={{ flexDirection: 'row', gap: 4 }}>
          {MONDAY_FIRST.map((w) => <Chip key={w} label={WEEKDAYS[w][0]} name={WEEKDAYS[w]} on={d.hours.some((h) => h.weekday === w)} onPress={() => toggle(w)} style={{ flex: 1, paddingHorizontal: 0 }} />)}
        </View>
        <View style={{ gap: 8 }}>
          {MONDAY_FIRST.map((w) => {
            const hs = d.hours.filter((h) => h.weekday === w).sort((a, b) => a.start - b.start);
            if (!hs.length) return null;
            const open = openDay === w;
            return (
              <View key={w} style={{ borderRadius: radius.card, borderWidth: 1, paddingHorizontal: 16, borderColor: open ? color.primary : color.line, backgroundColor: open ? color.tint : color.surface }}>
                <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setOpenDay(open ? null : w)} style={{ minHeight: 56, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingVertical: 12 }}>
                  <T v="strong">{WEEKDAYS[w]}</T>
                  {!open && <View style={{ alignItems: 'flex-end' }}>{hs.map((h) => <T key={h.start}>{span(h.start, h.end)}</T>)}</View>}
                </Pressable>
                {open && (
                  <View style={{ gap: 8, paddingBottom: 4 }}>
                    {hs.map((h, i) => (
                      <View key={i} style={{ flexDirection: 'row', alignItems: 'center', gap: 8 }}>
                        <TimeBox min={h.start} label={`${WEEKDAYS[w]} from`} onPress={() => setPicking({ range: h, edge: 'start' })} />
                        <T v="small" muted>to</T>
                        <TimeBox min={h.end} label={`${WEEKDAYS[w]} to`} onPress={() => setPicking({ range: h, edge: 'end' })} />
                        <IconButton name="close" label={`Remove ${span(h.start, h.end)}`} onPress={() => { replace(h, null); if (hs.length === 1) setOpenDay(null); }} />
                      </View>
                    ))}
                    <Pressable accessibilityRole="button" onPress={() => more(w)} style={{ minHeight: control, justifyContent: 'center', alignSelf: 'flex-start' }}><T v="smallStrong">Add more hours</T></Pressable>
                  </View>
                )}
              </View>
            );
          })}
        </View>
        <View>
          <Row tight title="Repeats" value={repeats(d)} onPress={() => setSheet('repeats')} />
          <Row tight last title="Time off" value={saved.timeOff.length ? shortDay(saved.timeOff[0].day) + (saved.timeOff.length > 1 ? ` + ${saved.timeOff.length - 1} more` : '') : 'None'} onPress={() => setSheet('off')} />
        </View>
      </View>

      {picking && (
        <Sheet open onClose={() => setPicking(null)} title={`${WEEKDAYS[picking.range.weekday]}, ${span(picking.range.start, picking.range.end)}`} detail={picking.edge === 'start' ? 'Starts at' : 'Ends at'}>
          <Times starts={picking.edge === 'start' ? halfHours() : halfHours(picking.range.start + length)} value={picking.range[picking.edge]}
            onPick={(m) => {
              const r = { ...picking.range, [picking.edge]: m };
              if (r.end < r.start + length) r.end = Math.min(r.start + length, 1440);
              replace(picking.range, r); setPicking(null);
            }} />
        </Sheet>
      )}
      <Sheet open={sheet === 'repeats'} onClose={() => setSheet(null)} title={repeats(d)} footer={<Button title="Done" onPress={() => setSheet(null)} />}>
        <Section label="Repeats"><View style={{ gap: space.s }}>
          <Option title="Every week" on={d.repeatWeeks !== 2} onPress={() => change({ repeatWeeks: 1 })} />
          <Option title="Every two weeks" on={d.repeatWeeks === 2} onPress={() => change({ repeatWeeks: 2 })} />
        </View></Section>
        <Section label="Ends"><View style={{ gap: space.s }}>
          <Option title="Never" on={!d.until} onPress={() => change({ until: '' })} />
          <Option title={d.until ? `On ${plainDay(d.until)}` : 'On a date'} on={!!d.until} onPress={() => { if (!d.until) change({ until: `${+me.today.slice(0, 4) + (me.today.slice(5) > '06-30' ? 1 : 0)}-06-30` }); }}>
            <Calendar key={d.until ? 'on' : 'off'} day={d.until} from={me.today} onPick={(until) => change({ until })} />
          </Option>
        </View></Section>
      </Sheet>
      {sheet === 'off' && <TimeOffSheet saved={saved} onClose={() => setSheet(null)} onDone={(m) => { setSheet(null); setMessage(m); }} />}
    </Screen>
  );
}

const TimeBox = ({ min, label, onPress }: { min: number; label: string; onPress: () => void }) => (
  <Pressable accessibilityRole="button" accessibilityLabel={`${label} ${time(min)}`} onPress={onPress} style={{ flex: 1, minHeight: control, borderRadius: radius.control, backgroundColor: color.surface, alignItems: 'center', justifyContent: 'center' }}>
    <T v="strong">{time(min)}</T>
  </Pressable>
);

type OffCheck = { classes: number; students: number; credits: number };
function TimeOffSheet({ saved, onClose, onDone }: { saved: Availability; onClose: () => void; onDone: (m: string) => void }) {
  const me = useMe();
  const [day, setDay] = useState('');
  const [hours, setHours] = useState<{ start: number; end: number } | null>(null);
  const [edge, setEdge] = useState<'start' | 'end' | null>(null);
  const body = { day, start: hours?.start ?? 0, end: hours?.end ?? 0 };
  const check = useQuery({ queryKey: ['off', body], queryFn: () => api.post<OffCheck>('/time-off', { ...body, check: true }), enabled: !!day });
  const add = useAction(() => api.post<OffCheck>('/time-off', body), (r) => onDone(`${shortDay(day)} is off.${r.credits ? ` ${count(r.credits, 'student')} got a make-up credit.` : ''}`));
  const remove = useAction((id: number) => api.delete(`/time-off/${id}`));
  const n = check.data?.classes ?? 0;
  return (
    <Sheet open onClose={onClose} title="Time off" footer={<>
      <Problem text={add.error || remove.error || check.error?.message} />
      {day
        ? <Button title={n > 0 ? `Take ${shortDay(day)} off and cancel ${count(n, 'class', 'classes')}` : `Take ${shortDay(day)} off`} disabled={!check.data} busy={add.busy} onPress={() => add.run(undefined)} />
        : <Button title="Done" onPress={onClose} />}
    </>}>
      {saved.timeOff.length > 0 && (
        <View style={{ gap: 8 }}>
          <T v="smallStrong" muted>Booked</T>
          {saved.timeOff.map((o) => (
            <View key={o.id} style={{ flexDirection: 'row', alignItems: 'center', borderRadius: radius.card, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, paddingLeft: 16, paddingRight: 4, minHeight: 56, gap: 8 }}>
              <T v="strong" style={{ flex: 1 }}>{shortDay(o.day)}</T>
              <T>{o.end ? span(o.start, o.end) : 'All day'}</T>
              <IconButton name="close" label={`Remove ${shortDay(o.day)}`} disabled={remove.busy} onPress={() => remove.run(o.id)} />
            </View>
          ))}
        </View>
      )}
      <View style={{ gap: 12 }}>
        <T v="smallStrong" muted>Add a day off</T>
        <Calendar day={day} from={me.today} onPick={(d) => { setDay(d); add.reset(); }} />
        <View style={{ flexDirection: 'row', gap: 8 }}>
          <Chip style={{ flex: 1 }} label="All day" on={!hours} onPress={() => { setHours(null); setEdge(null); }} />
          <Chip style={{ flex: 1 }} label="Some hours" on={!!hours} onPress={() => setHours(hours ?? { start: 900, end: 1080 })} />
        </View>
        {hours && (
          <View style={{ flexDirection: 'row', alignItems: 'center', gap: 8 }}>
            <TimeBox min={hours.start} label="From" onPress={() => setEdge(edge === 'start' ? null : 'start')} />
            <T v="small" muted>to</T>
            <TimeBox min={hours.end} label="To" onPress={() => setEdge(edge === 'end' ? null : 'end')} />
          </View>
        )}
        {hours && edge && <Times starts={edge === 'start' ? halfHours(360, 1350) : halfHours(hours.start + 30)} value={hours[edge]} onPick={(m) => {
          const h = { ...hours, [edge]: m };
          if (h.end <= h.start) h.end = h.start + 30;
          setHours(h); setEdge(null);
        }} />}
        {!!day && n > 0 && <T v="small">You have {count(n, 'class', 'classes')} booked then. Each student will get a make-up credit to book another time.</T>}
      </View>
    </Sheet>
  );
}
