import { router, usePathname } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { Platform, Pressable, ScrollView, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { api } from '@/lib/api';
import { useAction, useMe, useSession } from '@/lib/session';
import { color, radius } from '@/lib/theme';
import { Button, Field, IconButton, Problem, Sheet, T } from '.';

export const useWide = () => useWindowDimensions().width >= 900;

const LINKS = [['Schedule', '/admin'], ['Students', '/admin/students'], ['Teachers', '/admin/teachers']] as const;

/** Side navigation on a computer, a row of links on a phone. */
export function AdminFrame({ children }: { children: ReactNode }) {
  const wide = useWide();
  const me = useMe();
  const { signOut } = useSession();
  const path = usePathname();
  const inset = useSafeAreaInsets();
  const links = LINKS.map(([title, href]) => {
    const on = href === '/admin' ? path === href : path.startsWith(href);
    return (
      <Pressable key={href} accessibilityRole="link" accessibilityState={{ selected: on }} onPress={() => router.navigate(href)}
        style={{ minHeight: 44, justifyContent: 'center', paddingHorizontal: 12, borderRadius: radius.control, backgroundColor: on ? color.tint : undefined }}>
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
          <Pressable accessibilityRole="button" onPress={signOut} style={{ minHeight: 44, justifyContent: 'center', paddingHorizontal: 12 }}><T muted>Sign out</T></Pressable>
        </View>
        <View style={{ flex: 1 }}>{children}</View>
      </View>
    );
  }
  return (
    <View style={{ flex: 1, backgroundColor: color.page, paddingTop: inset.top }}>
      <View style={{ flexDirection: 'row', gap: 4, padding: 8, backgroundColor: color.surface, borderBottomWidth: 1, borderBottomColor: color.line, alignItems: 'center' }}>
        {links}
        <View style={{ flex: 1 }} />
        <Pressable accessibilityRole="button" onPress={signOut} style={{ minHeight: 44, justifyContent: 'center', paddingHorizontal: 8 }}><T v="small" muted>Sign out</T></Pressable>
      </View>
      <View style={{ flex: 1 }}>{children}</View>
    </View>
  );
}

export function Page({ title, back, actions, children }: { title: string; back?: () => void; actions?: ReactNode; children: ReactNode }) {
  const wide = useWide();
  return (
    <ScrollView contentContainerStyle={{ padding: wide ? 32 : 20, paddingTop: 24, gap: 24 }}>
      <View style={{ flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 8, minHeight: 48 }}>
        {back && <View style={{ marginLeft: -10 }}><IconButton name="back" label="Back" onPress={back} /></View>}
        <T v="title" style={{ flexGrow: 1 }}>{title}</T>
        {actions}
      </View>
      {children}
    </ScrollView>
  );
}

export function InviteSheet({ role, code, open, onClose }: { role: 'student' | 'teacher'; code?: string; open: boolean; onClose: () => void }) {
  return (
    <Sheet open={open} onClose={onClose} title={`Add a ${role}`} detail={`Give them this code. They choose “Join with a school code” in the app and set up their own account.`}>
      <View style={{ backgroundColor: color.surface, borderWidth: 1, borderColor: color.line, borderRadius: radius.card, padding: 24 }}><T v="title" center style={{ letterSpacing: 4 }}>{code ?? ''}</T></View>
      {role === 'teacher' && <T v="small" muted>Only share this one with teachers. It lets anyone join as a teacher.</T>}
      <Button title="Done" onPress={onClose} />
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
    <Sheet open onClose={onClose} title="Edit details">
      <Field label="Name" value={f.name} onChangeText={set('name')} />
      <Field label={teacher ? 'Teaches' : 'Instrument'} value={f.instrument} onChangeText={set('instrument')} />
      <Field label="Phone" value={f.phone} onChangeText={set('phone')} keyboardType="phone-pad" />
      <Field label="Email" value={f.email} onChangeText={set('email')} autoCapitalize="none" keyboardType="email-address" />
      {teacher && <Field label="Room" value={f.room} onChangeText={set('room')} />}
      {teacher && <Field label="Students in one class" value={f.capacity} onChangeText={set('capacity')} keyboardType="number-pad" inputMode="numeric" />}
      <Problem text={go.error} />
      <Button title="Save changes" busy={go.busy} onPress={() => go.run(undefined)} />
    </Sheet>
  );
}

export const tableRow = (last: boolean) => ({ flexDirection: 'row' as const, alignItems: 'center' as const, gap: 16, paddingVertical: 16, borderBottomWidth: last ? 0 : 1, borderBottomColor: color.line });
export const hover = Platform.OS === 'web' ? ({ cursor: 'pointer' } as const) : {};
