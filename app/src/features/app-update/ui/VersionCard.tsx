import { nativeApplicationVersion } from 'expo-application';
import { createdAt } from 'expo-updates';
import { useState } from 'react';
import { Button, Card, Text } from '@/shared/ui';
import { useAppUpdate } from '../model/use-app-update';
import { lookForUpdates } from '../model/use-update-checks';

type Search = 'idle' | 'searching' | 'done' | 'failed';

const ANSWERS: Record<Search, string | null> = {
  idle: null,
  searching: null,
  done: 'Você já tem a versão mais nova.',
  failed: 'Não consegui falar com o servidor.',
};

const pad = (value: number) => String(value).padStart(2, '0');

const momentOf = (date: Date) =>
  `${pad(date.getDate())}/${pad(date.getMonth() + 1)} às ${pad(date.getHours())}:${pad(date.getMinutes())}`;

export function VersionCard() {
  const [search, setSearch] = useState<Search>('idle');
  const { release, readyToReload } = useAppUpdate();
  if (release || readyToReload) {
    return null;
  }
  const look = () => {
    setSearch('searching');
    lookForUpdates().then(
      () => setSearch('done'),
      () => setSearch('failed'),
    );
  };
  return (
    <Card>
      <Text variant="heading" accessibilityRole="header">
        {`Versão ${nativeApplicationVersion}`}
      </Text>
      {createdAt && (
        <Text tone="mutedForeground">
          {`Atualizado em ${momentOf(createdAt)}`}
        </Text>
      )}
      {ANSWERS[search] && (
        <Text tone="mutedForeground" accessibilityLiveRegion="polite">
          {ANSWERS[search]}
        </Text>
      )}
      <Button
        variant="secondary"
        loading={search === 'searching'}
        onPress={look}
      >
        Procurar atualização
      </Button>
    </Card>
  );
}
