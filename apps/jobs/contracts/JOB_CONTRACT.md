# Python Job Contract

- Input mount path: `/work`
- Output mount path: `/out`
- Required output: `/out/report.json`
- Optional artifacts: `/out/artifacts/*`

Entrypoint shape:

```bash
python /app/src/analysis.py --input /work --output /out
```

Optional ingestion input (placed at `/work/input.json`):

```json
{
  "job_type": "session_ingest",
  "term_number": 10,
  "session_number": 1,
  "source_root_url": "https://www.psp.cz/eknih/2025ps/stenprot"
}
```

Expected ingestion artifacts:

- `/out/report.json`
- `/out/artifacts/dataset.json`
