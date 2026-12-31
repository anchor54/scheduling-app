import { memo, useEffect, useId, useMemo, useRef, useState, type RefObject } from 'react';
import { FlatList, Platform, Pressable, useWindowDimensions, View } from 'react-native';
import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';
import { addDays, addMonths, dateOf, longDay, MONDAY_FIRST, mondayOf, monthName, monthOf, time, WEEKDAYS, weekdayOf } from '@/lib/format';
import { color, control, radius, space } from '@/lib/theme';
import { useMe } from '@/lib/session';
import { Chip, IconButton, T } from '.';

type StripDay = { day: string; free: boolean };
type StripProps = { days: StripDay[]; day: string; onPick: (day: string) => void };

const DayTile = memo(function DayTile({ day, size, on, today, off, onPick }: { day: string; size: number; on: boolean; today: boolean; off: boolean; onPick: (day: string) => void }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={longDay(day) + (today ? ', today' : '')} accessibilityState={{ selected: on, disabled: off }} aria-pressed={on} disabled={off} onPress={() => onPick(day)}
      style={{
        width: size, height: size, marginRight: space.s, borderRadius: radius.control, borderWidth: 1, alignItems: 'center', justifyContent: 'center',
        borderColor: on ? color.primary : off ? 'transparent' : color.line, backgroundColor: on ? color.primary : off ? 'transparent' : color.surface,
      }}>
      <T v="caption" muted on={on} lines={1}>{WEEKDAYS[weekdayOf(day)].slice(0, 3)}</T>
      <T v={on || today ? 'strong' : 'body'} on={on} muted={off} style={[{ lineHeight: 20 }, off && { textDecorationLine: 'line-through' }]}>{dateOf(day)}</T>
    </Pressable>
  );
});

/** Lets a mouse drag the strip in a browser, as a finger does on a phone. */
function useMouseDrag(list: RefObject<FlatList<StripDay> | null>) {
  useEffect(() => {
    if (Platform.OS !== 'web') return;
    const el = list.current?.getScrollableNode() as HTMLElement | undefined;
    if (!el) return;
    let from: { x: number; left: number } | null = null, moved = false;
    const down = (e: PointerEvent) => { moved = false; if (e.pointerType === 'mouse' && e.button === 0) from = { x: e.clientX, left: el.scrollLeft }; };
    const move = (e: PointerEvent) => {
      if (!from) return;
      if (Math.abs(e.clientX - from.x) > 4) moved = true;
      if (moved) el.scrollLeft = from.left - (e.clientX - from.x);
    };
    const up = () => { from = null; };
    const click = (e: MouseEvent) => { if (moved) { e.stopPropagation(); e.preventDefault(); moved = false; } }; // the end of a drag isn't a tap
    el.addEventListener('pointerdown', down);
    el.addEventListener('click', click, true);
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
    return () => {
      el.removeEventListener('pointerdown', down);
      el.removeEventListener('click', click, true);
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
    };
  }, [list]);
}

const FADE = 40;
/** Fades the end of the strip into the page, to show there is more that way. */
function Fade({ side }: { side: 'left' | 'right' }) {
  const id = 'fade' + useId().replace(/[^a-zA-Z0-9]/g, '');
  const left = side === 'left';
  return (
    <View style={{ position: 'absolute', top: 0, bottom: 0, [side]: 0, width: FADE, pointerEvents: 'none' }}>
      <Svg width="100%" height="100%">
        <Defs>
          <LinearGradient id={id} x1={left ? '0' : '1'} y1="0" x2={left ? '1' : '0'} y2="0">
            <Stop offset="0" stopColor={color.page} stopOpacity={1} />
            <Stop offset="1" stopColor={color.page} stopOpacity={0} />
          </LinearGradient>
        </Defs>
        <Rect width="100%" height="100%" fill={`url(#${id})`} />
      </Svg>
    </View>
  );
}

