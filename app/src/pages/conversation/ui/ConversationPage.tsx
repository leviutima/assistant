import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import {
  AppState,
  KeyboardAvoidingView,
  ScrollView,
  StyleSheet,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { conversation, useConversation } from '@/entities/conversation';
import { AnswerActions } from '@/features/answer';
import { AskBar } from '@/features/ask';
import {
  Alert,
  Button,
  HistoryIcon,
  IconButton,
  SettingsIcon,
  Text,
  toneOf,
  useTheme,
} from '@/shared/ui';
import { Sphere, type SphereMode } from '../../../../modules/sphere';
import { ItemList } from './ItemList';
import { useSpoken } from './use-spoken';

const STATES: Record<SphereMode, string> = {
  idle: 'Pronto',
  listen: 'Ouvindo',
  think: 'Pensando',
  speak: 'Falando',
  wait: 'Esperando você',
};

const SUGGESTIONS = [
  'Como está meu dia?',
  'Está tudo no ar?',
  'O que você sabe fazer?',
];

const FRESH_MS = 10 * 60_000;

export function ConversationPage() {
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const router = useRouter();
  const { loaded, turn, pending, sending, failure, heard } = useConversation();
  const [openedAt, setOpenedAt] = useState(Date.now);

  useEffect(() => {
    void conversation.load();
    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'active') {
        setOpenedAt(Date.now());
        void conversation.load();
      }
    });
    return () => subscription.remove();
  }, []);

  const { said, answers } = turn;
  const latest = answers.at(-1);
  const attempted = sending ?? (failure?.text || null);
  const fresh =
    latest !== undefined &&
    attempted === null &&
    (heard > 0 || pending !== null) &&
    Date.parse(latest.at) > openedAt - FRESH_MS;
  const reply = fresh ? answers.map(({ text }) => text).join(' ') : '';
  const { spoken, speaking } = useSpoken(reply, heard);
  const thinking = sending !== null;
  const quiet = !fresh && attempted === null;
  const mode: SphereMode = thinking
    ? 'think'
    : speaking
      ? 'speak'
      : fresh && pending !== null
        ? 'wait'
        : 'idle';
  const tone = toneOf(fresh ? latest.card.service : undefined);

  return (
    <KeyboardAvoidingView
      behavior="padding"
      style={[
        styles.page,
        { backgroundColor: theme.background, paddingTop: insets.top },
      ]}
    >
      <View style={styles.top}>
        <IconButton
          icon={HistoryIcon}
          label="Conversa inteira"
          onPress={() => router.push('/history')}
        />
        <View style={styles.state} accessibilityLiveRegion="polite">
          <View style={[styles.light, { backgroundColor: tone }]} />
          <Text tone="mutedForeground">{STATES[mode]}</Text>
        </View>
        <IconButton
          icon={SettingsIcon}
          label="Ajustes"
          onPress={() => router.push('/settings')}
        />
      </View>
      <Sphere
        mode={mode}
        ink={theme.foreground}
        tone={tone}
        style={styles.sphere}
      />
      <ScrollView
        key={thinking ? 'thinking' : (latest?.id ?? 'empty')}
        keyboardShouldPersistTaps="handled"
        style={styles.words}
        contentContainerStyle={styles.wordsContent}
      >
        {!quiet && (
          <Text tone="mutedForeground" style={styles.center}>
            {attempted ?? said}
          </Text>
        )}
        {quiet && loaded && (
          <Text style={[styles.reply, styles.center]}>
            O que vamos resolver?
          </Text>
        )}
        {fresh && (
          <>
            <Text
              accessibilityLabel={reply}
              accessibilityLiveRegion="polite"
              style={[styles.reply, styles.center]}
            >
              {spoken}
            </Text>
            {!speaking && latest.card.items.length > 0 && (
              <ItemList items={latest.card.items} />
            )}
          </>
        )}
      </ScrollView>
      <View style={[styles.bottom, { paddingBottom: insets.bottom + 12 }]}>
        {failure && (
          <>
            <Alert
              tone="error"
              title={
                failure.offline
                  ? 'Sem conexão com o servidor'
                  : 'O servidor respondeu com erro'
              }
            >
              {failure.offline
                ? 'Confira se o Tailscale está ligado no celular.'
                : 'Tente de novo daqui a pouco.'}
            </Alert>
            <Button
              variant="secondary"
              onPress={() => void conversation.retry()}
            >
              Tentar de novo
            </Button>
          </>
        )}
        {fresh && !speaking && !failure && <AnswerActions message={latest} />}
        {quiet && loaded && !failure && (
          <View style={styles.suggestions}>
            {SUGGESTIONS.map((text) => (
              <Button
                key={text}
                variant="secondary"
                onPress={() => void conversation.say(text)}
              >
                {text}
              </Button>
            ))}
          </View>
        )}
        <AskBar />
      </View>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  page: { flex: 1 },
  top: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 8,
    paddingTop: 4,
  },
  state: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  light: { width: 8, height: 8, borderRadius: 4 },
  sphere: { flex: 1, minHeight: 90 },
  words: { flexGrow: 0, flexShrink: 1, maxHeight: '46%' },
  wordsContent: { paddingHorizontal: 24, paddingBottom: 16, gap: 10 },
  center: { textAlign: 'center' },
  reply: { fontSize: 21, lineHeight: 28, fontWeight: '500' },
  bottom: { paddingHorizontal: 16, gap: 10 },
  suggestions: { gap: 8 },
});
