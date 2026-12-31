import { Redirect } from 'expo-router';
import { useSession } from '@/lib/session';

/** Sends people to the right place: signing in, or the home of their account. */
export default function Index() {
  const { me } = useSession();
  if (!me) return <Redirect href="/sign-in" />;
  return <Redirect href={me.role === 'admin' ? '/admin' : me.role === 'teacher' ? '/teacher' : '/student'} />;
}