/** Square days to drag through, with the month above. Days with nothing free are struck through and can't be picked. */
function Strip({ days, day, onPick }: StripProps) {
  const me = useMe();
  const { width, fontScale } = useWindowDimensions();
  const list = useRef<FlatList<StripDay>>(null);
  const size = Math.round(control * Math.max(1, fontScale)); // stays square, and grows with large text
  const pitch = size + space.s; // leaves the last day in view partly cut off, so the strip looks draggable
  const at = Math.max(0, days.findIndex((d) => d.day === day));
  // Keeps the chosen day near the middle.
  const lead = Math.max(0, at - Math.floor((Math.min(width, 480) - 2 * space.card) / pitch / 2));
  const [first, setFirst] = useState(lead); // the leftmost day in view, for the month above
  const [view, setView] = useState(0);
  const [more, setMore] = useState({ left: lead > 0, right: true });
  const check = (x: number, room: number) => {
    const left = x > 4, right = x + room < days.length * pitch - space.s - 4;
    setMore((m) => (m.left === left && m.right === right ? m : { left, right }));
  };
  const seen = days[Math.min(first, days.length - 1)]?.day;
  const shown = useRef({ day, pitch });
  useEffect(() => {
    const was = shown.current;
    if (was.day === day && was.pitch === pitch) return;
    shown.current = { day, pitch };
    // A new text size changes the size of every tile, so jump there instead of sliding.
    if (was.pitch !== pitch) setFirst(lead);
    list.current?.scrollToOffset({ offset: lead * pitch, animated: was.pitch === pitch });
  }, [day, lead, pitch]);
  useMouseDrag(list);
  return (
    <View style={{ gap: space.s }}>
      {seen && <T v="smallStrong" muted>{monthName(monthOf(seen), me.today)}</T>}
      <View>
        <FlatList ref={list} horizontal data={days} extraData={day} keyExtractor={(d) => d.day} showsHorizontalScrollIndicator={false}
          style={{ flexGrow: 0 }} onLayout={(e) => { const w = e.nativeEvent.layout.width; setView(w); check(lead * pitch, w); }}
          initialScrollIndex={lead} initialNumToRender={14} getItemLayout={(_, i) => ({ length: pitch, offset: pitch * i, index: i })}
          snapToInterval={pitch} scrollEventThrottle={64} onScroll={(e) => { const x = e.nativeEvent.contentOffset.x; setFirst(Math.max(0, Math.round(x / pitch))); check(x, view); }}
          renderItem={({ item: d }) => <DayTile day={d.day} size={size} on={d.day === day} today={d.day === me.today} off={!d.free} onPick={onPick} />} />
        {more.left && <Fade side="left" />}
        {more.right && <Fade side="right" />}
      </View>
    </View>
  );
}

/** Every day from a year ago to a year ahead. */
export function ScheduleStrip({ day, onPick }: Omit<StripProps, 'days'>) {
  const { today } = useMe();
  const days = useMemo(() => Array.from({ length: 731 }, (_, i) => ({ day: addDays(today, i - 365), free: true })), [today]);
  return <Strip days={days} day={day} onPick={onPick} />;
}

/** The days someone can book, and the chosen one written out below. */
export function DayStrip(props: StripProps) {
  return (
    <View style={{ gap: space.xl }}>
      <Strip {...props} />
      <T v="heading">{props.day && longDay(props.day)}</T>
    </View>
  );
}

export function MonthPicker({ month, onPick, max }: { month: string; onPick: (m: string) => void; max?: string }) {
  const me = useMe();
  return (
    <View style={{ flexDirection: 'row', alignItems: 'center', marginVertical: -space.s, paddingBottom: space.l, marginRight: -space.m }}>
      <T v="heading" style={{ flex: 1 }}>{monthName(month, me.today)}</T>
      <IconButton name="prev" label="Previous month" onPress={() => onPick(addMonths(month, -1))} />
      <IconButton name="next" label="Next month" disabled={!!max && month >= max} onPress={() => onPick(addMonths(month, 1))} />
    </View>
  );
}

