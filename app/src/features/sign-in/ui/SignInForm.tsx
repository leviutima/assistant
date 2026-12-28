import { useRef, useState, type ComponentRef } from 'react';
import { StyleSheet, TextInput, View } from 'react-native';
import { Button, Field, Input, PasswordInput, Text } from '@/shared/ui';
import { useSignIn } from '../model/use-sign-in';

export function SignInForm({ initialUsername }: { initialUsername: string }) {
  const signIn = useSignIn(initialUsername);
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const passwordInput = useRef<ComponentRef<typeof TextInput>>(null);

  if (signIn.codeRequired) {
    const canSubmit = (written: string) =>
      written.length === 6 && !signIn.submitting;
    const submit = (written: string) => {
      if (canSubmit(written)) {
        setCode('');
        void signIn.submitCode(written);
      }
    };
    return (
      <View style={styles.form}>
        <Text tone="mutedForeground">
          Digite o código do seu aplicativo autenticador.
        </Text>
        <Field label="Código de verificação" error={signIn.error}>
          <Input
            autoFocus
            value={code}
            onChangeText={setCode}
            keyboardType="number-pad"
            autoComplete="one-time-code"
            maxLength={6}
            submitBehavior="submit"
            onSubmitEditing={({ nativeEvent }) => submit(nativeEvent.text)}
          />
        </Field>
        <Button
          loading={signIn.submitting}
          disabled={!canSubmit(code)}
          onPress={() => submit(code)}
        >
          Confirmar
        </Button>
        <Button
          variant="ghost"
          disabled={signIn.submitting}
          onPress={signIn.startOver}
        >
          Entrar com outra conta
        </Button>
      </View>
    );
  }

  const canSubmit = (written: string) =>
    signIn.username.trim() !== '' && written !== '' && !signIn.submitting;
  const submit = (written: string) => {
    if (canSubmit(written)) {
      setPassword('');
      void signIn.submitPassword(written);
    }
  };
  return (
    <View style={styles.form}>
      <Field label="Usuário ou e-mail">
        <Input
          value={signIn.username}
          onChangeText={signIn.setUsername}
          autoCapitalize="none"
          autoCorrect={false}
          autoComplete="username"
          returnKeyType="next"
          submitBehavior="submit"
          onSubmitEditing={() => passwordInput.current?.focus()}
        />
      </Field>
      <Field label="Senha" error={signIn.error}>
        <PasswordInput
          ref={passwordInput}
          value={password}
          onChangeText={setPassword}
          autoComplete="current-password"
          returnKeyType="go"
          submitBehavior="submit"
          onSubmitEditing={({ nativeEvent }) => submit(nativeEvent.text)}
        />
      </Field>
      <Button
        loading={signIn.submitting}
        disabled={!canSubmit(password)}
        onPress={() => submit(password)}
      >
        Entrar
      </Button>
    </View>
  );
}

const styles = StyleSheet.create({ form: { gap: 16 } });
