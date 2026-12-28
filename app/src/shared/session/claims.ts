import { z } from 'zod';

const claimsSchema = z.object({
  sub: z.string().min(1),
});

export interface Claims {
  subject: string;
}

export function claimsOf(accessToken: string): Claims {
  const payload = (accessToken.split('.')[1] ?? '')
    .replace(/-/g, '+')
    .replace(/_/g, '/');
  const padded = payload.padEnd(Math.ceil(payload.length / 4) * 4, '=');
  const { sub } = claimsSchema.parse(JSON.parse(atob(padded)));
  return { subject: sub };
}
