import { useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useRef, useState, type ComponentRef, type ReactNode, type Ref } from 'react';
import {
  ActivityIndicator, Animated, KeyboardAvoidingView, Modal, Platform, Pressable, RefreshControl, ScrollView, StyleSheet, Text, TextInput, useWindowDimensions, View,
  type NativeScrollEvent, type NativeSyntheticEvent, type ScrollViewInstance, type StyleProp, type TextInputProps, type TextStyle, type ViewStyle,
} from 'react-native';
import { initialWindowMetrics, useSafeAreaInsets } from 'react-native-safe-area-context';
import Svg, { Path } from 'react-native-svg';
import { color, control, radius, space, type } from '@/lib/theme';

// ---- text and icons ----

type TProps = { v?: keyof typeof type; muted?: boolean; on?: boolean; center?: boolean; lines?: number; style?: StyleProp<TextStyle>; children: ReactNode };
export function T({ v = 'body', muted, on, center, lines, style, children }: TProps) {
  return (
    // "simple" line breaks: some Android phones measure the default ones wrongly and cut off the last word.
    <Text numberOfLines={lines} textBreakStrategy="simple" accessibilityRole={v === 'title' ? 'header' : undefined}
      style={[type[v], { color: on ? color.onPrimary : muted ? color.muted : color.ink }, center && { textAlign: 'center' }, style]}>
      {children}
    </Text>
  );
}

const ICONS = {
  home: 'M4 11l8-7 8 7v9h-5v-6H9v6H4z',
  calendar: 'M4 6h16v14H4zM4 10.5h16M8 3v4M16 3v4',
  person: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4.5 20.5C5.3 16.8 8.2 15 12 15s6.7 1.8 7.5 5.5',
  sliders: 'M4 7h10M18 7h2M4 17h2M10 17h10M16 5v4M8 15v4',
  clock: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5V12l3 2',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  warning: 'M12 4L2.5 20h19zM12 10v4.5M12 17.3v.01',
  chart: 'M5 20v-8M12 20V4M19 20v-5',
  back: 'M15 5l-7 7 7 7',
  next: 'M9 6l6 6-6 6',
  prev: 'M15 6l-6 6 6 6',
  close: 'M6 6l12 12M18 6L6 18',
  alert: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5v5M12 16v.01',
};
export type IconName = keyof typeof ICONS;
export function Icon({ name, size = 22, tint = color.ink }: { name: IconName; size?: number; tint?: string }) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
      <Path d={ICONS[name]} stroke={tint} strokeWidth={1.9} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

export function IconButton({ name, label, onPress, disabled, on }: { name: IconName; label: string; onPress: () => void; disabled?: boolean; on?: boolean }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} disabled={disabled} onPress={onPress} hitSlop={4}
      style={({ pressed }) => [s.iconButton, (pressed || disabled) && { opacity: 0.4 }]}>
      <Icon name={name} tint={on ? color.onPrimary : color.ink} />
    </Pressable>
  );
}

// ---- controls ----

type ButtonProps = { title: string; onPress: () => void; look?: 'primary' | 'secondary' | 'quiet'; busy?: boolean; disabled?: boolean; style?: StyleProp<ViewStyle> };
export function Button({ title, onPress, look = 'primary', busy, disabled, style }: ButtonProps) {
  const off = busy || disabled;
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ disabled: off, busy }} disabled={off} onPress={onPress}
      style={({ pressed }) => [s.button, s[look], pressed && { opacity: 0.75 }, disabled && { opacity: 0.45 }, style]}>
      {busy ? <ActivityIndicator color={look === 'primary' ? color.onPrimary : color.ink} /> : <T v="strong" on={look === 'primary'} lines={1}>{title}</T>}
    </Pressable>
  );
}

export function Chip({ label, on, onPress, disabled, name, style }: { label: string; on?: boolean; onPress: () => void; disabled?: boolean; name?: string; style?: StyleProp<ViewStyle> }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={name ?? label} accessibilityState={{ selected: !!on, disabled }} aria-pressed={!!on} disabled={disabled} onPress={onPress}
      style={({ pressed }) => [s.chip, on && s.chipOn, pressed && { opacity: 0.75 }, disabled && { opacity: 0.45 }, style]}>
      <T v="smallStrong" on={on} lines={1}>{label}</T>
    </Pressable>
  );
}

