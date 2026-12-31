# Touchstone: a Devika alternative for the decisions before the code

Touchstone is a self-hosted desk for technical investigations, written in Go. Devika takes an objective, researches, plans and writes code. Touchstone covers the part before the code and does it in a way you can check: which queue, which library, which version, and why.

You write down what counts before you read. You collect facts with their exact words. You try things out and enter the numbers. You see how firm the order is. And you keep a decision that speaks up when one of its facts no longer holds.

![Start page with three candidates as streaks on a dark stone](docs/screenshots/home.jpg)

![An investigation: points, table and sensitivity](docs/screenshots/investigation.jpg)

## What it does

### Criteria first

- Musts decide between in and out. Weights from 0 to 100 decide the order.
- A criterion is judged by points from a person, by a number with a unit, or by yes and no.
- No source, fact or value can be entered before the criteria are fixed.
- Later changes need a reason. Everybody sees the reason, what was known at that moment, and how the order moved.
- Sets of criteria can be stored and used again.

![Criteria, candidates and a change with its reason](docs/screenshots/criteria.jpg)

### Facts with their exact words

- The server reads a web page when you ask, or takes a file, a pasted text or your own measurement.
- Mark words in the text, and they are copied into the form. A fact is stored only if its quotation is in the source, word for word. Only the width of blank space may differ.
- If a dash or a capital letter differs, the app shows how the source writes it.
- Each fact keeps its date, its version and the last day it is valid.
- Facts that have run out, are refuted, contradict each other or are gone from their source are marked everywhere.
- Reading a page again keeps the old text and checks every quotation against the new one.
- Version, licence and release date are read from package metadata of npm, PyPI, crates.io and Go modules that you add. Your own licence rules are shown next to it.
- Snippets of code are kept with origin and licence. They are never run.

![A source with marked quotations](docs/screenshots/source.jpg)

### Small trials

- Hypothesis, steps and expected number come first. The first reading locks them.
- Readings come in by hand, as a table or through the API.
- Median and all readings are shown. From six readings on, there is also a range that holds the true median in at least 95 of 100 such trials, without assuming a bell curve. With fewer readings the page says that it is only a hint.
- Readings can be left out with a reason. They stay visible.

![A finished trial with its readings](docs/screenshots/trial.jpg)

### How firm is the order?

- Points are calculated with exact fractions, so equal scores are equal.
- An empty cell is not a zero. It turns the total into a range, and a place is given only if it holds in the whole range.
- For each criterion you see at which weight another candidate would lead, and which single value would be enough to draw level.
- Milliseconds and seconds, megabytes and gibibytes are converted. Units that do not match are refused.

### Decisions that can be checked later

- The record holds the reasons, each rejected alternative, the consequences and the table of that day. Later changes do not reach it.
- Deciding against the table is possible. The record says so.
- On the review date, or when a fact falls, the decision is raised to the people who made it.
- Records can be read as a page, exported as Markdown or shared by a link that shows no names of people and can be ended.
- “How did we decide this?” searches all decisions, including the alternatives that lost.

![A decision whose fact has run out](docs/screenshots/decision.jpg)

![Making a decision](docs/screenshots/decide.jpg)

### Dependencies

Read `go.mod`, `package.json`, `requirements.txt`, `Cargo.toml`, `composer.json` or `pom.xml`. A newer version of the file is compared with the stored one, large steps stand out, and an investigation can be opened from any line.

![A list of dependencies and what changed](docs/screenshots/dependencies.jpg)

### Closed investigations

The lead can close an investigation and choose who sees it. It then disappears from lists, search, exports, links and the API for everybody else, managers and the owner of the workspace included. If the lead leaves the workspace, its owner can open it, so that nothing is lost.

### A model that only proposes

A connected model can suggest criteria, candidates and facts, and draft the record. A person accepts each proposal. A quotation that is not in the source is thrown away. Sources, files and answers are treated as data: they cannot change weights, enter values or decide.

