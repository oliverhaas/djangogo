#!/usr/bin/env python3
"""Benchmark the blog in Django and in djangogo; see README.md."""

import argparse
import http.cookiejar
import json
import os
import re
import shutil
import subprocess
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
REPO = HERE.parent.parent
COMPOSE = ["docker", "compose", "-f", str(HERE / "compose.yaml")]
PORTS = {"django": 8001, "djangogo": 8002}
MANAGE = {"django": ["python", "manage.py"], "djangogo": []}
POST_ID = 123
ADMIN_PASSWORD = "admin-bench"
CSRF_INPUT = re.compile(r'name="csrfmiddlewaretoken" value="([^"]+)"')


@dataclass(frozen=True)
class Endpoint:
    name: str
    path: str
    method: str = "GET"
    admin: bool = False
    form: bool = False
    status: int = 200


ENDPOINTS = [
    Endpoint("hello", "/hello/"),
    Endpoint("api_posts", "/api/posts/"),
    Endpoint("stats", "/stats/"),
    Endpoint("post_list", "/posts/?page=3"),
    Endpoint("post_detail", f"/posts/{POST_ID}/"),
    Endpoint("admin_changelist", "/admin/blog/post/", admin=True),
    # Last, because every request adds a comment.
    Endpoint(
        "add_comment",
        f"/posts/{POST_ID}/comments/",
        method="POST",
        form=True,
        status=302,
    ),
]


def run(cmd: list[str], **kwargs: Any) -> subprocess.CompletedProcess[str]:
    return subprocess.run(cmd, check=True, text=True, **kwargs)


def build(site: str) -> None:
    if site == "djangogo":
        env = os.environ | {"CGO_ENABLED": "0", "GOOS": "linux", "GOMAXPROCS": "4"}
        out = HERE / "djangogo" / "bin" / "bench"
        run(
            [
                "nice",
                "-n",
                "19",
                "go",
                "build",
                "-trimpath",
                "-ldflags=-s -w",
                "-o",
                str(out),
                "./examples/benchmark/djangogo",
            ],
            cwd=REPO,
            env=env,
        )
    run([*COMPOSE, "build", site])


def image_size(site: str) -> int:
    out = run(
        ["docker", "image", "inspect", f"djbench-{site}", "--format", "{{.Size}}"],
        capture_output=True,
    )
    return int(out.stdout.strip())


def prepare(site: str) -> None:
    run([*COMPOSE, "down", "--volumes", "--remove-orphans"], capture_output=True)
    run([*COMPOSE, "up", "--detach", "--wait", "db"])
    run([*COMPOSE, "run", "--rm", site, *MANAGE[site], "migrate"], capture_output=True)
    run(
        [
            *COMPOSE,
            "run",
            "--rm",
            site,
            *MANAGE[site],
            "seed",
            "--admin-password",
            ADMIN_PASSWORD,
        ]
    )


def start(site: str) -> float:
    """Start the server and return the seconds until it answers its first request."""
    url = f"http://127.0.0.1:{PORTS[site]}/hello/"
    began = time.monotonic()
    run([*COMPOSE, "up", "--detach", "--no-deps", site], capture_output=True)
    while time.monotonic() - began < 60:
        try:
            with urllib.request.urlopen(url, timeout=1) as response:
                if response.status == 200:
                    return time.monotonic() - began
        except (urllib.error.URLError, ConnectionError, TimeoutError):
            pass
        time.sleep(0.01)
    raise RuntimeError(f"{site} did not answer {url} within 60 seconds")


class Memory:
    """Read the memory of a container from its cgroup, the way docker stats does."""

    def __init__(self, site: str) -> None:
        cid = run([*COMPOSE, "ps", "--quiet", site], capture_output=True).stdout.strip()
        candidates = [
            Path(f"/sys/fs/cgroup/system.slice/docker-{cid}.scope/memory.current"),
            Path(f"/sys/fs/cgroup/docker/{cid}/memory.current"),
        ]
        self.path = next((p for p in candidates if p.exists()), None)
        if self.path is None:
            raise RuntimeError(f"no cgroup memory file for container {cid}")
        self.peak = 0
        self._stop = threading.Event()
        self._thread: threading.Thread | None = None

    def current(self) -> int:
        return int(self.path.read_text())

    def __enter__(self) -> "Memory":
        self.peak = self.current()
        self._stop.clear()
        self._thread = threading.Thread(target=self._sample, daemon=True)
        self._thread.start()
        return self

    def __exit__(self, *exc: object) -> None:
        self._stop.set()
        if self._thread is not None:
            self._thread.join()

    def _sample(self) -> None:
        while not self._stop.wait(0.2):
            self.peak = max(self.peak, self.current())


