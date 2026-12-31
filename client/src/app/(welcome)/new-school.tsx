import { getCalendars } from 'expo-localization';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { useAction, useSession } from '@/lib/session';
import type { Session } from '@/lib/types';
import { Button, Field, Problem, Screen, useFieldOrder } from '@/ui';

export default function NewSchool() {
  const { signIn } = useSession();
  const [f, setF] = useState({ school: '', name: '', email: '', password: '', timezone: getCalendars()[0]?.timeZone ?? 'Asia/Kolkata' });
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));
  const go = useAction(() => api.post<Session>('/schools', f), signIn);
  const ready = !!(f.school && f.name && f.email && f.password);
  const order = useFieldOrder(4, () => { if (ready) go.run(undefined); });
  return (
    <Screen back title="Set up your school" detail="You'll be its admin, and get codes to invite teachers and students.">
      <View style={{ gap: 20 }}>
        <Field {...order(0)} label="School name" value={f.school} onChangeText={set('school')} />
        <Field {...order(1)} label="Time zone" value={f.timezone} onChangeText={set('timezone')} autoCapitalize="none" autoCorrect={false} />
        <Field {...order(2)} label="Your name" value={f.name} onChangeText={set('name')} autoComplete="name" />
        <Field {...order(3)} label="Email" value={f.email} onChangeText={set('email')} autoCapitalize="none" autoComplete="email" keyboardType="email-address" inputMode="email" />
        <Field {...order(4)} label="Password (at least 8 characters)" value={f.password} onChangeText={set('password')} secureTextEntry autoComplete="new-password" />
        <Problem text={go.error} />
        <Button title="Create school" onPress={() => go.run(undefined)} busy={go.busy} disabled={!ready} />
      </View>
    </Screen>
  );
}