/** Two or three views of the same thing, side by side. */
export function Segments<K extends string>({ options, value, onPick }: { options: readonly (readonly [K, string])[]; value: K; onPick: (k: K) => void }) {
  return (
    <View style={s.segments}>
      {options.map(([k, label]) => (
        <Pressable key={k} accessibilityRole="button" accessibilityState={{ selected: k === value }} aria-pressed={k === value} onPress={() => onPick(k)} hitSlop={{ top: space.xs, bottom: space.xs }}
          style={[s.segment, k === value && { backgroundColor: color.primary }]}>
          <T v="smallStrong" on={k === value} muted={k !== value} lines={1}>{label}</T>
        </Pressable>
      ))}
    </View>
  );
}

type Slide = { title: string; page: ReactNode; alert?: string };
/** Pages side by side, changed by swiping or with the tabs above. `alert` puts a warning on a tab, and says why to screen readers. */
export function Slides({ tabs }: { tabs: Slide[] }) {
  const { width } = useWindowDimensions();
  const page = Math.min(width, 480); // as wide as the screen's column, so cards slide in from its edge
  const tab = (page - 2 * space.card - 8) / tabs.length; // inside the track's padding and border
  const [at, setAt] = useState(0);
  const x = useRef(new Animated.Value(0)).current;
  const pager = useRef<ScrollViewInstance>(null);
  return (
    <View style={{ gap: space.m }}>
      <View accessibilityRole="tablist" style={s.segments}>
        <Animated.View style={{ position: 'absolute', top: 3, bottom: 3, left: 3, width: tab, borderRadius: radius.control - 3, backgroundColor: color.primary, transform: [{ translateX: Animated.multiply(x, tab / page) }] }} />
        {tabs.map((t, i) => (
          <Pressable key={t.title} accessibilityRole="tab" accessibilityLabel={t.alert ? `${t.title}, ${t.alert}` : t.title} accessibilityState={{ selected: i === at }} aria-selected={i === at} hitSlop={{ top: space.xs, bottom: space.xs }}
            onPress={() => pager.current?.scrollTo({ x: i * page, animated: true })} style={[s.segment, { flex: 1, flexDirection: 'row', gap: space.xs }]}>
            <T v="smallStrong" on={i === at} muted={i !== at} lines={1}>{t.title}</T>
            {t.alert ? <Icon name="warning" size={18} tint={i === at ? color.onPrimary : color.ink} /> : null}
          </Pressable>
        ))}
      </View>
      <Animated.ScrollView ref={pager} horizontal pagingEnabled showsHorizontalScrollIndicator={false} scrollEventThrottle={16} style={{ marginHorizontal: -space.card }}
        onScroll={Animated.event([{ nativeEvent: { contentOffset: { x } } }], {
          useNativeDriver: Platform.OS !== 'web',
          listener: (e: NativeSyntheticEvent<NativeScrollEvent>) => setAt(Math.round(e.nativeEvent.contentOffset.x / page)),
        })}>
        {tabs.map((t, i) => (
          <View key={t.title} aria-hidden={i !== at} importantForAccessibility={i === at ? 'auto' : 'no-hide-descendants'} style={{ width: page, paddingHorizontal: space.card }}>{t.page}</View>
        ))}
      </Animated.ScrollView>
    </View>
  );
}

