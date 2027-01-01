export interface Theme {
  background: string;
  card: string;
  foreground: string;
  mutedForeground: string;
  disabled: string;
  border: string;
  subtle: string;
  subtleHover: string;
  recording: string;
}

const theme: Theme = {
  background: '#0e0e0d',
  card: '#1c1c1b',
  foreground: '#ececea',
  mutedForeground: '#a5a5a0',
  disabled: '#6b6b6b',
  border: '#383838',
  subtle: '#232322',
  subtleHover: '#2d2d2d',
  recording: '#f2665f',
};

const TONES: Record<string, string> = {
  'life-hub': '#86b3f5',
  gatehouse: '#eeaa5c',
};

const OTHER_SERVICE = '#74cc9f';

export const radius = { sm: 6, md: 12, lg: 18 };

export const useTheme = (): Theme => theme;

export function toneOf(service: string | undefined): string {
  return service ? (TONES[service] ?? OTHER_SERVICE) : theme.foreground;
}