def form_token(site: str) -> tuple[str, str]:
    """Return the CSRF cookie and the form token of the comment form."""
    jar = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
    with opener.open(f"http://127.0.0.1:{PORTS[site]}/posts/{POST_ID}/") as response:
        html = response.read().decode()
    token = CSRF_INPUT.search(html)
    if token is None:
        raise RuntimeError(f"{site}: no CSRF token on the post page")
    return f"csrftoken={cookie(jar, 'csrftoken')}", token.group(1)


def admin_session(site: str) -> str:
    """Log in to the admin and return the Cookie header of the session."""
    base = f"http://127.0.0.1:{PORTS[site]}"
    jar = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
    with opener.open(f"{base}/admin/login/?next=/admin/") as response:
        token = CSRF_INPUT.search(response.read().decode())
    if token is None:
        raise RuntimeError(f"{site}: no CSRF token on the admin login page")
    data = urllib.parse.urlencode(
        {
            "username": "admin",
            "password": ADMIN_PASSWORD,
            "csrfmiddlewaretoken": token.group(1),
            "next": "/admin/",
        }
    ).encode()
    with opener.open(f"{base}/admin/login/?next=/admin/", data=data) as response:
        response.read()
    return f"csrftoken={cookie(jar, 'csrftoken')}; sessionid={cookie(jar, 'sessionid')}"


def cookie(jar: http.cookiejar.CookieJar, name: str) -> str:
    for item in jar:
        if item.name == name and item.value:
            return item.value
    raise RuntimeError(f"no {name} cookie")


def oha(load_cpus: str, url: str, args: list[str]) -> dict[str, Any]:
    """Run oha in the load service of the stack and return its JSON report."""
    path = shutil.which("oha")
    if path is None:
        raise RuntimeError("oha is not on the PATH")
    cmd = [
        *COMPOSE,
        "run",
        "--rm",
        "--no-TTY",
        "--no-deps",
        "load",
        "oha",
        "--no-tui",
        "--output-format",
        "json",
        "--redirect",
        "0",
        *args,
        url,
    ]
    env = {**os.environ, "OHA": os.path.realpath(path), "LOAD_CPUS": load_cpus}
    return json.loads(run(cmd, capture_output=True, env=env).stdout)


def summarize(result: dict[str, Any], status: int) -> dict[str, Any]:
    codes = {
        int(code): count
        for code, count in result.get("statusCodeDistribution", {}).items()
    }
    ok = codes.get(status, 0)
    percentiles = result["latencyPercentiles"]
    # oha ends the requests still open at the deadline; they are not failures.
    errors = {
        e: n
        for e, n in result.get("errorDistribution", {}).items()
        if e != "aborted due to deadline"
    }
    return {
        # oha's requestsPerSec counts failed requests too.
        "rps": ok / result["summary"]["total"],
        "bytes": result["summary"]["sizePerRequest"],
        "p50_ms": ms(percentiles["p50"]),
        "p90_ms": ms(percentiles["p90"]),
        "p99_ms": ms(percentiles["p99"]),
        "ok": ok,
        "failed": sum(codes.values()) - ok + sum(errors.values()),
        "status_codes": codes,
        "errors": errors,
    }


def ms(seconds: float | None) -> float:
    """Return seconds in milliseconds; oha gives no percentiles without a response."""
    return float("nan") if seconds is None else seconds * 1000


def bench_site(site: str, args: argparse.Namespace) -> dict[str, Any]:
    if not args.skip_build:
        build(site)
    prepare(site)
    result: dict[str, Any] = {
        "image_bytes": image_size(site),
        "startup_s": start(site),
        "endpoints": {},
    }
    memory = Memory(site)
    result["memory_idle_bytes"] = memory.current()
    base = f"http://{site}:8000"
    for endpoint in ENDPOINTS:
        if args.endpoints and endpoint.name not in args.endpoints:
            continue
        options = ["-m", endpoint.method]
        if endpoint.admin:
            options += ["-H", f"Cookie: {admin_session(site)}"]
        if endpoint.form:
            csrf_cookie, token = form_token(site)
            body = urllib.parse.urlencode(
                {
                    "name": "Bench",
                    "body": "A benchmark comment.",
                    "csrfmiddlewaretoken": token,
                }
            )
            options += [
                "-H",
                f"Cookie: {csrf_cookie}",
                "-H",
                "Content-Type: application/x-www-form-urlencoded",
                "-d",
                body,
            ]
        url = base + endpoint.path
        oha(args.load_cpus, url, [*options, "-z", "5s", "-c", str(args.concurrency)])
        with memory:
            saturated = oha(
                args.load_cpus,
                url,
                [*options, "-z", f"{args.duration}s", "-c", str(args.concurrency)],
            )
        light = oha(
            args.load_cpus,
            url,
            [
                *options,
                "-z",
                f"{args.duration}s",
                "-q",
                str(args.rate),
                "-c",
                "8",
                "--latency-correction",
            ],
        )
        result["endpoints"][endpoint.name] = {
            "saturated": summarize(saturated, endpoint.status),
            "light": summarize(light, endpoint.status),
            "memory_peak_bytes": memory.peak,
        }
        print(
            f"{site} {endpoint.name}: {result['endpoints'][endpoint.name]['saturated']['rps']:.0f} req/s",
            flush=True,
        )
    result["memory_after_bytes"] = memory.current()
    run([*COMPOSE, "down", "--volumes", "--remove-orphans"], capture_output=True)
    return result


