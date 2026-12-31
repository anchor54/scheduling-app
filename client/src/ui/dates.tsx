import { useState } from 'react';
import { Pressable, ScrollView, View } from 'react-native';
import { addDays, addMonths, dateOf, longDay, MONDAY_FIRST, mondayOf, monthName, monthOf, time, WEEKDAYS, weekdayOf } from '@/lib/format';
import { color, radius } from '@/lib/theme';
import { useMe } from '@/lib/session';
import { Chip, Chips, IconButton, T } from '.';

function DayCell({ day, on, off, onPress, width }: { day: string; on: boolean; off?: boolean; onPress: () => void; width?: number }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={longDay(day)} accessibilityState={{ selected: on, disabled: off }} aria-pressed={on} disabled={off} onPress={onPress}
      style={{ width, flex: width ? undefined : 1, height: 64, borderRadius: radius.control, alignItems: 'center', justifyContent: 'center', backgroundColor: on ? color.primary : 'transparent' }}>
      <T v="small" muted on={on}>{WEEKDAYS[weekdayOf(day)][0]}</T>
      <T v={on ? 'strong' : 'body'} on={on} muted={off} style={off && { textDecorationLine: 'line-through' }}>{dateOf(day)}</T>
    </Pressable>
  );
}

/** Monday to Sunday, with arrows for other weeks. */
export function WeekStrip({ day, onPick }: { day: string; onPick: (day: string) => void }) {
  const monday = mondayOf(day);
  return (
    <View style={{ flexDirection: 'row', alignItems: 'center', marginHorizontal: -16 }}>
      <IconButton name="prev" label="Previous week" onPress={() => onPick(addDays(day, -7))} />
      <View style={{ flex: 1, flexDirection: 'row' }}>
        {[0, 1, 2, 3, 4, 5, 6].map((i) => { const d = addDays(monday, i); return <DayCell key={d} day={d} on={d === day} onPress={() => onPick(d)} />; })}
      </View>
      <IconButton name="next" label="Next week" onPress={() => onPick(addDays(day, 7))} />
    </View>
  );
}

/** A long strip of days. Days with nothing free are struck through and can't be picked. */
export function DayStrip({ days, day, onPick }: { days: { day: string; free: boolean }[]; day: string; onPick: (day: string) => void }) {
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ marginHorizontal: -20 }} contentContainerStyle={{ paddingHorizontal: 16, gap: 4 }}>
      {days.map((d) => <DayCell key={d.day} width={48} day={d.day} on={d.day === day} off={!d.free} onPress={() => onPick(d.day)} />)}
    </ScrollView>
  );
}

export function MonthPicker({ month, onPick, max }: { month: string; onPick: (m: string) => void; max?: string }) {
  const me = useMe();
  return (
    <View style={{ flexDirection: 'row', alignItems: 'center', paddingBottom: 8 }}>
      <T v="title" style={{ flex: 1 }}>{monthName(month, me.today)}</T>
      <IconButton name="prev" label="Previous month" onPress={() => onPick(addMonths(month, -1))} />
      <IconButton name="next" label="Next month" disabled={!!max && month >= max} onPress={() => onPick(addMonths(month, 1))} />
    </View>
  );
}

export function Calendar({ day, onPick, from }: { day: string; onPick: (day: string) => void; from: string }) {
  const me = useMe();
  const [month, setMonth] = useState(monthOf(day || from));
  const start = month + '-01';
  const cells: string[] = [];
  for (let d = mondayOf(start); d < addMonths(month, 1) + '-01'; d = addDays(d, 1)) cells.push(d);
  while (cells.length % 7) cells.push(addDays(cells[cells.length - 1], 1));
  return (
    <View style={{ backgroundColor: color.surface, borderRadius: radius.control, borderWidth: 1, borderColor: color.line, padding: 8 }}>
      <View style={{ flexDirection: 'row', alignItems: 'center' }}>
        <T v="strong" style={{ flex: 1, paddingLeft: 8 }}>{monthName(month, me.today)}</T>
        <IconButton name="prev" label="Previous month" disabled={month <= monthOf(from)} onPress={() => setMonth(addMonths(month, -1))} />
        <IconButton name="next" label="Next month" onPress={() => setMonth(addMonths(month, 1))} />
      </View>
      <View style={{ flexDirection: 'row' }}>{MONDAY_FIRST.map((w) => <T key={w} v="small" muted center style={{ flex: 1 }}>{WEEKDAYS[w][0]}</T>)}</View>
      {Array.from({ length: cells.length / 7 }, (_, w) => (
        <View key={w} style={{ flexDirection: 'row' }}>
          {cells.slice(w * 7, w * 7 + 7).map((d) => {
            if (monthOf(d) !== month) return <View key={d} style={{ flex: 1 }} />;
            const on = d === day, off = d < from;
            return (
              <Pressable key={d} accessibilityRole="button" accessibilityLabel={longDay(d)} accessibilityState={{ selected: on, disabled: off }} disabled={off} onPress={() => onPick(d)}
                style={{ flex: 1, height: 42, alignItems: 'center', justifyContent: 'center', borderRadius: radius.control, backgroundColor: on ? color.primary : undefined, opacity: off ? 0.4 : 1 }}>
                <T v={on ? 'strong' : 'body'} on={on}>{dateOf(d)}</T>
              </Pressable>
            );
          })}
        </View>
      ))}
    </View>
  );
}

export function Times({ starts, value, onPick }: { starts: number[]; value?: number; onPick: (m: number) => void }) {
  return <Chips>{starts.map((m) => <Chip key={m} label={time(m)} on={m === value} onPress={() => onPick(m)} />)}</Chips>;
}

/** Every half hour from 6 am to 11 pm, inside optional limits. */
export const halfHours = (min = 360, max = 1380) => Array.from({ length: 35 }, (_, i) => 360 + i * 30).filter((m) => m >= min && m <= max);
