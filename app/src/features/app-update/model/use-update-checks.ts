import * as Updates from 'expo-updates';
import { useEffect } from 'react';
import { AppState } from 'react-native';
import { lookForRelease } from './use-app-update';

const CHECK_EVERY_MS = 15 * 60_000;

async function fetchUpdate(): Promise<void> {
  if (!Updates.isEnabled) {
    return;
  }
  if ((await Updates.checkForUpdateAsync()).isAvailable) {
    await Updates.fetchUpdateAsync();
  }
}

export async function lookForUpdates(): Promise<void> {
  await Promise.all([fetchUpdate(), lookForRelease()]);
}

export function useUpdateChecks(active: boolean): void {
  useEffect(() => {
    if (!active) {
      return;
    }
    let checkedAt = Date.now();
    lookForRelease().catch(() => undefined);
    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'active' && Date.now() - checkedAt > CHECK_EVERY_MS) {
        checkedAt = Date.now();
        lookForUpdates().catch(() => undefined);
      }
    });
    return () => subscription.remove();
  }, [active]);
}
