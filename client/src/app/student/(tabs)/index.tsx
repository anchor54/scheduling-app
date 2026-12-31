import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { Pressable, View } from 'react-native';
import { api } from '@/lib/api';
import { count, creditLine, first, list, time, weekTime } from '@/lib/format';
import { useMe } from '@/lib/session';
import { color, space } from '@/lib/theme';
import type { ClassView, Home } from '@/lib/types';
import { Button, Card, Icon, Load, Screen, T } from '@/ui';
import { classTitle, Notices } from '@/ui/shared';

export default function HomeScreen() {
  const me = useMe();
  const home = useQuery({ queryKey: ['home'], queryFn: () => api.get<Home>('/home') });
  return (
    <Screen refresh title={me.name} detail="Home">
      <Load query={home}>{(h) => (
        <View style={{ gap: space.section }}>
          <Notices items={h.notices} />
          {h.next && <Next c={h.next} />}
          {h.credits.length > 0 && (
            <Card tint style={{ gap: 16 }}>
              <View style={{ gap: 4 }}>
                <T v="heading">{count(h.credits.length, 'make-up credit')}</T>
                <T>{creditLine(h.credits)}</T>
              </View>
              <Button title="Book a make-up" onPress={() => router.push('/student/pick?mode=makeup')} />
            </Card>
          )}
          {!h.weekly && (
            <Card style={{ gap: 16 }}>
              <View style={{ gap: 4 }}>
                <T v="heading">Choose a weekly time</T>
                <T muted>{h.canDemo ? 'Find a teacher, and try a demo class first if you like.' : 'Pick a teacher and a time that repeats every week.'}</T>
              </View>
              <Button look={h.credits.length ? 'secondary' : 'primary'} title="See teachers" onPress={() => router.push('/student/teachers')} />
            </Card>
          )}
          {!h.next && h.weekly && (
            <Card style={{ gap: 4 }}>
              <T v="heading">{weekTime(h.weekly)}</T>
              <T muted>Your weekly class with {h.weekly.teacher.name}. Nothing is booked yet.</T>
            </Card>
          )}
        </View>
      )}</Load>
    </Screen>
  );
}

function Next({ c }: { c: ClassView }) {
  const me = useMe();
  const others = c.attendees.filter((a) => !a.studentId).map((a) => first(a.name));
  const detail = [c.room, others.length ? `with ${others.length > 3 ? `${others.length} others` : list(others)}` : ''].filter(Boolean).join(', ');
  return (
    <View style={{ gap: space.m }}>
      <T v="heading">Next class</T>
      <Pressable accessibilityRole="button" onPress={() => router.push(`/student/class/${c.bookingId}`)}>
        <Card style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
          <View style={{ flex: 1, gap: space.s }}>
            <T v="heading">{c.day === me.today ? `Today, ${time(c.start)}` : classTitle(c)}</T>
            <View>
              <T>{c.instrument}{c.kind === 'demo' ? ' demo' : ''} with {c.teacher.name}</T>
              {detail ? <T muted>{detail}</T> : null}
            </View>
          </View>
          <Icon name="next" size={18} tint={color.muted} />
        </Card>
      </Pressable>
    </View>
  );
}