const initials = (name: string) => { const w = name.trim().split(/\s+/); return ((w[0]?.[0] ?? '') + (w.length > 1 ? w[w.length - 1][0] : '')).toUpperCase(); };
/** People as circles with their initials: up to three, or two and how many more. `on` is for a dark card, and `ring` is the colour behind them. */
export function Avatars({ names, on: dark, ring = dark ? color.primary : color.surface }: { names: string[]; on?: boolean; ring?: string }) {
  const { fontScale } = useWindowDimensions();
  const size = Math.round(32 * Math.max(1, fontScale));
  const overlap = Math.round(size * 0.375);
  const shown = names.length > 3 ? names.slice(0, 2) : names;
  const circle = (key: string | number, text: string, on: boolean, i: number) => (
    <View key={key} style={{ width: size, height: size, borderRadius: size / 2, marginLeft: i ? -overlap : 0, borderWidth: 2, borderColor: ring, backgroundColor: on ? color.primary : color.tint, alignItems: 'center', justifyContent: 'center' }}>
      <T v="caption" on={on} lines={1} style={{ fontSize: 11 }}>{text}</T>
    </View>
  );
  return (
    <View aria-hidden importantForAccessibility="no-hide-descendants" style={{ flexDirection: 'row', marginLeft: -2 }}>
      {shown.map((n, i) => circle(i, initials(n), false, i))}
      {names.length > shown.length && circle('more', `+${names.length - shown.length}`, !dark, shown.length)}
    </View>
  );
}
export const Chips = ({ children }: { children: ReactNode }) => <View style={s.chips}>{children}</View>;

/** A choice with a radio button that can open to show more below it. */
export function Option({ title, on, onPress, children }: { title: string; on: boolean; onPress: () => void; children?: ReactNode }) {
  return (
    <View style={[s.option, on && s.optionOn]}>
      <Pressable accessibilityRole="radio" accessibilityState={{ checked: on }} onPress={onPress} style={s.optionHead}>
        <T v="strong">{title}</T>
        <View style={[s.radio, on && { borderColor: color.primary }]}>{on && <View style={s.radioDot} />}</View>
      </Pressable>
      {on && children ? <View style={{ paddingBottom: 16 }}>{children}</View> : null}
    </View>
  );
}

type RowProps = { title: string; detail?: string; value?: string; onPress?: () => void; last?: boolean; tight?: boolean; children?: ReactNode };
export function Row({ title, detail, value, onPress, last, tight, children }: RowProps) {
  const inside = (
    <>
      <View style={{ flex: 1 }}>
        <T v="strong">{title}</T>
        {detail ? <T v="small" muted>{detail}</T> : null}
      </View>
      {value ? <T v="small">{value}</T> : null}
      {children}
      {onPress ? <Icon name="next" size={18} tint={color.muted} /> : null}
    </>
  );
  const style = [s.row, tight && { paddingVertical: 12 }, last && { borderBottomWidth: 0 }];
  return onPress
    ? <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [style, pressed && { opacity: 0.6 }]}>{inside}</Pressable>
    : <View style={style}>{inside}</View>;
}

type Input = ComponentRef<typeof TextInput>;

/** A label close above the control it names. */
export const FieldGroup = ({ label, children }: { label: string; children: ReactNode }) =>
  <View style={{ gap: space.s }}><T v="smallStrong">{label}</T>{children}</View>;

export function Field({ label, style, ref, secureTextEntry, ...input }: { label: string; ref?: Ref<Input> } & TextInputProps) {
  const [focus, setFocus] = useState(false);
  const [shown, setShown] = useState(false);
  return (
    <FieldGroup label={label}>
      <View>
        <TextInput {...input} ref={ref} secureTextEntry={secureTextEntry && !shown} accessibilityLabel={label} placeholderTextColor={color.muted}
          onFocus={(e) => { setFocus(true); input.onFocus?.(e); }} onBlur={(e) => { setFocus(false); input.onBlur?.(e); }}
          style={[s.input, secureTextEntry && { paddingRight: 72 }, focus && { borderColor: color.primary }, style]} />
        {secureTextEntry && (
          <Pressable accessibilityRole="button" accessibilityLabel={shown ? 'Hide password' : 'Show password'} onPress={() => setShown(!shown)} style={s.reveal}>
            <T v="smallStrong">{shown ? 'Hide' : 'Show'}</T>
          </Pressable>
        )}
      </View>
    </FieldGroup>
  );
}

/** Makes the keyboard's Next key move down a form, and its last key submit. Fields are numbered from 0. */
export function useFieldOrder(last: number, submit: () => void) {
  const refs = useRef<(Input | null)[]>([]);
  return (i: number) => ({
    ref: (x: Input | null) => { refs.current[i] = x; },
    returnKeyType: i === last ? 'done' as const : 'next' as const,
    submitBehavior: i === last ? 'blurAndSubmit' as const : 'submit' as const,
    onSubmitEditing: () => (i === last ? submit() : refs.current.slice(i + 1).find(Boolean)?.focus()),
  });
}

