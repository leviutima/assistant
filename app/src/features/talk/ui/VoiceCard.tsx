import { useState } from 'react';
import { StyleSheet, Switch, View } from 'react-native';
import { Card, Text, useTheme } from '@/shared/ui';
import { isMuted, setMuted } from '../api/talk';

export function VoiceCard() {
  const theme = useTheme();
  const [aloud, setAloud] = useState(() => !isMuted());
  const change = (value: boolean) => {
    setAloud(value);
    setMuted(!value);
  };
  return (
    <Card>
      <View style={styles.row}>
        <View style={styles.words}>
          <Text variant="heading">Responder em voz alta</Text>
          <Text tone="mutedForeground">
            Quando você fala comigo. Se você escrever, respondo só por escrito.
          </Text>
        </View>
        <Switch
          accessibilityLabel="Responder em voz alta"
          value={aloud}
          onValueChange={change}
          trackColor={{ false: theme.border, true: theme.mutedForeground }}
          thumbColor={theme.foreground}
        />
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  words: { flex: 1 },
});
