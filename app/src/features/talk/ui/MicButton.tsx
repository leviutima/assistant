import { useConversation } from '@/entities/conversation';
import { CloseIcon, IconButton, MicIcon, SendIcon } from '@/shared/ui';
import { talk, useTalk } from '../api/talk';

export function MicButton() {
  const { step } = useTalk();
  const { sending } = useConversation();
  const [icon, label] =
    step === 'listening'
      ? ([SendIcon, 'Enviar o que falei'] as const)
      : step === 'understanding'
        ? ([CloseIcon, 'Cancelar'] as const)
        : ([MicIcon, 'Falar com o Argos'] as const);
  return (
    <IconButton
      icon={icon}
      label={label}
      filled
      disabled={sending !== null}
      onPress={() => void talk.tap()}
    />
  );
}