type CalendarProps = { day: string; onPick: (day: string) => void; from: string; month?: string; onMonth?: (month: string) => void; marks?: string[]; flat?: boolean };
/** A month of days. `marks` puts a dot under some of them, and `flat` leaves out the box around it. */
export function Calendar({ day, onPick, from, month: shown, onMonth, marks, flat }: CalendarProps) {
  const me = useMe();
  const [own, setOwn] = useState(monthOf(day || from));
  const month = shown ?? own, setMonth = onMonth ?? setOwn;
  const start = month + '-01';
  const cells: string[] = [];
  for (let d = mondayOf(start); d < addMonths(month, 1) + '-01'; d = addDays(d, 1)) cells.push(d);
  while (cells.length % 7) cells.push(addDays(cells[cells.length - 1], 1));
  return (
    <View style={!flat && { backgroundColor: color.surface, borderRadius: radius.control, borderWidth: 1, borderColor: color.line, padding: 8 }}>
      <View style={{ flexDirection: 'row', alignItems: 'center', marginRight: flat ? -space.m : 0 }}>
        <T v="strong" style={{ flex: 1, paddingLeft: flat ? 0 : 8 }}>{monthName(month, me.today)}</T>
        <IconButton name="prev" label="Previous month" disabled={month <= monthOf(from)} onPress={() => setMonth(addMonths(month, -1))} />
        <IconButton name="next" label="Next month" onPress={() => setMonth(addMonths(month, 1))} />
      </View>
      <View style={{ flexDirection: 'row' }}>{MONDAY_FIRST.map((w) => <T key={w} v="caption" muted center lines={1} style={{ flex: 1, paddingVertical: space.xs }}>{WEEKDAYS[w].slice(0, 3)}</T>)}</View>
      {Array.from({ length: cells.length / 7 }, (_, w) => (
        <View key={w} style={{ flexDirection: 'row' }}>
          {cells.slice(w * 7, w * 7 + 7).map((d) => {
            if (monthOf(d) !== month) return <View key={d} style={{ flex: 1 }} />;
            const on = d === day, off = d < from, marked = marks?.includes(d);
            return (
              <Pressable key={d} accessibilityRole="button" accessibilityLabel={longDay(d) + (d === me.today ? ', today' : '') + (marked ? ', has classes' : '')} accessibilityState={{ selected: on, disabled: off }} aria-pressed={on} disabled={off} onPress={() => onPick(d)}
                style={{ flex: 1, minHeight: control, alignItems: 'center', justifyContent: 'center', borderRadius: radius.control, backgroundColor: on ? color.primary : undefined, opacity: off ? 0.4 : 1 }}>
                <T v={on || d === me.today ? 'strong' : 'body'} on={on}>{dateOf(d)}</T>
                {marked && <View style={{ position: 'absolute', bottom: 6, width: 4, height: 4, borderRadius: 2, backgroundColor: on ? color.onPrimary : color.ink }} />}
              </Pressable>
            );
          })}
        </View>
      ))}
    </View>
  );
}

/** Start times in even columns. Long lists are split into parts of the day. */
export function Times({ starts, value, onPick }: { starts: number[]; value?: number; onPick: (m: number) => void }) {
  const { fontScale } = useWindowDimensions();
  const long = starts.length > 12;
  const cols = Math.max(2, (long ? 4 : 3) - (fontScale > 1.6 ? 2 : fontScale > 1.15 ? 1 : 0));
  const grid = (xs: number[]) => (
    <View style={{ gap: space.s }}>
      {Array.from({ length: Math.ceil(xs.length / cols) }, (_, r) => (
        <View key={r} style={{ flexDirection: 'row', gap: space.s }}>
          {Array.from({ length: cols }, (_, i) => {
            const m = xs[r * cols + i];
            // Blanks take up the same padding and border as a chip, so columns stay even.
            return m === undefined ? <View key={i} style={{ flex: 1, paddingHorizontal: space.xs + 1 }} />
              : <Chip key={i} style={{ flex: 1, paddingHorizontal: space.xs }} label={time(m)} on={m === value} onPress={() => onPick(m)} />;
          })}
        </View>
      ))}
    </View>
  );
  if (!long) return grid(starts);
  const parts = [['Morning', 0, 720], ['Afternoon', 720, 1020], ['Evening', 1020, 1441]] as const;
  return (
    <View style={{ gap: space.l }}>
      {parts.map(([label, from, to]) => {
        const xs = starts.filter((m) => m >= from && m < to);
        return xs.length ? <View key={label} style={{ gap: space.s }}><T v="small" muted>{label}</T>{grid(xs)}</View> : null;
      })}
    </View>
  );
}

/** Every half hour from 6 am to 11 pm, inside optional limits. */
export const halfHours = (min = 360, max = 1380) => Array.from({ length: 35 }, (_, i) => 360 + i * 30).filter((m) => m >= min && m <= max);
