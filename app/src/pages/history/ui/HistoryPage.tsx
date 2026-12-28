import { FlatList, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  conversation,
  useConversation,
  type Message,
} from '@/entities/conversation';
import { Page, radius, Text, toneOf, useTheme } from '@/shared/ui';

const pad = (value: number) => String(value).padStart(2, '0');

function momentOf(at: string): string {
  const date = new Date(at);
  return `${pad(date.getDate())}/${pad(date.getMonth() + 1)} às ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function HistoryPage() {
  const insets = useSafeAreaInsets();
  const { messages } = useConversation();
  return (
    <Page title="Conversa">
      <FlatList
        inverted={messages.length > 0}
        data={[...messages].reverse()}
        keyExtractor={({ id }) => id}
        renderItem={({ item }) => <Bubble message={item} />}
        onEndReached={() => void conversation.loadMore()}
        ListEmptyComponent={
          <Text tone="mutedForeground" style={styles.empty}>
            Nada por aqui ainda.
          </Text>
        }
        contentContainerStyle={[
          styles.list,
          { paddingTop: insets.bottom + 16 },
        ]}
      />
    </Page>
  );
}

function Bubble({ message }: { message: Message }) {
  const theme = useTheme();
  const mine = message.author === 'owner';
  const { service } = message.card;
  return (
    <View
      style={[
        styles.bubble,
        mine ? styles.mine : styles.theirs,
        { backgroundColor: mine ? theme.subtleHover : theme.card },
      ]}
    >
      <Text>{message.text}</Text>
      <View style={styles.foot}>
        {service && (
          <View style={[styles.light, { backgroundColor: toneOf(service) }]} />
        )}
        <Text variant="small" tone="mutedForeground">
          {momentOf(message.at)}
        </Text>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  list: { paddingHorizontal: 16, paddingBottom: 16, gap: 8 },
  empty: { textAlign: 'center', marginTop: 48 },
  bubble: {
    maxWidth: '84%',
    borderRadius: radius.lg,
    paddingHorizontal: 14,
    paddingVertical: 10,
    gap: 2,
  },
  mine: { alignSelf: 'flex-end' },
  theirs: { alignSelf: 'flex-start' },
  foot: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  light: { width: 6, height: 6, borderRadius: 3 },
});
