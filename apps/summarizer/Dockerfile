FROM python:3.12-slim

RUN pip install --no-cache-dir uv

WORKDIR /app
COPY pyproject.toml .
COPY src/ src/
RUN uv pip install --system .

ENTRYPOINT ["python"]
