import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  AppState,
  KeyboardAvoidingView,
  ScrollView,
  StyleSheet,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  conversation,
  noticeOf,
  useConversation,
} from '@/entities/conversation';
import { AnswerActions } from '@/features/answer';
import { UpdateNotice } from '@/features/app-update';
import { AskBar } from '@/features/ask';
import {
  isHearing,
  isMuted,
  isRecording,
  MicButton,
  talk,
  TalkAlert,
  TalkBar,
  TalkStatus,
  useTalk,
} from '@/features/talk';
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
import type { SphereMode } from '../../../../modules/sphere';
import { ItemList } from './ItemList';
import { LiveSphere } from './LiveSphere';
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

const ABOUT_THE_NOTICE = [
  'Por que você me avisou?',
  'Isso é normal',
  'Está tudo no ar?',
];

const FRESH_MS = 10 * 60_000;

const clockOf = (at: string) => {
  const date = new Date(at);
  return [date.getHours(), date.getMinutes()]
    .map((value) => String(value).padStart(2, '0'))
    .join(':');
};

export function ConversationPage() {
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const router = useRouter();
  const {
    loaded,
    messages,
    turn,
    pending,
    sending,
    failure,
    heard,
    aloud,
    spoken: bySpeech,
  } = useConversation();
  const { step, problem } = useTalk();
  const [openedAt, setOpenedAt] = useState(Date.now);

  useEffect(() => {
    void conversation.load();
    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'active') {
        setOpenedAt(Date.now());
        void conversation.load();
      } else if (state === 'background') {
        void talk.leave();
      }
    });
    return () => subscription.remove();
  }, []);

  useFocusEffect(useCallback(() => () => void talk.cancel(), []));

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
  useEffect(() => {
    if (sending !== null) {
      void talk.cancel();
      talk.dismiss();
    }
  }, [sending]);
  const spokenTurn = useRef(heard);
  useEffect(() => {
    if (spokenTurn.current !== heard) {
      spokenTurn.current = heard;
      if (aloud && !isMuted()) {
        void talk.speak(reply);
      }
    }
  }, [aloud, heard, reply]);

  const thinking = sending !== null || step === 'understanding';
  const hearing = isHearing(step);
  const recording = isRecording(step);
  const quiet = !hearing && !fresh && attempted === null;
  const request = attempted ?? said;
  const notice = quiet && loaded ? noticeOf(messages, openedAt) : null;
  const mode: SphereMode = recording
    ? 'listen'
    : thinking
      ? 'think'
      : speaking || step === 'speaking'
        ? 'speak'
        : fresh && pending !== null
          ? 'wait'
          : 'idle';
  const tone = recording
    ? theme.recording
    : toneOf(fresh && !hearing ? latest.card.service : notice?.card.service);
  const state =
    step === 'opening'
      ? 'Abrindo o microfone'
      : step === 'understanding'
        ? 'Entendendo'
        : STATES[mode];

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
          <Text tone="mutedForeground">{state}</Text>
        </View>
        <IconButton
          icon={SettingsIcon}
          label="Ajustes"
          onPress={() => router.push('/settings')}
        />
      </View>
      <LiveSphere mode={mode} tone={tone} style={styles.sphere} />
      <ScrollView
        key={
          hearing ? 'hearing' : thinking ? 'thinking' : (latest?.id ?? 'empty')
        }
        keyboardShouldPersistTaps="handled"
        style={styles.words}
        contentContainerStyle={styles.wordsContent}
      >
        {hearing && <TalkStatus />}
        {!hearing && !quiet && (
          <Text tone="mutedForeground" style={styles.center}>
            {bySpeech ? `Você disse: ${request}` : request}
          </Text>
        )}
        {sending !== null && (
          <Text style={[styles.reply, styles.center]}>
            Pensando na resposta…
          </Text>
        )}
        {quiet && loaded && (
          <>
            {notice && (
              <Text tone="mutedForeground" style={styles.center}>
                {`Aviso das ${clockOf(notice.at)}`}
              </Text>
            )}
            <Text style={[styles.reply, styles.center]}>
              {notice?.text ?? 'O que vamos resolver?'}
            </Text>
          </>
        )}
        {fresh && !hearing && (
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
        {!failure && <TalkAlert />}
        {failure && !hearing && (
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
        {fresh && !hearing && !speaking && !failure && (
          <AnswerActions message={latest} />
        )}
        {quiet && <UpdateNotice />}
        {quiet && loaded && !failure && !problem && step === 'idle' && (
          <View style={styles.suggestions}>
            {(notice ? ABOUT_THE_NOTICE : SUGGESTIONS).map((text) => (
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
        {hearing ? <TalkBar /> : <AskBar whenEmpty={<MicButton />} />}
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
