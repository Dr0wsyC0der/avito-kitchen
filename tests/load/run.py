"""Run k6 only inside an isolated Compose network and sample the three Go processes."""
import json
import os
import subprocess
import sys
import time
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

PROFILES = "smoke load stress spike soak concurrent idempotency mixed".split()
COMPOSE = ["docker", "compose", "--profile", "load", "--profile", "monitoring"]


def compose(*args, **kwargs):
    return subprocess.run(COMPOSE + list(args), **kwargs)


def query(expr):
    params = urllib.parse.urlencode({"query": expr})
    with urllib.request.urlopen("http://127.0.0.1:18983/api/v1/query?" + params, timeout=5) as response:
        values = json.load(response)["data"]["result"]
    return float(values[0]["value"][1]) if values else None


def measurements(start):
    window = f"{max(6, int(time.time()-start))}s"
    def peak(expr):
        return query(f"max_over_time((sum({expr}))[{window}:3s])")

    def change(metric):
        return query(f"sum(increase({metric}[{window}]))") or 0

    result = {
        "cpu_cores": peak("rate(process_cpu_seconds_total[9s])"),
        "rss_mib": peak("process_resident_memory_bytes / 1048576"),
        "connections": peak("pool_total"),
        "active": peak("pool_active"),
        "pending": peak("outbox_pending"),
        "webhooks_s": change("webhook_delivery_seconds_count") / (time.time()-start),
    }
    for metric in ("webhook_delivery_seconds", "order_confirmation_seconds"):
        count = change(metric + "_count")
        result[metric] = change(metric + "_sum") / count if count else None
    return result


def run(profile):
    start = time.time()
    cmd = ["run", "--rm", "--no-deps", "-e", "PROFILE=" + profile, "-e", "RUN=" + uuid.uuid4().hex]
    for key in ("VUS", "SECONDS_COUNT"):
        if os.getenv(key):
            cmd.extend(["-e", key + "=" + os.environ[key]])
    proc = compose(*cmd, "k6", "run", "--quiet", "/scripts/workload.js",
                   capture_output=True, text=True, encoding="utf-8")
    if proc.stderr:
        print(proc.stderr[-1500:], file=sys.stderr)
    line = next((s for s in proc.stdout.splitlines() if s.startswith("RESULT ")), None)
    if not line:
        raise RuntimeError(proc.stdout[-1000:] or "No k6 summary")
    result = json.loads(line[7:])
    result.update(measurements(start))
    result["exit"] = proc.returncode
    print(json.dumps(result), flush=True)
    with Path(".local/load.jsonl").open("a", encoding="utf8") as out:
        out.write(json.dumps(result) + "\n")
    return proc.returncode


def main():
    profiles = sys.argv[1:] or PROFILES
    if not set(profiles) <= set(PROFILES):
        raise SystemExit("Unknown profile")
    Path(".local").mkdir(exist_ok=True)
    os.environ.update(COMPOSE_PROJECT_NAME="avk-load-" + uuid.uuid4().hex[:8],
                      API_PORT="18980", RESTAURANT_PORT="18981", GRAFANA_PORT="18982",
                      PROMETHEUS_PORT="18983", ORDER_TTL="5m", LOG_LEVEL="WARN")
    try:
        compose("up", "--build", "-d", "--wait", "api", "restaurant", "worker",
                "prometheus", "simulator", check=True)
        for _ in range(30):
            if query('count(up{job="kitchen"} == 1)') == 3:
                break
            time.sleep(1)
        else:
            raise RuntimeError("Prometheus targets unavailable")
        return max(run(p) for p in profiles)
    finally:
        compose("down", check=True)


if __name__ == "__main__":
    sys.exit(main())
