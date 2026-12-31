import { getCalendars } from 'expo-localization';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { useAction, useSession } from '@/lib/session';
import type { Session } from '@/lib/types';
import { Button, Field, Problem, Screen } from '@/ui';

export default function NewSchool() {
  const { signIn } = useSession();
  const [f, setF] = useState({ school: '', name: '', email: '', password: '', timezone: getCalendars()[0]?.timeZone ?? 'Asia/Kolkata' });
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));
  const go = useAction(() => api.post<Session>('/schools', f), signIn);
  return (
    <Screen back title="Set up your school" detail="You'll be its admin, and get codes to invite teachers and students.">
      <View style={{ gap: 20 }}>
        <Field label="School name" value={f.school} onChangeText={set('school')} />
        <Field label="Time zone" value={f.timezone} onChangeText={set('timezone')} autoCapitalize="none" autoCorrect={false} />
        <Field label="Your name" value={f.name} onChangeText={set('name')} autoComplete="name" />
        <Field label="Email" value={f.email} onChangeText={set('email')} autoCapitalize="none" autoComplete="email" keyboardType="email-address" inputMode="email" />
        <Field label="Password (at least 8 characters)" value={f.password} onChangeText={set('password')} secureTextEntry autoComplete="new-password" />
        <Problem text={go.error} />
        <Button title="Create school" onPress={() => go.run(undefined)} busy={go.busy} disabled={!f.school || !f.name || !f.email || !f.password} />
      </View>
    </Screen>
  );
}