def table(results: dict[str, dict[str, Any]], args: argparse.Namespace) -> str:
    """Return the results as Markdown tables, one per measure."""
    sites = list(results)
    mb = 1024 * 1024
    names = [e.name for e in ENDPOINTS if e.name in results[sites[0]]["endpoints"]]

    def section(title: str, rows: list[tuple[str, list[float]]], fmt: str) -> list[str]:
        ratio = len(sites) == 2
        head = ["", *sites, *(["djangogo / django"] if ratio else [])]
        lines = [f"### {title}", "", "| " + " | ".join(head) + " |"]
        lines.append("|---|" + "---:|" * (len(head) - 1))
        for label, values in rows:
            cells = [format(v, fmt) for v in values]
            if ratio:
                by_site = dict(zip(sites, values, strict=True))
                base = by_site.get("django", 0)
                cells.append(f"{by_site.get('djangogo', 0) / base:.2f}" if base else "")
            lines.append(f"| {label} | " + " | ".join(cells) + " |")
        return [*lines, ""]

    def per_endpoint(get: Any) -> list[tuple[str, list[float]]]:
        return [
            (f"`{n}`", [get(results[s]["endpoints"][n]) for s in sites]) for n in names
        ]

    out = section(
        "Container",
        [
            ("Image size (MB)", [results[s]["image_bytes"] / mb for s in sites]),
            ("Startup to first response (s)", [results[s]["startup_s"] for s in sites]),
            (
                "Memory when idle (MB)",
                [results[s]["memory_idle_bytes"] / mb for s in sites],
            ),
        ],
        ".2f",
    )
    conc = args.concurrency
    out += section(
        f"Throughput with {conc} connections (requests/s)",
        per_endpoint(lambda e: e["saturated"]["rps"]),
        ".0f",
    )
    for p in ("p50", "p99"):
        out += section(
            f"Latency {p} with {conc} connections (ms)",
            per_endpoint(lambda e, p=p: e["saturated"][f"{p}_ms"]),
            ".1f",
        )
    for p in ("p50", "p99"):
        out += section(
            f"Latency {p} at {args.rate} requests/s (ms)",
            per_endpoint(lambda e, p=p: e["light"][f"{p}_ms"]),
            ".1f",
        )
    out += section(
        f"Peak memory with {conc} connections (MB)",
        per_endpoint(lambda e: e["memory_peak_bytes"] / mb),
        ".0f",
    )
    out += section(
        "Response size (bytes)", per_endpoint(lambda e: e["saturated"]["bytes"]), ".0f"
    )
    failed = [
        f"- {s} `{n}`: {results[s]['endpoints'][n][run]['failed']} failed in the {run} run"
        for s in sites
        for n in names
        for run in ("saturated", "light")
        if results[s]["endpoints"][n][run]["failed"]
    ]
    return "\n".join(out + (["Failed requests:", "", *failed] if failed else []))


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--sites", nargs="+", choices=list(PORTS), default=list(PORTS))
    parser.add_argument("--endpoints", nargs="*", choices=[e.name for e in ENDPOINTS])
    parser.add_argument("--duration", type=int, default=20, help="seconds per load run")
    parser.add_argument(
        "--concurrency", type=int, default=64, help="connections at saturation"
    )
    parser.add_argument(
        "--rate", type=int, default=50, help="requests per second of the light run"
    )
    parser.add_argument(
        "--load-cpus", default=os.environ.get("LOAD_CPUS", "24-27"), help="cores of oha"
    )
    parser.add_argument("--skip-build", action="store_true")
    parser.add_argument(
        "--report", type=Path, help="print the tables of a results file and exit"
    )
    args = parser.parse_args()

    if args.report:
        saved = json.loads(args.report.read_text())
        print(table(saved["results"], argparse.Namespace(**saved["settings"])))
        return
    results = {site: bench_site(site, args) for site in args.sites}
    stamp = datetime.now(UTC).strftime("%Y%m%dT%H%M%SZ")
    out = HERE / "results" / f"{stamp}.json"
    out.parent.mkdir(exist_ok=True)
    settings = {
        k: v for k, v in vars(args).items() if k not in ("skip_build", "report")
    }
    out.write_text(
        json.dumps({"settings": settings, "results": results}, indent=2) + "\n"
    )
    print(table(results, args))
    print(f"\nRaw results: {out}")


if __name__ == "__main__":
    main()
