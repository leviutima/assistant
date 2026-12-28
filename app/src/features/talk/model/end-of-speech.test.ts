import { describe, expect, it } from 'vitest';
import { EndOfSpeech, loudness } from './end-of-speech';

const STEP_MS = 100;

function listen(...parts: [db: number, ms: number][]) {
  const ear = new EndOfSpeech();
  let at = 0;
  for (const [db, ms] of parts) {
    for (let passed = 0; passed < ms; passed += STEP_MS) {
      at += STEP_MS;
      const wobble = (at / STEP_MS) % 2;
      const heard = ear.hear(db + wobble, at);
      if (heard === 'done' || heard === 'nothing') {
        return { heard, at };
      }
    }
  }
  return { heard: 'listening', at };
}

describe('EndOfSpeech', () => {
  it('ends after a pause, not between words', () => {
    expect(
      listen([-55, 500], [-20, 900], [-55, 700], [-20, 800], [-55, 3000]),
    ).toEqual({ heard: 'done', at: 4200 });
  });

  it('works in a noisy room', () => {
    expect(listen([-38, 400], [-15, 1500], [-38, 3000])).toEqual({
      heard: 'done',
      at: 3200,
    });
  });

  it('does not take the start of the microphone for silence', () => {
    expect(listen([-160, 200], [-30, 400], [-8, 1500], [-30, 3000])).toEqual({
      heard: 'done',
      at: 3400,
    });
  });

  it('gives up when nobody speaks', () => {
    expect(listen([-55, 9000])).toEqual({ heard: 'nothing', at: 6000 });
    expect(listen([-30, 9000])).toEqual({ heard: 'nothing', at: 6000 });
    expect(listen([-160, 9000])).toEqual({ heard: 'nothing', at: 6000 });
  });

  it('ignores a knock', () => {
    expect(listen([-55, 1000], [-10, 100], [-55, 9000]).heard).toBe('nothing');
  });

  it('hears a short answer', () => {
    expect(listen([-55, 300], [-20, 300], [-55, 3000]).heard).toBe('done');
  });

  it('never records forever', () => {
    const words = Array.from({ length: 40 }, (_, index): [number, number] => [
      index % 2 ? -50 : -15,
      600,
    ]);
    expect(listen(...words)).toEqual({ heard: 'done', at: 20_000 });
  });
});

it('turns decibels into a level for the sphere', () => {
  expect([-160, -50, -25, 0].map(loudness)).toEqual([0, 0, 0.5, 1]);
});
