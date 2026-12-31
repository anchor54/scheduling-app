import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { useAction, useSession } from '@/lib/session';
import type { Invite, Session } from '@/lib/types';
import { Button, Chip, Chips, Field, Problem, Screen, T } from '@/ui';

export default function Join() {
  const { signIn } = useSession();
  const [code, setCode] = useState('');
  const [invite, setInvite] = useState<Invite | null>(null);
  const [f, setF] = useState({ name: '', email: '', phone: '', password: '', instrument: '' });
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));
  const find = useAction(() => api.get<Invite>(`/invites/${encodeURIComponent(code.trim())}`), setInvite);
  const join = useAction(() => api.post<Session>('/join', { ...f, code }), signIn);

  if (!invite) {
    return (
      <Screen back title="Join your school" detail="Your school can give you its code.">
        <View style={{ gap: 20 }}>
          <Field label="School code" value={code} onChangeText={setCode} autoCapitalize="characters" autoCorrect={false} onSubmitEditing={() => find.run(undefined)} />
          <Problem text={find.error} />
          <Button title="Continue" onPress={() => find.run(undefined)} busy={find.busy} disabled={!code.trim()} />
        </View>
      </Screen>
    );
  }
  const student = invite.role === 'student';
  const pick = student && invite.instruments.length > 0;
  return (
    <Screen back onBack={() => setInvite(null)} title={`Join ${invite.school}`} detail={student ? 'As a student' : 'As a teacher'}>
      <View style={{ gap: 20 }}>
        <Field label="Name" value={f.name} onChangeText={set('name')} autoComplete="name" />
        {pick ? (
          <View style={{ gap: 8 }}>
            <T v="smallStrong">Instrument</T>
            <Chips>{invite.instruments.map((x) => <Chip key={x} label={x} on={f.instrument === x} onPress={() => set('instrument')(x)} />)}</Chips>
          </View>
        ) : <Field label={student ? 'Instrument' : 'What you teach'} value={f.instrument} onChangeText={set('instrument')} placeholder={student ? undefined : 'Guitar, Ukulele'} />}
        <Field label="Phone" value={f.phone} onChangeText={set('phone')} autoComplete="tel" keyboardType="phone-pad" inputMode="tel" />
        <Field label="Email" value={f.email} onChangeText={set('email')} autoCapitalize="none" autoComplete="email" keyboardType="email-address" inputMode="email" />
        <Field label="Password (at least 8 characters)" value={f.password} onChangeText={set('password')} secureTextEntry autoComplete="new-password" />
        <Problem text={join.error} />
        <Button title="Create account" onPress={() => join.run(undefined)} busy={join.busy} disabled={!f.name || !f.instrument || !f.email || !f.password} />
      </View>
    </Screen>
  );
}
