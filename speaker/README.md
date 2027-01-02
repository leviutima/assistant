# speaker

Turns text into speech with [Piper](https://github.com/OHF-Voice/piper1-gpl). It runs as a separate program and only talks to the core over HTTP. As it imports Piper, this folder is under [GPL-3.0-or-later](LICENSE), while the rest of the repository is under MIT.

`SPEAKER_VOICE` is the path of the voice file. `POST /speak` with `{"text": "..."}` answers a WAV file.