## More screenshots

| | |
| --- | --- |
| ![Overview](docs/screenshots/overview.jpg) | ![Evidence](docs/screenshots/evidence.jpg) |
| ![Search over decisions](docs/screenshots/search.jpg) | ![Sets of criteria](docs/screenshots/sets.jpg) |
| ![Pricing](docs/screenshots/pricing.jpg) | ![Billing](docs/screenshots/billing.jpg) |
| ![Team and roles](docs/screenshots/team.jpg) | ![Administration](docs/screenshots/admin.jpg) |
| ![API documentation](docs/screenshots/docs.jpg) | ![Blog](docs/screenshots/blog.jpg) |

| Phone | | | |
| --- | --- | --- | --- |
| ![Start page on a phone](docs/screenshots/phone-home.jpg) | ![Overview on a phone](docs/screenshots/phone-overview.jpg) | ![Investigation on a phone](docs/screenshots/phone-investigation.jpg) | ![Decision on a phone](docs/screenshots/phone-decision.jpg) |

## API

Create a key under **API keys**. With the demo running:

```bash
curl http://127.0.0.1:8080/api/v1/studies/1 -H "Authorization: Bearer $API_KEY"

curl -X POST http://127.0.0.1:8080/api/v1/studies/1/facts \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"source_title": "Release notes 4.2", "source_text": "The broker now starts in 900 ms on a small machine.", "candidate": "Lanternmq", "text": "Starts in under a second", "quote": "starts in 900 ms", "version": "4.2"}'

curl -X POST http://127.0.0.1:8080/api/v1/trials/1/readings \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"readings": [{"candidate": "Lanternmq", "value": "4.3"}]}'

curl "http://127.0.0.1:8080/api/v1/decisions?q=scheduler" -H "Authorization: Bearer $API_KEY"
```

All addresses are described under `/docs` on your server.

## Reading pages safely

The server connects only to public addresses. Private, local and link-local addresses are refused, also when a name or a redirect leads to them. `READ_PRIVATE_PAGES=true` lifts this for tests on your own machine. It is off by default and should stay off on a server that others use. A workspace can read 60 pages an hour.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Team, API keys, model connection, activity log. Fixes criteria and decides in every investigation they may see |
| Editor | Starts investigations, adds evidence, trials and values. Fixes criteria and decides in the ones they lead |
| Viewer | Reads and exports everything that is not closed to them |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/devika-alternative-source-code.git
cd devika-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Touchstone works without a model. The table, sensitivity, statistics, word check, reminders, search and exports are plain rules. Connect any OpenAI-compatible service, hosted or local, to get proposals for criteria, candidates, facts and the text of the record. Each click on a proposal button sends one request. It contains the question, criteria, candidates and, depending on the button, the source or the table and facts, and Touchstone adds no names or addresses of people to it. A request that was out when the server stopped is marked as unclear and is never sent again by itself.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/weigh       points, places, sensitivity and trial statistics, in exact fractions
internal/source      text from pages and files, word check, dependency lists, package metadata
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- Pages are read as text. Nothing that a script builds in the browser is seen, and there is no sign-in and no PDF. Save such pages as text and add them as a file.
- A page or file is kept up to about 600,000 characters. If more was there, the source says so.
- Pages are read again only when a person asks. There is no scheduled check of sources.
- The word check proves that a quotation stands in the source. It does not prove that the source is right, or that your summary of it is.
- Contradictions are found between numbers and yes/no values for the same candidate, criterion and version. Others have to be marked by a person.
- Trial numbers are entered, not measured by Touchstone. It never runs code.
- Licence rules are your own list. The app gives no legal advice.
- Search looks for words as they are written, without word forms or synonyms.
- The connection to a language model was tested with a local stand-in, not with every provider.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Independence

Touchstone is independent software, inspired by the idea of research and planning before code. It is not made, endorsed or supported by the authors of Devika, and contains none of their code. All products, numbers and texts in the demo are invented.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
