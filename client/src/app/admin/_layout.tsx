import { Redirect, Slot } from 'expo-router';
import { useSession } from '@/lib/session';
import { AdminFrame } from '@/ui/admin';

export default function Layout() {
  if (useSession().me?.role !== 'admin') return <Redirect href="/" />;
  return <AdminFrame><Slot /></AdminFrame>;
}
