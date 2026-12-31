import { Redirect } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { getPending, setSaved } from '@/lib/draft';
import { count, list, longDay, shortDay, time, WEEKDAYS, weekTime } from '@/lib/format';
import { useAction } from '@/lib/session';
import type { Affected, SavedHours } from '@/lib/types';
import { Button, Card, Chip, goBack, Problem, Screen, Sheet, T } from '@/ui';
import { DayStrip, Times } from '@/ui/dates';

type Decision = { key: string; cancel: boolean; weekday?: number; day?: string; start?: number };

const when = (x: Affected) => (x.weekly ? `${WEEKDAYS[x.weekly.weekday]}s, ${time(x.start)}` : `${shortDay(x.day!)}, ${time(x.start)}`);
const who = (x: Affected) => (x.students.length > 3 ? `group of ${x.students.length}` : list(x.students));

/** Before new hours are saved, each booked class that no longer fits is moved or cancelled. */
export default function Booked() {
  const [pending] = useState(getPending);
  const [choice, setChoice] = useState<Record<string, Decision>>({});
  const [moving, setMoving] = useState<Affected | null>(null);
  const save = useAction((ds: Decision[]) => api.put<SavedHours>('/availability', { ...pending!.draft, decisions: ds }), (r) => {
    const parts = ['Saved.'];
    if (r.moved) parts.push(`${count(r.moved, 'student')} moved to a new time.`);
    if (r.credits) parts.push(`${count(r.credits, 'make-up credit')} given.`);
    setSaved(parts.join(' '));
    goBack();
  });
  if (!pending) return <Redirect href="/teacher/availability" />;
  const { affected } = pending;
  const ready = affected.every((x) => choice[x.key]);
  const people = new Set(affected.flatMap((x) => x.students)).size;
  const pick = (d: Decision) => { setChoice((c) => ({ ...c, [d.key]: d })); save.reset(); };

  return (
    <Screen back title={`${count(affected.length, 'booked class', 'booked classes')} to sort out`}
      detail="Move or cancel each one. Cancelling gives every student a make-up credit for each class they've paid for."
      footer={<><Problem text={save.error} /><Button title={ready ? `Save and tell ${count(people, 'student')}` : 'Choose for each class'} disabled={!ready} busy={save.busy} onPress={() => save.run(Object.values(choice))} /></>}>
      <View style={{ gap: 12 }}>
        {affected.map((x) => {
          const c = choice[x.key];
          const options = (x.weekOptions?.length ?? 0) + (x.dayOptions?.length ?? 0);
          const status = !c ? (options ? '' : 'You have no free time that fits everyone.')
            : c.cancel ? (x.credits ? `${count(x.credits, 'make-up credit')} given` : x.weekly ? 'No paid classes left this month, so no credits' : 'Demo classes give no credits')
            : `Moves to ${c.day ? `${shortDay(c.day)}, ${time(c.start!)}` : weekTime({ weekday: c.weekday!, start: c.start! })}`;
          return (
            <Card key={x.key} style={{ padding: 16, gap: 12 }}>
              <View>
                <T v="strong">{when(x)}</T>
                <T v="small" muted>{who(x)}{x.weekly ? ', every week' : ''}</T>
                {status ? <T v="small">{status}</T> : null}
              </View>
              <View style={{ flexDirection: 'row', gap: 8 }}>
                <Chip style={{ flex: 1 }} label="Move" name={`Move ${when(x)}`} on={!!c && !c.cancel} disabled={!options} onPress={() => setMoving(x)} />
                <Chip style={{ flex: 1 }} label="Cancel" name={`Cancel ${when(x)}`} on={!!c?.cancel} onPress={() => pick({ key: x.key, cancel: true })} />
              </View>
            </Card>
          );
        })}
      </View>
      {moving && <MoveSheet x={moving} now={choice[moving.key]} onClose={() => setMoving(null)} onPick={(d) => { pick(d); setMoving(null); }} />}
    </Screen>
  );
}

function MoveSheet({ x, now, onClose, onPick }: { x: Affected; now?: Decision; onClose: () => void; onPick: (d: Decision) => void }) {
  const [d, setD] = useState<Decision | null>(now && !now.cancel ? now : null);
  const [day, setDay] = useState(now?.day ?? x.dayOptions?.[0]?.day ?? '');
  const weekdays = [...new Set(x.weekOptions?.map((o) => o.weekday))];
  return (
    <Sheet open onClose={onClose} title={`Move ${who(x)}`} detail={`From ${when(x)}`}>
      {x.weekly ? weekdays.map((w) => (
        <View key={w} style={{ gap: 12 }}>
          <T v="strong">{WEEKDAYS[w]}s</T>
          <Times starts={x.weekOptions!.filter((o) => o.weekday === w).map((o) => o.start)} value={d?.weekday === w ? d.start : undefined} onPick={(start) => setD({ key: x.key, cancel: false, weekday: w, start })} />
        </View>
      )) : (
        <View style={{ gap: 12 }}>
          <DayStrip days={(x.dayOptions ?? []).map((o) => ({ day: o.day, free: true }))} day={day} onPick={setDay} />
          <T v="strong">{day && longDay(day)}</T>
          <Times starts={x.dayOptions?.find((o) => o.day === day)?.starts ?? []} value={d?.day === day ? d.start : undefined} onPick={(start) => setD({ key: x.key, cancel: false, day, start })} />
        </View>
      )}
      <Button title="Done" disabled={!d} onPress={() => onPick(d!)} />
    </Sheet>
  );
}
