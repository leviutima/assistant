import Constants from 'expo-constants';
import { z } from 'zod';

const addressesSchema = z.object({
  assistantUrl: z.url(),
  issuer: z.url(),
});

export const config = {
  ...addressesSchema.parse(Constants.expoConfig?.extra),
  clientId: 'assistant-app',
  redirectUri: 'assistente://callback',
};
