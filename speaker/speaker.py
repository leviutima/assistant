import io
import json
import os
import threading
import wave
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from piper_tts import PiperVoice

LARGEST_BODY = 64 * 1024
voice = PiperVoice.load(os.environ["SPEAKER_VOICE"])
turn = threading.Lock()


def speak(text):
    audio = io.BytesIO()
    with turn, wave.open(audio, "wb") as file:
        voice.synthesize_wav(text, file)
    return audio.getvalue()


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.answer(200, "text/plain", b"ok")

    def do_POST(self):
        length = int(self.headers.get("Content-Length") or 0)
        if self.path != "/speak" or not 0 < length <= LARGEST_BODY:
            return self.answer(400, "text/plain", b"bad request")
        try:
            text = json.loads(self.rfile.read(length))["text"].strip()
            audio = speak(text) if text else b""
        except (ValueError, KeyError, TypeError, AttributeError):
            return self.answer(400, "text/plain", b"bad request")
        except Exception as error:
            print(f"could not speak: {type(error).__name__}", flush=True)
            return self.answer(500, "text/plain", b"could not speak")
        if not audio:
            return self.answer(400, "text/plain", b"nothing to say")
        self.answer(200, "audio/wav", audio)

    def answer(self, status, kind, body):
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


speak("Oi.")
print("ready", flush=True)
ThreadingHTTPServer(("0.0.0.0", 9300), Handler).serve_forever()
