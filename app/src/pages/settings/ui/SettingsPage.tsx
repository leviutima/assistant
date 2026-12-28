import { useEffect, useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  conversation,
  forgetPhrase,
  learnedPhrases,
  type LearnedPhrase,
} from '@/entities/conversation';
import { UpdateNotice, VersionCard } from '@/features/app-update';
import { VoiceCard } from '@/features/talk';
import { session, useSession } from '@/shared/session';
import {
  Alert,
  Button,
  Card,
  CloseIcon,
  Dialog,
  IconButton,
  Page,
  Text,
  useTheme,
} from '@/shared/ui';

export function SettingsPage() {
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const { username } = useSession();
  const [phrases, setPhrases] = useState<LearnedPhrase[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [erasing, setErasing] = useState(false);

  const attempt = async (work: () => Promise<void>) => {
    try {
      await work();
      setFailed(false);
    } catch {
      setFailed(true);
    }
  };

  useEffect(() => {
    learnedPhrases().then(setPhrases, () => setFailed(true));
  }, []);

  const forget = (id: string) =>
    attempt(async () => {
      await forgetPhrase(id);
      setPhrases(
        (current) => current?.filter((item) => item.id !== id) ?? null,
      );
    });

  return (
    <Page title="Ajustes">
      <ScrollView
        contentContainerStyle={[
          styles.content,
          { paddingBottom: insets.bottom + 24 },
        ]}
      >
        {failed && (
          <Alert tone="error" title="Não consegui falar com o servidor">
            Confira se o Tailscale está ligado e tente de novo.
          </Alert>
        )}
        <UpdateNotice />
        <VoiceCard />
        <Card>
          <View>
            <Text variant="heading" accessibilityRole="header">
              Frases que aprendi com você
            </Text>
            <Text tone="mutedForeground">
              Aprendo quando você escolhe uma das opções.
            </Text>
          </View>
          {phrases === null && !failed && (
            <ActivityIndicator
              accessibilityLabel="Carregando"
              color={theme.mutedForeground}
            />
          )}
          {phrases?.length === 0 && (
            <Text tone="mutedForeground">Nenhuma ainda.</Text>
          )}
          {phrases?.map(({ id, phrase }) => (
            <View key={id} style={styles.phrase}>
              <Text style={styles.grow}>{phrase}</Text>
              <IconButton
                icon={CloseIcon}
                label={`Esquecer ${phrase}`}
                onPress={() => void forget(id)}
              />
            </View>
          ))}
        </Card>
        <Card>
          <View>
            <Text variant="heading" accessibilityRole="header">
              Conta
            </Text>
            <Text tone="mutedForeground">{username}</Text>
          </View>
          <Button variant="secondary" onPress={() => setErasing(true)}>
            Apagar a conversa
          </Button>
          <Button variant="secondary" onPress={() => void session.signOut()}>
            Sair
          </Button>
        </Card>
        <VersionCard />
      </ScrollView>
      <Dialog
        open={erasing}
        title="Apagar a conversa?"
        description="As mensagens somem do servidor e não voltam. As frases que ele aprendeu continuam."
        onClose={() => setErasing(false)}
      >
        <Button
          onPress={() => {
            setErasing(false);
            void attempt(() => conversation.erase());
          }}
        >
          Apagar
        </Button>
        <Button variant="secondary" onPress={() => setErasing(false)}>
          Voltar
        </Button>
      </Dialog>
    </Page>
  );
}

const styles = StyleSheet.create({
  content: { paddingHorizontal: 16, gap: 14 },
  phrase: { flexDirection: 'row', alignItems: 'center' },
  grow: { flex: 1 },
});
