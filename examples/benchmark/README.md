# Benchmark: the same blog in Django and in djangogo

This folder holds one small blog twice: in Django 6.0 (`django/`) and in
djangogo (`djangogo/`). Both have the same models, URLs, templates, admin
and data set, so a benchmark can compare the two frameworks on the same
work.

## The blog

The models are `Author`, `Tag`, `Post` (a foreign key to its author and a
many-to-many relation to its tags) and `Comment`. The `seed` command of each
project writes the same rows: 100 authors, 20 tags, 5,000 posts with three
tags each, 20,000 comments, and the superuser `admin`.

| Endpoint | URL | Work |
|---|---|---|
| `hello` | `GET /hello/` | Plain text, no database. The cost of the framework itself. |
| `api_posts` | `GET /api/posts/` | JSON of 20 posts: one query with a join, one prefetch query. |
| `stats` | `GET /stats/` | JSON of an annotated `Count` with a filter, an aggregate and a count. |
| `post_list` | `GET /posts/?page=3` | `ListView` with pagination and a template with filters. |
| `post_detail` | `GET /posts/123/` | `DetailView` with a prefetch, comments and a model form. |
| `admin_changelist` | `GET /admin/blog/post/` | The admin changelist with filters, search and a logged-in session. |
| `add_comment` | `POST /posts/123/comments/` | Form validation with CSRF, an INSERT and a redirect. |

## How the benchmark runs

`bench.py` runs the steps below for each site in turn:

1. Build the image. For djangogo, build a static binary on the host
   (`CGO_ENABLED=0`) and copy it into a distroless image. For Django, install
   the packages into `python:3.14-slim`.
2. Start a fresh PostgreSQL 18 in a tmpfs and run `migrate` and `seed`.
3. Start the server and measure the time until `/hello/` answers.
4. For each endpoint:
   - a warmup of 5 seconds;
   - a saturated run: as many requests as 64 connections can send, with the
     peak memory of the container;
   - a light run: a fixed rate of 50 requests per second, with latency
     correction, for the latency of a server that is not overloaded.
5. Stop the stack.

