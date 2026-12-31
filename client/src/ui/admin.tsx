import { router, usePathname } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { Platform, Pressable, ScrollView, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { api } from '@/lib/api';
import { useAction, useMe } from '@/lib/session';
import { color, control, radius, space } from '@/lib/theme';
import { Button, Field, IconButton, Problem, s, Sheet, T, useRefresh } from '.';
import { SignOut } from './shared';

export const useWide = () => useWindowDimensions().width >= 900;

const LINKS = [['Schedule', '/admin'], ['Students', '/admin/students'], ['Teachers', '/admin/teachers']] as const;

/** Side navigation on a computer, a row of links on a phone. */
export function AdminFrame({ children }: { children: ReactNode }) {
  const wide = useWide();
  const me = useMe();
  const [leaving, setLeaving] = useState(false);
  const signOut = () => setLeaving(true);
  const goodbye = <SignOut open={leaving} onClose={() => setLeaving(false)} />;
  const path = usePathname();
  const inset = useSafeAreaInsets();
  const links = LINKS.map(([title, href]) => {
    const on = href === '/admin' ? path === href : path.startsWith(href);
    return (
      <Pressable key={href} accessibilityRole="link" accessibilityState={{ selected: on }} onPress={() => router.navigate(href)}
        style={{ minHeight: control, justifyContent: 'center', paddingHorizontal: 12, borderRadius: radius.control, backgroundColor: on ? color.tint : undefined }}>
        <T v={on ? 'strong' : 'body'}>{title}</T>
      </Pressable>
    );
  });
  if (wide) {
    return (
      <View style={{ flex: 1, flexDirection: 'row', backgroundColor: color.page }}>
        <View style={{ width: 208, backgroundColor: color.surface, borderRightWidth: 1, borderRightColor: color.line, paddingHorizontal: 12, paddingVertical: 24, gap: 4 }}>
          <T v="heading" style={{ paddingHorizontal: 12, paddingBottom: 24 }}>{me.school.name}</T>
          {links}
          <View style={{ flex: 1 }} />
          <Pressable accessibilityRole="button" onPress={signOut} style={{ minHeight: control, justifyContent: 'center', paddingHorizontal: 12 }}><T muted>Sign out</T></Pressable>
        </View>
        <View style={{ flex: 1 }}>{children}</View>
        {goodbye}
      </View>
    );
  }
  return (
    <View style={{ flex: 1, backgroundColor: color.page, paddingTop: inset.top }}>
      <View style={{ flexDirection: 'row', gap: 4, padding: 8, backgroundColor: color.surface, borderBottomWidth: 1, borderBottomColor: color.line, alignItems: 'center' }}>
        {links}
        <View style={{ flex: 1 }} />
        <Pressable accessibilityRole="button" onPress={signOut} style={{ minHeight: control, justifyContent: 'center', paddingHorizontal: 8 }}><T v="small" muted>Sign out</T></Pressable>
      </View>
      <View style={{ flex: 1 }}>{children}</View>
      {goodbye}
    </View>
  );
}

export function Page({ title, detail, back, actions, children }: { title: string; detail?: string; back?: () => void; actions?: ReactNode; children: ReactNode }) {
  const wide = useWide();
  const refresher = useRefresh();
  const { bottom } = useSafeAreaInsets();
  return (
    <ScrollView refreshControl={refresher} keyboardShouldPersistTaps="handled" contentContainerStyle={{ padding: wide ? space.section : space.card, paddingTop: space.xl, paddingBottom: space.section + bottom, gap: space.xl }}>
      <View style={{ flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 8, minHeight: 48 }}>
        {back && <View style={s.edgeIcon}><IconButton name="back" label="Back" onPress={back} /></View>}
        <View style={{ flexGrow: 1, gap: space.xs }}>
          <T v="title">{title}</T>
          {detail ? <T muted>{detail}</T> : null}
        </View>
        {actions}
      </View>
      {children}
    </ScrollView>
  );
}

export function InviteSheet({ role, code, open, onClose }: { role: 'student' | 'teacher'; code?: string; open: boolean; onClose: () => void }) {
  return (
    <Sheet open={open} onClose={onClose} title={`Add a ${role}`} detail={`Give them this code. They choose “Join with a school code” in the app and set up their own account.`} footer={<Button title="Done" onPress={onClose} />}>
      <View style={{ backgroundColor: color.surface, borderWidth: 1, borderColor: color.line, borderRadius: radius.card, padding: space.card }}><T v="title" center style={{ letterSpacing: 4 }}>{code ?? ''}</T></View>
      {role === 'teacher' && <T v="small" muted>Only share this one with teachers. It lets anyone join as a teacher.</T>}
    </Sheet>
  );
}

type Person = { id: number; name: string; email: string; phone: string; instrument: string; room?: string; capacity?: number };
export function EditPerson({ person, role, onClose }: { person: Person; role: 'student' | 'teacher'; onClose: () => void }) {
  const teacher = role === 'teacher';
  const [f, setF] = useState({ name: person.name, instrument: person.instrument, phone: person.phone, email: person.email, room: person.room ?? '', capacity: String(person.capacity ?? 1) });
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));
  const go = useAction(() => {
    const { room, capacity, ...rest } = f;
    return api.patch(`/admin/${role}s/${person.id}`, teacher ? { ...rest, room, capacity: parseInt(capacity, 10) || 0 } : rest);
  }, onClose);
  return (
    <Sheet open onClose={onClose} title="Edit details" footer={<><Problem text={go.error} /><Button title="Save changes" busy={go.busy} onPress={() => go.run(undefined)} /></>}>
      <Field label="Name" value={f.name} onChangeText={set('name')} />
      <Field label={teacher ? 'Teaches' : 'Instrument'} value={f.instrument} onChangeText={set('instrument')} />
      <Field label="Phone" value={f.phone} onChangeText={set('phone')} keyboardType="phone-pad" />
      <Field label="Email" value={f.email} onChangeText={set('email')} autoCapitalize="none" keyboardType="email-address" />
      {teacher && <Field label="Room" value={f.room} onChangeText={set('room')} />}
      {teacher && <Field label="Students in one class" value={f.capacity} onChangeText={set('capacity')} keyboardType="number-pad" inputMode="numeric" />}
    </Sheet>
  );
}

export const tableRow = (last: boolean) => ({ flexDirection: 'row' as const, alignItems: 'center' as const, gap: 16, paddingVertical: 16, borderBottomWidth: last ? 0 : 1, borderBottomColor: color.line });
export const hover = Platform.OS === 'web' ? ({ cursor: 'pointer' } as const) : {};
