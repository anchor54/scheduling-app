import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { useAction, useSession } from '@/lib/session';
import type { Session } from '@/lib/types';
import { Button, Field, Problem, Screen, useFieldOrder } from '@/ui';

export default function SignIn() {
  const { signIn } = useSession();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const go = useAction(() => api.post<Session>('/login', { email, password }), signIn);
  const submit = () => { if (email && password) go.run(undefined); };
  const order = useFieldOrder(1, submit);
  return (
    <Screen title="Sign in" detail="Your classes, teacher and school in one place.">
      <View style={{ gap: 20 }}>
        <Field {...order(0)} label="Email" value={email} onChangeText={setEmail} autoCapitalize="none" autoComplete="email" keyboardType="email-address" inputMode="email" />
        <Field {...order(1)} label="Password" value={password} onChangeText={setPassword} secureTextEntry autoComplete="current-password" />
        <Problem text={go.error} />
        <Button title="Sign in" onPress={submit} busy={go.busy} disabled={!email || !password} />
        <View style={{ gap: 8 }}>
          <Button look="secondary" title="Join with a school code" onPress={() => router.push('/join')} />
          <Button look="quiet" title="Set up a new school" onPress={() => router.push('/new-school')} />
        </View>
      </View>
    </Screen>
  );
}
