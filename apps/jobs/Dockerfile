FROM python:3.11-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

WORKDIR /app

RUN pip install --no-cache-dir uv
RUN uv pip install --system pandas polars duckdb pyarrow requests beautifulsoup4

COPY src /app/src

CMD ["python", "/app/src/analysis.py", "--input", "/work", "--output", "/out"]
