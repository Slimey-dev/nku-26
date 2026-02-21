import argparse
import json
from pathlib import Path

import duckdb
import pandas as pd
import polars as pl


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", required=True)
    parser.add_argument("--output", required=True)
    args = parser.parse_args()

    input_dir = Path(args.input)
    out_dir = Path(args.output)
    out_dir.mkdir(parents=True, exist_ok=True)
    artifacts_dir = out_dir / "artifacts"
    artifacts_dir.mkdir(parents=True, exist_ok=True)

    sample_rows = [{"source": "hackathon-scaffold", "value": 1}]
    df = pd.DataFrame(sample_rows)
    pl_df = pl.from_pandas(df)

    con = duckdb.connect()
    con.register("data", pl_df.to_arrow())
    result = con.execute("select count(*) as rows_count from data").fetchone()[0]

    report = {
        "status": "completed",
        "rows_count": result,
        "input_files": [p.name for p in input_dir.glob("*")],
        "notes": "Scaffold job contract output",
    }

    (out_dir / "report.json").write_text(json.dumps(report, indent=2), encoding="utf-8")


if __name__ == "__main__":
    main()
