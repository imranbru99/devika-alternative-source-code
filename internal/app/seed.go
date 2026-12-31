package app

import (
	"context"
	"fmt"
	"strconv"

	"github.com/imranbru99/devika-alternative-source-code/internal/platform"
)

// form answers like a filled-in form.
func form(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

const lanternDocs = `Lanternmq 4.2, operating guide

Lanternmq is a message broker in a single program. It keeps its data in one folder and needs no other service.

Durability
Every message is written to disk before the sender gets an answer. After a restart, delivery goes on with the first message that was not confirmed.

Retention
Messages are kept for seven days by default. The time can be set for each queue, from one hour to one year.

Capacity
On a machine with two cores and 4 GB of memory, a single node handles 5000 messages/s with a size of 1 kB. Larger messages lower this number roughly in proportion.

Upgrades
Minor versions can be exchanged while the broker runs. A new major version needs a stop and a conversion of the data folder, which takes about a minute for each 10 GB.`

const lanternMeta = `{
  "name": "lanternmq",
  "dist-tags": {"latest": "4.2.0"},
  "license": "Apache-2.0",
  "time": {"4.2.0": "2026-04-14T09:30:00.000Z"},
  "repository": {"type": "git", "url": "https://code.example.org/lanternmq"}
}`

const tideDocs = `Tidewater 1.8 handbook

Tidewater is a log of messages for many readers. A cluster consists of three nodes or more, and each node needs its own disk.

Licence
Tidewater is published under the MIT licence.

Durability
A message counts as stored as soon as two nodes have written it to disk.

Throughput
A cluster of three nodes takes in 9000 messages/s in our test, with messages of 1 kB.

Operation
Plan one afternoon each month for updates and for moving data between nodes.`

const ourLoad = `Load test on the staging machines, two cores, 8 GB, messages of 1 kB, ten minutes each.

Tidewater 1.8 with three nodes: 5200 messages/s before the backlog began to grow.
Table in our database, one row for each message, 20 workers: 3000 messages/s. The database was at 70 % load.

The order service sends 40 messages/s today and 310 messages/s on the busiest evening of the year.`

const tableNote = `How the table would work, from the talk with the database team.

Orders and messages are written in one transaction, so no message can get lost between the two.
The table is part of the nightly backup, and nobody has to learn a new service.
Finished rows are deleted every hour by a job that already exists.`

const cronDocs = `Cronwheel, price list and requirements

Cronwheel needs a PostgreSQL database of its own, version 14 or newer.
Up to 50 jobs are free of charge. This offer is valid for twelve months from publication.
Failed jobs are repeated up to five times, with a growing pause between the attempts.`

const timerNote = `Notes on system timers, tried out on the backup machine.

A timer that was missed because the machine was off is started right after the next boot.
The output of every run is kept in the system journal for 30 days.
A failed run starts a second unit that sends a mail to the team.`

const goModOld = `module example.org/orders

go 1.27

require (
	example.org/ledgerkit v1.12.0
	example.org/slatecache v2.4.1
	example.org/tidewater v1.8.2
	example.org/routeplan v0.9.3
)

require (
	example.org/bytepool v1.0.4 // indirect
	example.org/clockwork v0.3.0 // indirect
)
`

const goModNew = `module example.org/orders

go 1.27

require (
	example.org/ledgerkit v1.12.2
	example.org/slatecache v3.0.0
	example.org/tidewater v1.8.2
	example.org/routeplan v0.10.0
	example.org/mailslip v1.1.0
)

require (
	example.org/bytepool v1.0.4 // indirect
)
`

// Seed fills the demo workspace. All products, numbers and texts in it are invented.
func Seed(a *platform.App, ws, owner int64) error {
	s := newService(context.Background(), a)
	const day = int64(86400)
	start := platform.Now()
	clock := start
	s.now = func() int64 { return clock }
	ago := func(days int64) { clock = start - days*day }
	who := func(email, role string) *ctx {
		u, _ := a.DB.One("SELECT * FROM users WHERE email=?", email)
		w, _ := a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
		return &ctx{App: a, User: u, WS: w, Role: role}
	}
	olivia, mahin, elena := who("owner@demo.test", "owner"), who("manager@demo.test", "manager"), who("editor@demo.test", "editor")
	var failed error
	must := func(err error) {
		if failed == nil && err != nil {
			failed = err
		}
	}
	do := func(c *ctx, id int64, fn func(*act) error) {
		if failed == nil {
			must(s.do(c, id, fn))
		}
	}
	id := func(table string, study int64, field, v string) int64 {
		return a.DB.Int("SELECT id FROM "+table+" WHERE study_id=? AND "+field+"=? ORDER BY id DESC LIMIT 1", study, v)
	}
	source := func(c *ctx, study int64, kind, title, text, version string) int64 {
		n := int64(0)
		do(c, study, func(x *act) error {
			d, err := read([]byte(text), "text/plain; charset=utf-8", title)
			if err == nil {
				n, err = x.addSource(kind, "", d, form("title", title, "version", version))
			}
			return err
		})
		return n
	}
	fact := func(c *ctx, study, src int64, cand, crit string, kv ...string) int64 {
		n := int64(0)
		do(c, study, func(x *act) error {
			r, err := x.part("sources", src)
			if err != nil {
				return err
			}
			f := append([]string{"candidate", strconv.FormatInt(id("candidates", study, "name", cand), 10)}, kv...)
			if crit != "" {
				f = append(f, "criterion", strconv.FormatInt(id("criteria", study, "title", crit), 10))
			}
			n, err = x.addFact(r, form(f...), false)
			return err
		})
		return n
	}
	mark := func(c *ctx, study int64, cand, crit, value, unit, why string, fact int64) {
		do(c, study, func(x *act) error {
			return x.mark(id("criteria", study, "title", crit), id("candidates", study, "name", cand), Row{"value": value, "unit": unit, "why": why, "fact_id": fact}, 0)
		})
	}

	// sets of criteria and licence rules
	ago(300)
	for _, r := range [][3]string{
		{"Services we run ourselves", "Databases, queues, search and the like", "must | Licence allows our use | yes/no | We sell the product that contains it.\nmust | Survives a restart without loss | yes/no\n30 | Speed | 100 ms to 5 ms\n50 | Little upkeep | points | Four people look after everything.\n20 | Room to grow | 200 messages/s to 5000 messages/s"},
		{"Libraries in our code", "Anything that ends up in the program", "must | Licence allows our use | yes/no\nmust | Last release | <= 12 months\n40 | Easy to replace later | points\n30 | Quality of the documentation | points\n30 | Size of the download | 20 MB to 1 MB"},
	} {
		_, err := a.DB.Insert("criteria_sets", Row{"workspace_id": ws, "created_by": owner, "name": r[0], "purpose": r[1], "criteria": r[2], "created_at": clock, "updated_at": clock})
		must(err)
	}
	for _, r := range [][3]string{{"MIT", "allowed", ""}, {"Apache-2.0", "allowed", "Keep the NOTICE file."}, {"BSD-3-Clause", "allowed", ""}, {"MPL-2.0", "ask first", "Changes to its files have to be published."}, {"AGPL-3.0-only", "not allowed", "Our service is used over a network."}} {
		_, err := a.DB.Insert("licence_rules", Row{"workspace_id": ws, "created_by": owner, "name": r[0], "verdict": r[1], "note": r[2], "created_at": clock, "updated_at": clock})
		must(err)
	}
	ago(120)
	list, _, err := s.putList(mahin, 0, "Order service", "go.mod", goModOld)
	must(err)
	ago(6)
	_, _, err = s.putList(mahin, list, "", "go.mod", goModNew)
	must(err)

	// 1: in the middle of the evidence
	ago(24)
	q, err := s.begin(olivia, form("title", "Queue for the order service", "question", "Which queue carries the messages between the order service and the warehouse?", "background", "Today the order service calls the warehouse directly. When the warehouse is down, orders wait in a file and somebody sends them again by hand.\nWe expect ten times as many messages in two years.", "dep", "example.org/tidewater", "set", "1",
		"candidates", "A table in our database: No new service, the same backup.\nLanternmq: One program, one folder.\nTidewater: The log we already use for reports.\nCourier Cloud: A hosted service."), false)
	must(err)
	do(olivia, q, func(x *act) error {
		return x.Run("UPDATE candidates SET version=CASE name WHEN 'Lanternmq' THEN '4.2' WHEN 'Tidewater' THEN '1.8' ELSE '' END WHERE study_id=?", q)
	})
	ago(23)
	do(olivia, q, func(x *act) error { return x.fix() })
	ago(21)
	do(mahin, q, func(x *act) error {
		if err := x.Run("UPDATE candidates SET out=? WHERE id=?", "Order data has to stay on our own machines.", id("candidates", q, "name", "Courier Cloud")); err != nil {
			return err
		}
		return x.log("ruled out Courier Cloud", "Order data has to stay on our own machines.", "")
	})
	const table, lantern, tide = "A table in our database", "Lanternmq", "Tidewater"
	const licence, restart, speed, upkeep, growth = "Licence allows our use", "Survives a restart without loss", "Speed", "Little upkeep", "Room to grow"
	docs := source(elena, q, "file", "Lanternmq operating guide", lanternDocs, "4.2")
	meta := source(elena, q, "file", "Lanternmq package metadata", lanternMeta, "4.2")
	hand := source(elena, q, "file", "Tidewater handbook", tideDocs, "1.8")
	f1 := fact(elena, q, docs, lantern, restart, "text", "Messages are on disk before the sender gets an answer", "quote", "Every message is written to disk before the sender gets an answer.", "value", "1")
	f2 := fact(elena, q, docs, lantern, growth, "text", "One node takes 5,000 messages a second", "quote", "a single node handles 5000 messages/s with a size of 1 kB", "value", "5000", "unit", "messages/s")
	fact(elena, q, docs, lantern, "", "text", "Messages disappear after a week unless we set another time", "quote", "Messages are kept for seven days by default.")
	f3 := fact(elena, q, meta, lantern, licence, "text", "Published under Apache 2.0", "quote", `"license": "Apache-2.0"`, "value", "1")
	f4 := fact(elena, q, hand, tide, licence, "text", "Published under the MIT licence", "quote", "Tidewater is published under the MIT licence.", "value", "1")
	f5 := fact(elena, q, hand, tide, restart, "text", "Two nodes write each message to disk", "quote", "A message counts as stored as soon as two nodes have written it to disk.", "value", "1")
	fact(elena, q, hand, tide, growth, "text", "Three nodes take 9,000 messages a second, says the maker", "quote", "takes in 9000 messages/s in our test", "value", "9000", "unit", "messages/s")
	f6 := fact(elena, q, hand, tide, upkeep, "text", "The handbook asks for an afternoon of care each month", "quote", "Plan one afternoon each month for updates and for moving data between nodes.")
	ago(16)
	load := source(mahin, q, "note", "Our load test on staging", ourLoad, "1.8")
	f7 := fact(mahin, q, load, tide, growth, "text", "On our machines three nodes manage 5,200 messages a second", "quote", "Tidewater 1.8 with three nodes: 5200 messages/s before the backlog began to grow.", "value", "5200", "unit", "messages/s")
	f8 := fact(mahin, q, load, table, growth, "text", "3,000 messages a second with 20 workers", "quote", "20 workers: 3000 messages/s", "value", "3000", "unit", "messages/s")
	talk := source(mahin, q, "note", "Talk with the database team", tableNote, "")
	f9 := fact(mahin, q, talk, table, restart, "text", "Order and message are stored together or not at all", "quote", "Orders and messages are written in one transaction", "value", "1")
	mark(elena, q, lantern, licence, "1", "", "", f3)
	mark(elena, q, lantern, restart, "1", "", "", f1)
	mark(elena, q, lantern, growth, "5000", "messages/s", "", f2)
	mark(elena, q, tide, licence, "1", "", "", f4)
	mark(elena, q, tide, restart, "1", "", "", f5)
	mark(mahin, q, tide, growth, "5200", "messages/s", "Our own number, not the one of the maker.", f7)
	mark(mahin, q, table, growth, "3000", "messages/s", "", f8)
	mark(mahin, q, table, restart, "1", "", "", f9)
	mark(mahin, q, table, licence, "1", "", "It is the database we already run.", 0)
	ago(12)
	trial := func(c *ctx, study int64, kv ...string) int64 {
		n := int64(0)
		do(c, study, func(x *act) (err error) { n, err = x.newTrial(form(kv...)); return })
		return n
	}
	readings := func(c *ctx, study, t int64, cand string, vs ...string) {
		do(c, study, func(x *act) error {
			r, err := x.part("trials", t)
			if err != nil {
				return err
			}
			in := []Row{}
			for _, v := range vs {
				in = append(in, Row{"candidate": cand, "value": v})
			}
			return x.addReadings(r, in, "table")
		})
	}
	t1 := trial(mahin, q, "title", "Back after a restart", "hypothesis", "Delivery goes on within five seconds after the machine is started again.", "steps", "1. Put 10,000 messages into the queue.\n2. Pull the plug of the machine.\n3. Start it again and measure from the login prompt to the first delivered message.", "unit", "s", "bound", "5")
	readings(mahin, q, t1, table, "1.3", "1.1", "1.6", "1.2")
	readings(mahin, q, t1, lantern, "4.4", "3.9", "5.2", "4.1")
	t2 := trial(elena, q, "title", "From order to warehouse", "hypothesis", "Half of the messages arrive within 50 ms at the load of our busiest evening.", "steps", "1. Send 310 messages/s for ten minutes from the staging order service.\n2. Write down the median time from sending to receiving for each minute.\n3. Leave out the first two minutes.", "unit", "ms", "bound", "50")
	ago(9)
	readings(elena, q, t2, table, "41.8", "43.5", "39.9", "42.2", "44.1", "40.7", "42.6", "61.0")
	readings(elena, q, t2, lantern, "9.4", "9.9", "10.3", "9.1", "9.6", "9.8", "9.2", "9.7")
	do(elena, q, func(x *act) error {
		return x.Run("UPDATE readings SET left_out='A backup was running on the database in that minute.' WHERE trial_id=? AND value='61.0'", t2)
	})
	do(elena, q, func(x *act) error {
		if err := x.Run("UPDATE trials SET status='done',verdict='held',conclusion='Both keep to 50 ms. Lanternmq is about four times as fast, but nobody waits for these messages at a screen.',closed_at=? WHERE id=?", clock, t2); err != nil {
			return err
		}
		return x.log("finished the trial “From order to warehouse”", "Both keep to 50 ms.", "")
	})
	mark(elena, q, table, speed, "42.2", "ms", "Median of 7 readings in the trial “From order to warehouse”.", 0)
	mark(elena, q, lantern, speed, "9.65", "ms", "Median of 8 readings in the trial “From order to warehouse”.", 0)
	ago(5)
	mark(olivia, q, table, upkeep, "9", "", "Backup, monitoring and the people who know it are there. One more job to delete old rows.", 0)
	mark(olivia, q, lantern, upkeep, "5", "", "One more program to update and to watch, but only one.", 0)
	mark(olivia, q, tide, upkeep, "3", "", "Three nodes and an afternoon each month.", f6)
	do(olivia, q, func(x *act) error {
		w := id("criteria", q, "title", speed)
		r, err := x.part("criteria", w)
		if err != nil {
			return err
		}
		return x.putCriterion(func(k string) string {
			if v := form("id", strconv.FormatInt(w, 10), "weight", "25", "reason", "Nobody waits for these messages at a screen, as the trial has shown.")(k); v != "" {
				return v
			}
			return r.S(k)
		})
	})
	do(elena, q, func(x *act) error {
		_, err := x.Insert("snippets", Row{"study_id": q, "user_id": x.uid, "title": "Take the next message without waiting for others", "language": "SQL", "origin": "Our wiki, page “Work queues”", "licence": "our own", "note": "Runs in the same transaction as the work itself.", "code": "SELECT id, body FROM messages\nWHERE done_at IS NULL\nORDER BY id\nLIMIT 1\nFOR UPDATE SKIP LOCKED;", "created_at": clock})
		return err
	})

	// 2: decided long ago, and one of its facts has run out
	ago(380)
	j, err := s.begin(mahin, form("title", "Where the nightly jobs run", "question", "Which scheduler starts our 14 nightly jobs, and who notices when one fails?", "background", "The jobs start from a script that one person knows.", "candidates", "System timers\nCronwheel: A service with its own page\nA scheduler inside the order service"), false)
	must(err)
	for _, k := range [][]string{
		{"title", "A failed job is noticed", "must", "1", "kind", "yesno", "why", "In March nobody saw for nine days that the backup had stopped."},
		{"title", "Little upkeep", "weight", "60", "kind", "scale"},
		{"title", "Cost", "weight", "25", "kind", "number", "unit", "EUR", "zero", "100", "ten", "0", "why", "For each month, with 14 jobs."},
		{"title", "Overview of all runs", "weight", "15", "kind", "scale"},
	} {
		do(mahin, j, func(x *act) error { return x.putCriterion(form(append(k, "id", "0")...)) })
	}
	ago(379)
	do(mahin, j, func(x *act) error { return x.fix() })
	ago(374)
	cron := source(elena, j, "file", "Cronwheel price list", cronDocs, "")
	timers := source(mahin, j, "note", "Notes on system timers", timerNote, "")
	c1 := fact(elena, j, cron, "Cronwheel", "Little upkeep", "text", "It needs a database of its own", "quote", "Cronwheel needs a PostgreSQL database of its own, version 14 or newer.")
	c2 := fact(elena, j, cron, "Cronwheel", "Cost", "text", "Free of charge for our 14 jobs, for one year", "quote", "Up to 50 jobs are free of charge. This offer is valid for twelve months from publication.", "value", "0", "unit", "EUR", "until", addDays(s.today(a.DB, owner), 365))
	c3 := fact(elena, j, cron, "Cronwheel", "A failed job is noticed", "text", "Failed jobs are repeated and shown", "quote", "Failed jobs are repeated up to five times", "value", "1")
	c4 := fact(mahin, j, timers, "System timers", "A failed job is noticed", "text", "A failed run sends a mail to the team", "quote", "A failed run starts a second unit that sends a mail to the team.", "value", "1")
	c5 := fact(mahin, j, timers, "System timers", "Overview of all runs", "text", "The output of 30 days is in the journal", "quote", "The output of every run is kept in the system journal for 30 days.")
	const st, cw, in = "System timers", "Cronwheel", "A scheduler inside the order service"
	mark(mahin, j, st, "A failed job is noticed", "1", "", "", c4)
	mark(elena, j, cw, "A failed job is noticed", "1", "", "", c3)
	mark(mahin, j, in, "A failed job is noticed", "1", "", "We would write it ourselves.", 0)
	mark(mahin, j, st, "Little upkeep", "9", "", "It is part of the system on every machine.", 0)
	mark(elena, j, cw, "Little upkeep", "5", "", "", c1)
	mark(mahin, j, in, "Little upkeep", "4", "", "Our own code, our own mistakes.", 0)
	mark(mahin, j, st, "Cost", "0", "EUR", "Part of the system.", 0)
	mark(elena, j, cw, "Cost", "0", "EUR", "", c2)
	mark(mahin, j, in, "Cost", "0", "EUR", "Only our time.", 0)
	mark(mahin, j, st, "Overview of all runs", "5", "", "", c5)
	mark(elena, j, cw, "Overview of all runs", "9", "", "One page with every run and its duration.", 0)
	mark(mahin, j, in, "Overview of all runs", "3", "", "There would be a log.", 0)
	ago(370)
	no := func(cand string) string { return fmt.Sprintf("reject_%d", id("candidates", j, "name", cand)) }
	do(mahin, j, func(x *act) error {
		return x.decide(form("candidate", strconv.FormatInt(id("candidates", j, "name", st), 10),
			"reasons", "The timers are on every machine already and need no care. A failed run sends a mail to all of us, which was the reason for this question.\n\nThe better overview of Cronwheel does not outweigh a database that somebody has to look after.",
			"consequences", "Each job gets a unit file in the repository of the machine it runs on.\nThere is no single page with all runs. Whoever wants to know asks the journal.\nThe old script is deleted once all 14 jobs have run for a week.",
			"review_on", addDays(s.today(a.DB, owner), 425),
			no(cw), "One more database to run for 14 jobs. Worth another look if we have more than 50.",
			no(in), "A job that watches the order service must not live inside it."), nil)
	})

	// 3: just asked
	ago(4)
	m, err := s.begin(mahin, form("title", "Move example.org/slatecache to v3.0.0", "question", "How do we move from slatecache 2.4 to 3.0, and is it worth it now?", "dep", "example.org/slatecache", "candidates", "Stay with 2.4: Corrections until the end of next year\nMove now\nMove after the busy season"), false)
	must(err)
	do(mahin, m, func(x *act) error {
		return x.putCriterion(form("id", "0", "title", "No loss of stored sessions", "must", "1", "kind", "yesno"))
	})
	do(mahin, m, func(x *act) error {
		return x.putCriterion(form("id", "0", "title", "Days of work", "weight", "60", "kind", "number", "unit", "d", "zero", "15", "ten", "0"))
	})

	// 4: closed to others
	ago(3)
	p, err := s.begin(elena, form("title", "Replace the image library", "question", "Which library makes our product pictures small enough, and is it safe with uploads?", "set", "2", "candidates", "Keep what we have\nPicsieve"), true)
	must(err)
	do(elena, p, func(x *act) error {
		return x.Run("INSERT INTO study_people(study_id,user_id) VALUES(?,?)", p, mahin.UID())
	})
	if failed != nil {
		return failed
	}
	clock = start
	// the timestamps of the last change follow the story, not the moment of loading
	for n, d := range map[int64]int64{q: 5, j: 370, m: 4, p: 3} {
		if _, err := a.DB.Run("UPDATE studies SET touched_at=? WHERE id=?", start-d*day, n); err != nil {
			return err
		}
	}
	s.tick(context.Background())
	for i, r := range posts {
		if _, err := a.DB.Insert("posts", Row{"slug": r[0], "title": r[1], "summary": r[2], "body": r[3], "published": 1, "created_at": start - int64(40-18*i)*day}); err != nil {
			return err
		}
	}
	return nil
}

var posts = [][4]string{
	{"fix-the-criteria-first", "Fix the criteria before you read the first page", "Whoever reads first and weighs later tends to weigh what was read.", `Most comparisons of tools begin with a search. An hour later there are twelve open pages, one of them had a very good diagram, and "good diagrams" has quietly become a criterion.

The order matters. If you write down what counts before you read, a page can only answer your questions. If you write it down afterwards, the page has already chosen the questions for you.

Start with the musts. A must decides between in and out and needs no weight: a licence you can live with, data that stays in your own building, a restart that loses nothing. Three or four are plenty. If everything is a must, you are not choosing, you are describing the tool you already have in mind.

Then the weights. Numbers from 0 to 100 look more exact than they are, so check them from the other side: at which weight would the order change? If speed has to count twice as much as today before another candidate leads, you can stop arguing about whether it should be 25 or 30.

You will change your mind along the way, and that is fine. A trial shows that nobody waits for the messages at a screen, so speed counts less. Write down the change, the reason and what you knew at that moment. In a year, somebody will ask why the fast one lost, and that line is the answer.`},
	{"six-readings", "Why six readings, and not three", "A small rule that keeps a quick measurement honest.", `You measure two queues three times each. One takes 41, 43 and 40 milliseconds, the other 38, 44 and 39. Which one is faster? You cannot know, and with three readings no formula will change that.

The usual way out is an average with a plus and minus. It assumes that your readings are spread like a bell, and times almost never are. They have a floor and a long tail: most requests are quick, and now and then one waits for a disk.

There is a method without that assumption, and it is mostly counting. Take the readings in order. Each of them lies above or below the true median with the same chance, like a coin that falls on one of two sides. If all of your readings were on the same side of the true median, your smallest and largest reading would miss it.

With three readings that happens in one of four cases. With five it is one in sixteen, still more than 5 %. With six readings it is one in thirty-two. So from six readings on, you can say: the true median lies between the smallest and the largest, and this statement is right in at least 95 of 100 such trials.

More readings make the range narrower, because you can leave out some at both ends. If the ranges of two candidates do not touch, the difference is clear. If they overlap, say so, and either measure more or let something else decide.

One more habit helps: write down the number you expect before you measure. It takes a minute, and it is the only way to be surprised.`},
}
