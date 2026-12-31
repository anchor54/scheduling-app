import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { api } from '@/lib/api';
import { weekTime } from '@/lib/format';
import { useMe, useSession } from '@/lib/session';
import type { Home } from '@/lib/types';
import { Button, Card, Load, Row, Screen, Sheet, T } from '@/ui';
import { DeleteAccount, DetailsForm } from '@/ui/shared';

export default function Account() {
  const me = useMe();
  const { signOut } = useSession();
  const [open, setOpen] = useState<'details' | 'delete' | null>(null);
  const home = useQuery({ queryKey: ['home'], queryFn: () => api.get<Home>('/home') });
  return (
    <Screen title={me.name}>
      <View style={{ gap: 24 }}>
        <Load query={home}>{(h) => h.weekly ? (
          <Card style={{ gap: 20 }}>
            <View style={{ gap: 4 }}>
              <T v="heading">{weekTime(h.weekly)}</T>
              <T muted>{h.weekly.instrument} with {h.weekly.teacher.name}</T>
            </View>
            <View style={{ flexDirection: 'row', gap: 8 }}>
              <Button look="secondary" title="Change time" style={{ flex: 1, paddingHorizontal: 8 }} onPress={() => router.push(`/student/teacher/${h.weekly!.teacher.id}`)} />
              <Button look="secondary" title="Change teacher" style={{ flex: 1, paddingHorizontal: 8 }} onPress={() => router.push('/student/teachers')} />
            </View>
          </Card>
        ) : <Card style={{ gap: 16 }}><T v="heading">No weekly class yet</T><Button title="See teachers" onPress={() => router.push('/student/teachers')} /></Card>}</Load>
        <View>
          <Row title="Your details" detail="Name, phone and email" onPress={() => setOpen('details')} />
          <Row title="Sign out" onPress={signOut} />
          <Row title="Delete account" onPress={() => setOpen('delete')} last />
        </View>
      </View>
      <Sheet open={open === 'details'} onClose={() => setOpen(null)} title="Your details"><DetailsForm onDone={() => setOpen(null)} /></Sheet>
      <DeleteAccount open={open === 'delete'} onClose={() => setOpen(null)} detail="Your weekly class and any booked classes will be cancelled, and unused credits will be lost. This can't be undone." />
    </Screen>
  );
}
