const NO_SOUND_DB = -100;
const QUIETEST_DB = -60;
const VOICE_DB = -42;
const ABOVE_NOISE_DB = 10;
const NOISE_WINDOW_MS = 5000;
const SHORTEST_SPEECH_MS = 200;
const PAUSE_MS = 1300;
const NO_SPEECH_MS = 6000;
const LONGEST_MS = 20_000;

export type Hearing = 'waiting' | 'speaking' | 'done' | 'nothing';

export class EndOfSpeech {
  private readonly recent: { at: number; db: number }[] = [];
  private last = 0;
  private spoken = 0;
  private lastVoice = 0;

  hear(decibels: number, at: number): Hearing {
    const db = Math.max(QUIETEST_DB, decibels);
    if (decibels > NO_SOUND_DB) {
      this.recent.push({ at, db });
    }
    while (this.recent[0] && at - this.recent[0].at > NOISE_WINDOW_MS) {
      this.recent.shift();
    }
    const noise = Math.min(...this.recent.map((sample) => sample.db), db);
    if (db > Math.max(VOICE_DB, noise + ABOVE_NOISE_DB)) {
      this.spoken += at - this.last;
      this.lastVoice = at;
    }
    this.last = at;
    if (this.spoken < SHORTEST_SPEECH_MS) {
      return at >= NO_SPEECH_MS ? 'nothing' : 'waiting';
    }
    return at - this.lastVoice >= PAUSE_MS || at >= LONGEST_MS
      ? 'done'
      : 'speaking';
  }
}

export function loudness(decibels: number): number {
  return Math.min(1, Math.max(0, (decibels - QUIETEST_DB - 10) / 50));
}