[oha](https://github.com/hatoo/oha) sends the requests. `bench.py` runs the
`oha` binary of the host in the `load` service, a Debian container on the
network of the stack. Each part of the setup runs on its own CPU cores, so the
two sites get the same share of the machine:

| Service | Cores (default) | Variable |
|---|---|---|
| The server under test | 20-21 | `APP_CPUS` |
| PostgreSQL | 22-23 | `DB_CPUS` |
| oha | 24-27 | `--load-cpus` or `LOAD_CPUS` |

Django runs in gunicorn with 5 sync workers (`DJANGO_WORKERS`) and a
persistent connection per worker (`CONN_MAX_AGE`). djangogo runs `serve`, a
`net/http` server, with a pool of up to 20 connections (`MaxOpenConns`).
Both run with `DEBUG` off and Django's default middleware.

The sync workers of gunicorn close the connection after each response, so
oha opens a new connection for each request to Django, and each closed
connection keeps its port for 60 seconds. The `load` service reuses these
ports and has a wide port range. Without these settings, oha ran out of ports
and requests to Django failed.

## Run it

You need Docker with Compose, Go, Python 3.12 or newer and `oha` on the
`PATH`. The `oha` binary must run on Debian 13: a static build, or one built
against glibc 2.41 or older. From this folder:

```bash
python3 bench.py                         # both sites, every endpoint
python3 bench.py --sites djangogo --endpoints hello post_detail
python3 bench.py --duration 10 --concurrency 32
```

The script prints a Markdown table and writes the raw numbers to
`results/<time>.json`. Choose cores that exist on your machine and that
nothing else uses, for example `APP_CPUS=2-3 DB_CPUS=4-5 python3 bench.py
--load-cpus 6-7`.

To run one site by hand:

```bash
docker compose up -d db
docker compose run --rm djangogo migrate
docker compose run --rm djangogo seed
docker compose up djangogo               # http://127.0.0.1:8002/posts/
```

The Django site is the service `django` on port 8001, and its commands take
`python manage.py` first: `docker compose run --rm django python manage.py
seed`.

## Results

The numbers depend on the machine; compare the two columns, not the absolute
values. This run (`results/20261205T122254Z.json`) used an AMD Ryzen 9 5950X
with the default cores and settings: 2 cores for the server, 2 for
PostgreSQL, 4 for oha, 20 seconds for each run, 64 connections for the
saturated runs and 50 requests per second for the light runs. No request
failed. The run used Django 6.0.3; `requirements.txt` now pins the latest
6.0 release, which has the security fixes since.

### Container

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| Image size (MB) | 192.01 | 35.91 | 0.19 |
| Startup to first response (s) | 2.41 | 0.31 | 0.13 |
| Memory when idle (MB) | 228.92 | 7.79 | 0.03 |

### Throughput with 64 connections (requests/s)

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| `hello` | 6144 | 61834 | 10.06 |
| `api_posts` | 681 | 6348 | 9.33 |
| `stats` | 846 | 1064 | 1.26 |
| `post_list` | 536 | 2673 | 4.99 |
| `post_detail` | 693 | 5466 | 7.89 |
| `admin_changelist` | 52 | 544 | 10.50 |
| `add_comment` | 1192 | 8638 | 7.25 |

### Latency p50 with 64 connections (ms)

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| `hello` | 10.1 | 0.8 | 0.08 |
| `api_posts` | 90.1 | 9.1 | 0.10 |
| `stats` | 72.1 | 56.1 | 0.78 |
| `post_list` | 117.4 | 21.8 | 0.19 |
| `post_detail` | 91.4 | 10.8 | 0.12 |
| `admin_changelist` | 1191.2 | 113.6 | 0.10 |
| `add_comment` | 52.7 | 6.8 | 0.13 |

### Latency p99 with 64 connections (ms)

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| `hello` | 16.7 | 4.3 | 0.26 |
| `api_posts` | 127.7 | 25.3 | 0.20 |
| `stats` | 133.0 | 135.2 | 1.02 |
| `post_list` | 155.6 | 59.0 | 0.38 |
| `post_detail` | 111.1 | 26.5 | 0.24 |
| `admin_changelist` | 1703.6 | 209.5 | 0.12 |
| `add_comment` | 72.5 | 17.7 | 0.24 |

### Latency p50 at 50 requests/s (ms)

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| `hello` | 0.7 | 0.2 | 0.22 |
| `api_posts` | 4.5 | 0.7 | 0.15 |
| `stats` | 4.0 | 2.5 | 0.61 |
| `post_list` | 5.1 | 1.3 | 0.26 |
| `post_detail` | 3.4 | 0.7 | 0.21 |
| `admin_changelist` | 52.8 | 5.5 | 0.10 |
| `add_comment` | 2.6 | 0.7 | 0.26 |

### Latency p99 at 50 requests/s (ms)

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| `hello` | 1.0 | 0.3 | 0.32 |
| `api_posts` | 7.5 | 1.3 | 0.17 |
| `stats` | 7.7 | 4.9 | 0.63 |
| `post_list` | 7.1 | 2.4 | 0.34 |
| `post_detail` | 6.2 | 1.6 | 0.26 |
| `admin_changelist` | 721.0 | 8.3 | 0.01 |
| `add_comment` | 4.8 | 1.4 | 0.29 |

### Peak memory with 64 connections (MB)

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| `hello` | 263 | 12 | 0.05 |
| `api_posts` | 281 | 26 | 0.09 |
| `stats` | 281 | 21 | 0.07 |
| `post_list` | 282 | 27 | 0.10 |
| `post_detail` | 281 | 26 | 0.09 |
| `admin_changelist` | 289 | 32 | 0.11 |
| `add_comment` | 296 | 27 | 0.09 |

### Response size (bytes)

|  | django | djangogo | djangogo / django |
|---|---:|---:|---:|
| `hello` | 13 | 13 | 1.00 |
| `api_posts` | 3291 | 3011 | 0.91 |
| `stats` | 440 | 394 | 0.90 |
| `post_list` | 6517 | 6517 | 1.00 |
| `post_detail` | 1497 | 1458 | 0.97 |
| `admin_changelist` | 66652 | 69249 | 1.04 |
| `add_comment` | 0 | 0 |  |

Notes on the numbers:

- `stats` spends most of its time in PostgreSQL, so the two sites are close.
- Django serves about 52 requests per second on `admin_changelist`, so the
  light run of 50 requests per second nearly saturates it, and requests wait
  in the queue: the p99 latency of that run is high.
- The response sizes differ a little: Python's JSON encoder writes a space
  after each separator, and the form and admin markup of the two frameworks
  differ in details. `add_comment` answers with a redirect without a body.
