import { nativeBuildVersion } from 'expo-application';
import * as Updates from 'expo-updates';
import { useSyncExternalStore } from 'react';
import { assistant } from '@/shared/api';
import { apkFiles } from '../api/apk-files';
import { ApkInstaller } from './apk-installer';
import { newerRelease, releaseAnswerSchema, type Release } from './release';

const installer = new ApkInstaller(apkFiles);
const listeners = new Set<() => void>();
let latest: Release | null = null;

const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

export async function lookForRelease(): Promise<void> {
  const answer = await assistant.get('/app/release', releaseAnswerSchema);
  latest = answer.release;
  listeners.forEach((listener) => listener());
}

export function useAppUpdate() {
  const { isUpdatePending } = Updates.useUpdates();
  const release = useSyncExternalStore(subscribe, () => latest);
  return {
    release: newerRelease(release, nativeBuildVersion),
    install: useSyncExternalStore(installer.subscribe, installer.snapshot),
    startInstall: (chosen: Release) => installer.install(chosen),
    readyToReload: isUpdatePending,
  };
}
