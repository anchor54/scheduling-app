import { Figtree_400Regular } from '@expo-google-fonts/figtree/400Regular';
import { Figtree_600SemiBold } from '@expo-google-fonts/figtree/600SemiBold';
import { focusManager, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useFonts } from 'expo-font';
import { Stack } from 'expo-router';
import * as SplashScreen from 'expo-splash-screen';
import { StatusBar } from 'expo-status-bar';
import { useEffect } from 'react';
import { AppState, Platform } from 'react-native';
import { ApiError } from '@/lib/api';
import { SessionProvider, useSession } from '@/lib/session';
import { color } from '@/lib/theme';

void SplashScreen.preventAutoHideAsync();

const queries = new QueryClient({
  defaultOptions: { queries: { staleTime: 15_000, retry: (n, e) => n < 2 && e instanceof ApiError && e.status === 0 } },
});

export default function Root() {
  // Coming back to the app refreshes what's on screen, as it does in a browser tab.
  useEffect(() => {
    if (Platform.OS === 'web') return;
    const sub = AppState.addEventListener('change', (x) => focusManager.setFocused(x === 'active'));
    return () => sub.remove();
  }, []);
  return (
    <QueryClientProvider client={queries}>
      <SessionProvider><Screens /></SessionProvider>
    </QueryClientProvider>
  );
}

function Screens() {
  const [fonts, fontError] = useFonts({ Figtree_400Regular, Figtree_600SemiBold });
  const { ready } = useSession();
  const show = ready && (fonts || !!fontError);
  useEffect(() => { if (show) void SplashScreen.hideAsync(); }, [show]);
  if (!show) return null;
  return (
    <>
      <StatusBar style="dark" />
      <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: color.page } }} />
    </>
  );
}