/** A labelled part of a screen. `rows` pulls a list up, because rows bring their own padding. */
export const Section = ({ label, rows, children }: { label: string; rows?: boolean; children: ReactNode }) => (
  <View style={{ gap: rows ? 0 : space.s }}>
    <T v="smallStrong" muted>{label}</T>
    <View style={rows && { marginTop: -space.s }}>{children}</View>
  </View>
);

export const Card = ({ tint, children, style }: { tint?: boolean; children: ReactNode; style?: StyleProp<ViewStyle> }) =>
  <View style={[s.card, tint && { backgroundColor: color.tint, borderColor: color.tint }, style]}>{children}</View>;

export const Problem = ({ text }: { text?: string }) => text ? <View accessibilityRole="alert" style={s.problem}><Icon name="alert" size={20} /><T v="smallStrong" style={{ flex: 1 }}>{text}</T></View> : null;

// ---- screens ----

/** Pull down to load everything on screen again. */
export function useRefresh() {
  const queries = useQueryClient();
  const [busy, setBusy] = useState(false);
  const run = async () => { setBusy(true); try { await queries.refetchQueries({ type: 'active' }); } finally { setBusy(false); } };
  return <RefreshControl refreshing={busy} onRefresh={() => void run()} tintColor={color.muted} colors={[color.primary]} />;
}

type ScreenProps = { title?: string; detail?: string; back?: boolean; action?: ReactNode; footer?: ReactNode; refresh?: boolean; children?: ReactNode; onBack?: () => void };
/** One phone-width column with an optional fixed footer. Wider screens keep it centred. */
export function Screen({ title, detail, back, action, footer, refresh, children, onBack }: ScreenProps) {
  const inset = useSafeAreaInsets();
  const refresher = useRefresh();
  return (
    <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={{ flex: 1, backgroundColor: color.page, paddingTop: inset.top }}>
      <ScrollView refreshControl={refresh ? refresher : undefined} keyboardShouldPersistTaps="handled" contentContainerStyle={[s.column, { paddingTop: back ? space.s : space.xl, paddingBottom: space.section }]}>
        {back && <View style={s.edgeIcon}><IconButton name="back" label="Back" onPress={onBack ?? goBack} /></View>}
        {title ? (
          <View style={{ flexDirection: 'row', alignItems: 'flex-start', gap: space.m, paddingTop: back ? space.s : 0, paddingBottom: space.xl }}>
            <View style={{ flex: 1, gap: space.xs }}>
              <T v="title">{title}</T>
              {detail ? <T muted>{detail}</T> : null}
            </View>
            {action}
          </View>
        ) : null}
        {children}
      </ScrollView>
      {footer ? <View style={[s.column, { paddingTop: space.m, paddingBottom: space.l + (back ? inset.bottom : 0), gap: space.s }]}>{footer}</View> : null}
    </KeyboardAvoidingView>
  );
}
export const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));

