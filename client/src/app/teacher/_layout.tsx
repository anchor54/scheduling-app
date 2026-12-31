import { Redirect, Stack } from 'expo-router';
import { useSession } from '@/lib/session';
import { color } from '@/lib/theme';

export default function Layout() {
  if (useSession().me?.role !== 'teacher') return <Redirect href="/" />;
  return <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: color.page } }} />;
}
