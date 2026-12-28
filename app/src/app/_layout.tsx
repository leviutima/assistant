import { SplashScreen, Stack } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { useEffect } from 'react';
import { conversation } from '@/entities/conversation';
import { useUpdateChecks } from '@/features/app-update';
import { session, useSession } from '@/shared/session';
import { useTheme } from '@/shared/ui';

void SplashScreen.preventAutoHideAsync();
void session.restore();

export default function RootLayout() {
  const { status } = useSession();
  const { background } = useTheme();
  useUpdateChecks(status === 'signed-in');

  useEffect(() => {
    if (status !== 'loading') {
      SplashScreen.hide();
    }
    if (status === 'signed-out') {
      conversation.reset();
    }
  }, [status]);

  if (status === 'loading') {
    return null;
  }
  return (
    <>
      <StatusBar style="light" />
      <Stack
        screenOptions={{
          headerShown: false,
          animation: 'fade',
          contentStyle: { backgroundColor: background },
        }}
      >
        <Stack.Protected guard={status === 'signed-in'}>
          <Stack.Screen name="index" />
          <Stack.Screen name="history" />
          <Stack.Screen name="settings" />
        </Stack.Protected>
        <Stack.Protected guard={status === 'signed-out'}>
          <Stack.Screen name="sign-in" />
        </Stack.Protected>
      </Stack>
    </>
  );
}
