import { reloadAsync } from 'expo-updates';
import { Alert, Button, Card, Text } from '@/shared/ui';
import { useAppUpdate } from '../model/use-app-update';

const megabytes = (bytes: number) => `${Math.round(bytes / 1e6)} MB`;

export function UpdateNotice() {
  const { release, install, startInstall, readyToReload } = useAppUpdate();
  if (release) {
    return (
      <Card>
        <Text variant="heading" accessibilityRole="header">
          {`Versão ${release.version} disponível`}
        </Text>
        <Text tone="mutedForeground">
          {`São ${megabytes(release.size)}. O Android pede a sua confirmação.`}
        </Text>
        {install.step === 'failed' && (
          <Alert tone="error" title="Não consegui baixar">
            Confira a conexão com o servidor e tente de novo.
          </Alert>
        )}
        <Button
          loading={install.step === 'downloading'}
          onPress={() => void startInstall(release)}
        >
          {install.step === 'downloading'
            ? `Baixando, ${install.percent}%`
            : install.step === 'failed'
              ? 'Tentar de novo'
              : 'Baixar e instalar'}
        </Button>
      </Card>
    );
  }
  return readyToReload ? (
    <Card>
      <Text variant="heading" accessibilityRole="header">
        Tem novidade no app
      </Text>
      <Text tone="mutedForeground">
        Já está baixada. Entra sozinha quando o app abrir de novo.
      </Text>
      <Button variant="secondary" onPress={() => void reloadAsync()}>
        Usar agora
      </Button>
    </Card>
  ) : null;
}
