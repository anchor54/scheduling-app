import { router } from 'expo-router';
import { useState, type ReactNode } from 'react';
import {
  ActivityIndicator, KeyboardAvoidingView, Modal, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View,
  type StyleProp, type TextInputProps, type TextStyle, type ViewStyle,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import Svg, { Path } from 'react-native-svg';
import { color, radius, type } from '@/lib/theme';

// ---- text and icons ----

type TProps = { v?: keyof typeof type; muted?: boolean; on?: boolean; center?: boolean; lines?: number; style?: StyleProp<TextStyle>; children: ReactNode };
export function T({ v = 'body', muted, on, center, lines, style, children }: TProps) {
  return (
    <Text numberOfLines={lines} accessibilityRole={v === 'title' ? 'header' : undefined}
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
  back: 'M15 5l-7 7 7 7',
  next: 'M9 6l6 6-6 6',
  prev: 'M15 6l-6 6 6 6',
  close: 'M6 6l12 12M18 6L6 18',
};
export type IconName = keyof typeof ICONS;
export function Icon({ name, size = 22, tint = color.ink }: { name: IconName; size?: number; tint?: string }) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
      <Path d={ICONS[name]} stroke={tint} strokeWidth={1.9} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

export function IconButton({ name, label, onPress, disabled }: { name: IconName; label: string; onPress: () => void; disabled?: boolean }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} disabled={disabled} onPress={onPress} hitSlop={4}
      style={({ pressed }) => [s.iconButton, (pressed || disabled) && { opacity: 0.4 }]}>
      <Icon name={name} />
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

export function Field({ label, style, ...input }: { label: string } & TextInputProps) {
  const [focus, setFocus] = useState(false);
  return (
    <View style={{ gap: 8 }}>
      <T v="smallStrong">{label}</T>
      <TextInput {...input} accessibilityLabel={label} placeholderTextColor={color.muted}
        onFocus={(e) => { setFocus(true); input.onFocus?.(e); }} onBlur={(e) => { setFocus(false); input.onBlur?.(e); }}
        style={[s.input, focus && { borderColor: color.primary }, style]} />
    </View>
  );
}

export const Card = ({ tint, children, style }: { tint?: boolean; children: ReactNode; style?: StyleProp<ViewStyle> }) =>
  <View style={[s.card, tint && { backgroundColor: color.tint, borderColor: color.tint }, style]}>{children}</View>;

export const Problem = ({ text }: { text?: string }) => text ? <View accessibilityRole="alert" style={s.problem}><T v="small">{text}</T></View> : null;

// ---- screens ----

/** One phone-width column with an optional fixed footer. Wider screens keep it centred. */
export function Screen({ title, detail, back, footer, children, onBack }: { title?: string; detail?: string; back?: boolean; footer?: ReactNode; children?: ReactNode; onBack?: () => void }) {
  const inset = useSafeAreaInsets();
  return (
    <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={{ flex: 1, backgroundColor: color.page }}>
      <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={[s.column, { paddingTop: inset.top + (back ? 8 : 24), paddingBottom: 32 }]}>
        {back && <View style={{ marginLeft: -10 }}><IconButton name="back" label="Back" onPress={onBack ?? goBack} /></View>}
        {title ? (
          <View style={{ gap: 4, paddingTop: back ? 8 : 0, paddingBottom: 16 }}>
            <T v="title">{title}</T>
            {detail ? <T muted>{detail}</T> : null}
          </View>
        ) : null}
        {children}
      </ScrollView>
      {footer ? <View style={[s.column, { paddingTop: 12, paddingBottom: 16 + (back ? inset.bottom : 0), gap: 8 }]}>{footer}</View> : null}
    </KeyboardAvoidingView>
  );
}
export const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));

export function Sheet({ open, onClose, title, detail, children }: { open: boolean; onClose: () => void; title: string; detail?: string; children: ReactNode }) {
  const inset = useSafeAreaInsets();
  return (
    <Modal visible={open} transparent animationType={Platform.OS === 'web' ? 'none' : 'slide'} onRequestClose={onClose}>
      <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={{ flex: 1, justifyContent: 'flex-end' }}>
        <Pressable accessibilityLabel="Close" onPress={onClose} style={[StyleSheet.absoluteFill, { backgroundColor: color.shade }]} />
        <View style={[s.sheet, { maxHeight: '88%' }]}>
          <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={{ padding: 20, paddingTop: 28, paddingBottom: 28 + inset.bottom, gap: 20 }}>
            <View style={{ gap: 6 }}>
              <T v="title">{title}</T>
              {detail ? <T muted>{detail}</T> : null}
            </View>
            {children}
          </ScrollView>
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
  iconButton: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  button: { minHeight: 48, paddingHorizontal: 20, borderRadius: radius.control, borderWidth: 1, alignItems: 'center', justifyContent: 'center' },
  primary: { backgroundColor: color.primary, borderColor: color.primary },
  secondary: { backgroundColor: color.surface, borderColor: color.line },
  quiet: { backgroundColor: 'transparent', borderColor: 'transparent' },
  chip: { minHeight: 44, paddingHorizontal: 16, borderRadius: radius.control, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, alignItems: 'center', justifyContent: 'center' },
  chipOn: { backgroundColor: color.primary, borderColor: color.primary },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  option: { borderRadius: radius.card, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, paddingHorizontal: 16 },
  optionOn: { borderColor: color.primary, backgroundColor: color.tint },
  optionHead: { minHeight: 56, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  radio: { width: 20, height: 20, borderRadius: 10, borderWidth: 2, borderColor: color.muted, alignItems: 'center', justifyContent: 'center' },
  radioDot: { width: 10, height: 10, borderRadius: 5, backgroundColor: color.primary },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 16, borderBottomWidth: 1, borderBottomColor: color.line },
  input: { ...type.body, lineHeight: undefined, minHeight: 48, paddingHorizontal: 16, borderRadius: radius.control, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, color: color.ink },
  card: { borderRadius: radius.card, borderWidth: 1, borderColor: color.line, backgroundColor: color.surface, padding: 20 },
  problem: { borderRadius: radius.control, borderWidth: 1, borderColor: color.ink, backgroundColor: color.surface, padding: 12 },
  column: { width: '100%', maxWidth: 480, alignSelf: 'center', paddingHorizontal: 20 },
  sheet: { width: '100%', maxWidth: 480, alignSelf: 'center', backgroundColor: color.page, borderTopLeftRadius: radius.card, borderTopRightRadius: radius.card, overflow: 'hidden' },
});
