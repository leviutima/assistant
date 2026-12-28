import { EndOfSpeech, loudness } from './end-of-speech';
import { envelopeOf } from './envelope';

export type Permission = 'granted' | 'denied' | 'blocked';

export type TalkProblem = 'denied' | 'blocked' | 'nothing' | 'offline' | 'off';

export interface TalkDevice {
  allow(): Promise<Permission>;
  record(onLevel: (decibels: number, at: number) => void): Promise<void>;
  finish(): Promise<Uint8Array | null>;
  discard(): Promise<void>;
  play(wav: Uint8Array, onTime: (seconds: number) => void): Promise<void>;
  silence(): void;
}

export interface TalkServer {
  hear(audio: Uint8Array): Promise<string>;
  speak(text: string): Promise<Uint8Array>;
}

export interface TalkState {
  step: 'idle' | 'listening' | 'understanding' | 'speaking';
  problem: TalkProblem | null;
}

const IDLE: TalkState = { step: 'idle', problem: null };

export class TalkStore {
  private state = IDLE;
  private level = -1;
  private turn = 0;
  private asking = false;
  private readonly listeners = new Set<() => void>();
  private readonly levelListeners = new Set<() => void>();

  constructor(
    private readonly device: TalkDevice,
    private readonly server: TalkServer,
    private readonly say: (text: string) => void,
    private readonly problemOf: (error: unknown) => TalkProblem,
  ) {}

  readonly snapshot = (): TalkState => this.state;
  readonly subscribe = (listener: () => void) =>
    listenTo(this.listeners, listener);
  readonly levelSnapshot = (): number => this.level;
  readonly subscribeLevel = (listener: () => void) =>
    listenTo(this.levelListeners, listener);

  async tap(): Promise<void> {
    if (this.state.step === 'listening') {
      return this.finish(this.turn);
    }
    if (this.state.step === 'understanding') {
      return this.cancel();
    }
    await this.listen();
  }

  async speak(text: string): Promise<void> {
    if (this.state.step !== 'idle' || text.trim() === '') {
      return;
    }
    const turn = this.start('speaking');
    try {
      const wav = await this.server.speak(text);
      if (turn !== this.turn) {
        return;
      }
      const level = envelopeOf(wav);
      await this.device.play(wav, (seconds) => {
        if (turn === this.turn) {
          this.setLevel(level(seconds));
        }
      });
    } catch {
      this.end(turn, null);
      return;
    }
    this.end(turn, null);
  }

  async cancel(): Promise<void> {
    const { step } = this.state;
    if (step === 'idle') {
      return;
    }
    this.turn += 1;
    this.publish(IDLE);
    if (step === 'speaking') {
      this.device.silence();
    }
    if (step === 'listening') {
      await this.device.discard();
    }
  }

  async leave(): Promise<void> {
    if (!this.asking) {
      await this.cancel();
    }
  }

  dismiss(): void {
    if (this.state.problem !== null) {
      this.publish(IDLE);
    }
  }

  private async listen(): Promise<void> {
    if (this.state.step === 'speaking') {
      this.device.silence();
    }
    const turn = this.start('listening');
    try {
      this.asking = true;
      const permission = await this.device
        .allow()
        .finally(() => (this.asking = false));
      if (turn !== this.turn) {
        return;
      }
      if (permission !== 'granted') {
        this.end(turn, permission);
        return;
      }
      const ear = new EndOfSpeech();
      await this.device.record((decibels, at) => {
        if (turn !== this.turn || this.state.step !== 'listening') {
          return;
        }
        this.setLevel(loudness(decibels));
        const heard = ear.hear(decibels, at);
        if (heard === 'done') {
          void this.finish(turn);
        } else if (heard === 'nothing') {
          this.end(turn, 'nothing');
          void this.device.discard();
        }
      });
      if (turn !== this.turn) {
        await this.device.discard();
      }
    } catch (error) {
      this.end(turn, this.problemOf(error));
    }
  }

  private async finish(turn: number): Promise<void> {
    if (turn !== this.turn || this.state.step !== 'listening') {
      return;
    }
    this.publish({ step: 'understanding', problem: null });
    try {
      const audio = await this.device.finish();
      if (audio === null) {
        this.end(turn, 'nothing');
        return;
      }
      const text = await this.server.hear(audio);
      if (turn === this.turn) {
        this.end(turn, null);
        this.say(text);
      }
    } catch (error) {
      this.end(turn, this.problemOf(error));
    }
  }

  private start(step: TalkState['step']): number {
    this.turn += 1;
    this.publish({ step, problem: null });
    return this.turn;
  }

  private end(turn: number, problem: TalkProblem | null): void {
    if (turn === this.turn) {
      this.turn += 1;
      this.publish({ step: 'idle', problem });
    }
  }

  private publish(state: TalkState): void {
    this.state = state;
    this.setLevel(-1);
    this.listeners.forEach((listener) => listener());
  }

  private setLevel(level: number): void {
    if (level !== this.level) {
      this.level = level;
      this.levelListeners.forEach((listener) => listener());
    }
  }
}

function listenTo(listeners: Set<() => void>, listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
