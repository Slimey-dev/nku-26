# Python Job Contract

- Input mount path: `/work`
- Output mount path: `/out`
- Required output: `/out/report.json`
- Optional artifacts: `/out/artifacts/*`

Entrypoint shape:

```bash
python /app/src/analysis.py --input /work --output /out
```
