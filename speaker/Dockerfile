FROM python:3.13-slim
COPY requirements.txt /requirements.txt
RUN pip install --no-cache-dir --no-deps -r /requirements.txt
COPY speaker.py /speaker.py
USER 1000:1000
EXPOSE 9300
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --start-interval=1s --retries=3 CMD ["python", "-c", "import urllib.request as r; r.urlopen('http://127.0.0.1:9300/', timeout=3)"]
CMD ["python", "/speaker.py"]