/** A panel from the bottom. Its title and `footer` stay put while the middle scrolls. */
export function Sheet({ open, onClose, title, detail, footer, children }: { open: boolean; onClose: () => void; title: string; detail?: string; footer?: ReactNode; children?: ReactNode }) {
  // Tabs report no bottom inset, but a sheet covers them and reaches the edge of the phone.
  const inset = useSafeAreaInsets();
  const bottom = Math.max(inset.bottom, initialWindowMetrics?.insets.bottom ?? 0);
  return (
    <Modal visible={open} transparent statusBarTranslucent navigationBarTranslucent animationType={Platform.OS === 'web' ? 'none' : 'slide'} onRequestClose={onClose}>
      {/* An edge-to-edge sheet isn't resized by Android, so it makes room for the keyboard itself. */}
      <KeyboardAvoidingView behavior={Platform.OS === 'web' ? undefined : 'padding'} style={{ flex: 1, justifyContent: 'flex-end' }}>
        <Pressable accessible={false} importantForAccessibility="no" tabIndex={-1} onPress={onClose} style={[StyleSheet.absoluteFill, { backgroundColor: color.shade }]} />
        <View style={[s.sheet, { maxHeight: '88%' }]}>
          <View style={s.sheetHead}>
            <View style={{ flex: 1, gap: space.xs, paddingTop: space.s }}>
              <T v="title">{title}</T>
              {detail ? <T muted>{detail}</T> : null}
            </View>
            <IconButton name="close" label="Close" onPress={onClose} />
          </View>
          {children ? (
            <ScrollView style={{ flexGrow: 0, flexShrink: 1 }} keyboardShouldPersistTaps="handled" contentContainerStyle={{ paddingHorizontal: space.card, paddingTop: space.xs, paddingBottom: footer ? space.l : space.xl + bottom, gap: space.xl }}>
              {children}
            </ScrollView>
          ) : null}
          {footer ? <View style={{ paddingHorizontal: space.card, paddingTop: space.m, paddingBottom: space.l + bottom, gap: space.s }}>{footer}</View> : null}
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

/** Shows loading and errors for a query, and the content once there is some. */
export function Load<D>({ query, children }: { query: { data: D | undefined; error: Error | null; refetch: () => unknown }; children: (d: D) => ReactNode }) {
  if (query.data !== undefined) return <>{children(query.data)}</>;
  if (query.error) return <View style={{ gap: 16, paddingVertical: 32 }}><T muted>{query.error.message}</T><Button look="secondary" title="Try again" onPress={() => void query.refetch()} /></View>;
  return <ActivityIndicator accessibilityLabel="Loading" color={color.muted} style={{ paddingVertical: 48 }} />;
}

export const s = StyleSheet.create({
  iconButton: { width: control, height: control, alignItems: 'center', justifyContent: 'center' },
  // Lines an icon button's drawing, not its tap area, up with the edge of the text.
  edgeIcon: { marginLeft: -space.m },
  button: { minHeight: control, paddingHorizontal: 20, borderRadius: radius.control, borderWidth: 1, alignItems: 'center', justifyContent: 'center' },
  primary: { backgroundColor: color.primary, borderColor: color.primary },
  secondary: { backgroundColor: color.surface, borderColor: color.line },
  quiet: { backgroundColor: 'transparent', borderColor: 'transparent' },
  chip: { minHeight: control, paddingHorizontal: space.l, borderRadius: radius.control, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, alignItems: 'center', justifyContent: 'center' },
  chipOn: { backgroundColor: color.primary, borderColor: color.primary },
  segments: { flexDirection: 'row', padding: 3, borderRadius: radius.control, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface },
  segment: { minHeight: 40, paddingHorizontal: space.m, borderRadius: radius.control - 3, alignItems: 'center', justifyContent: 'center' },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  option: { borderRadius: radius.card, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, paddingHorizontal: 16 },
  optionOn: { borderColor: color.primary, backgroundColor: color.tint },
  optionHead: { minHeight: 56, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  radio: { width: 20, height: 20, borderRadius: 10, borderWidth: 2, borderColor: color.muted, alignItems: 'center', justifyContent: 'center' },
  radioDot: { width: 10, height: 10, borderRadius: 5, backgroundColor: color.primary },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 16, borderBottomWidth: 1, borderBottomColor: color.line },
  input: { ...type.body, lineHeight: undefined, minHeight: control, paddingHorizontal: 16, borderRadius: radius.control, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, color: color.ink },
  card: { borderRadius: radius.card, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, padding: 20 },
  reveal: { position: 'absolute', right: 0, top: 0, bottom: 0, minWidth: 64, alignItems: 'center', justifyContent: 'center' },
  problem: { flexDirection: 'row', gap: space.s, borderRadius: radius.control, backgroundColor: color.tint, padding: space.m },
  column: { width: '100%', maxWidth: 480, alignSelf: 'center', paddingHorizontal: 20 },
  sheetHead: { flexDirection: 'row', paddingLeft: space.card, paddingRight: space.s, paddingTop: space.m, paddingBottom: space.m },
  sheet: { width: '100%', maxWidth: 480, alignSelf: 'center', backgroundColor: color.page, borderTopLeftRadius: radius.card, borderTopRightRadius: radius.card, overflow: 'hidden' },
});
