import { Tabs } from 'expo-router/js-tabs';
import { useState } from 'react';
import { View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { api } from '@/lib/api';
import { shortDay, time } from '@/lib/format';
import { useAction, useMe, useSession } from '@/lib/session';
import { color, space, type } from '@/lib/theme';
import type { ClassView, Me, Notice } from '@/lib/types';
import { Button, Card, Field, Icon, IconButton, Problem, Sheet, T, type IconName } from '.';

export const useTabOptions = () => {
  const { bottom } = useSafeAreaInsets();
  return { ...tabOptions, tabBarStyle: { ...tabOptions.tabBarStyle, height: 72 + bottom, paddingTop: space.s, paddingBottom: space.s + bottom } };
};
const tabOptions = {
  headerShown: false,
  tabBarActiveTintColor: color.ink,
  tabBarInactiveTintColor: color.muted,
  tabBarStyle: { backgroundColor: color.surface, borderTopColor: color.line },
  tabBarLabelStyle: type.caption,
  tabBarLabelPosition: 'below-icon' as const,
};
export const tab = (title: string, icon: IconName) => ({
  title, tabBarIcon: ({ color: tint }: { color: unknown }) => <Icon name={icon} size={24} tint={String(tint)} />,
});
export { Tabs };

/** The newest message, one at a time. Closing it shows the next. */
export function Notices({ items }: { items: Notice[] }) {
  const read = useAction((id: number) => api.post(`/notices/${id}/read`));
  const n = items[0];
  if (!n) return null;
  return (
    <Card style={{ flexDirection: 'row', paddingRight: space.s, paddingVertical: space.m, gap: space.xs }}>
      <View style={{ flex: 1, paddingVertical: space.s, gap: space.xs }}>
        <T v="strong">{n.title}</T>
        <T v="small" muted>{n.body}</T>
      </View>
      <IconButton name="close" label="Close message" disabled={read.busy} onPress={() => read.run(n.id)} />
    </Card>
  );
}

export const classTitle = (c: ClassView) => `${shortDay(c.day)}, ${time(c.start)}`;
export const KIND = { weekly: '', makeup: ', make-up class', extra: ', extra class', demo: ', demo class' };
export const classWho = (c: ClassView) => c.attendees.length === 1 ? c.attendees[0].name + KIND[c.attendees[0].kind] : `Group of ${c.attendees.length}`;
export const classDetail = (c: ClassView) => [c.instrument, c.room, c.length === 60 ? 'one hour' : `${c.length} minutes`].filter(Boolean).join(', ');

export function DetailsForm({ onDone }: { onDone?: () => void }) {
  const me = useMe();
  const { setMe } = useSession();
  const [f, setF] = useState({ name: me.name, instrument: me.instrument, phone: me.phone, email: me.email });
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));
  const changed = (Object.keys(f) as (keyof typeof f)[]).some((k) => f[k] !== me[k]);
  const go = useAction(() => api.patch<Me>('/me', f), (m) => { setMe(m); onDone?.(); });
  return (
    <View style={{ gap: 20 }}>
      <Field label="Name" value={f.name} onChangeText={set('name')} autoComplete="name" />
      {me.role !== 'admin' && <Field label={me.role === 'teacher' ? 'Teaches' : 'Instrument'} value={f.instrument} onChangeText={set('instrument')} />}
      <Field label="Phone" value={f.phone} onChangeText={set('phone')} autoComplete="tel" keyboardType="phone-pad" inputMode="tel" />
      <Field label="Email" value={f.email} onChangeText={set('email')} autoCapitalize="none" autoComplete="email" keyboardType="email-address" inputMode="email" />
      <Problem text={go.error} />
      <Button title="Save changes" onPress={() => go.run(undefined)} busy={go.busy} disabled={!changed} />
    </View>
  );
}

export function DeleteAccount({ open, onClose, detail }: { open: boolean; onClose: () => void; detail: string }) {
  const { signOut } = useSession();
  const go = useAction(() => api.delete('/me'), signOut);
  return (
    <Sheet open={open} onClose={onClose} title="Delete your account?" detail={detail}
      footer={<>
        <Problem text={go.error} />
        <Button title="Keep account" onPress={onClose} />
        <Button look="secondary" title="Delete account" onPress={() => go.run(undefined)} busy={go.busy} />
      </>} />
  );
}

export function SignOut({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { signOut } = useSession();
  return (
    <Sheet open={open} onClose={onClose} title="Sign out?" detail="You'll need your email and password to sign in again."
      footer={<><Button title="Sign out" onPress={signOut} /><Button look="quiet" title="Stay signed in" onPress={onClose} /></>} />
  );
}
