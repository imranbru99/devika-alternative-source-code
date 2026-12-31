package app

import "github.com/imranbru99/devika-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Touchstone", Tagline: "Technical choices you can check later",
	Description: "Touchstone is a self-hosted desk for technical investigations. Fix what counts, collect facts with exact quotations, run small trials, see how firm the order is, and keep a decision that tells you when it no longer holds.",
	Repo:        "https://github.com/imranbru99/devika-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "check", Title: "Criteria before evidence", Text: "Write down musts and weights, then fix them. Whoever changes one later gives a reason, and the page shows what was known at that moment and how the order moved."},
		{Icon: "file", Title: "Facts with their exact words", Text: "The server reads a page when you ask, or takes a file or your own notes. A fact is only stored if its quotation is in the source, word for word, with date and version."},
		{Icon: "bell", Title: "Facts that go bad", Text: "A fact can run out, be refuted, be contradicted, or vanish from its source. It is marked everywhere, and each decision that rests on it raises its hand."},
		{Icon: "play", Title: "Small trials", Text: "Write down what you expect and the steps, then enter the numbers by hand, as a table or through the API. The first reading locks the expectation."},
		{Icon: "chart", Title: "How firm is the order?", Text: "The table is calculated exactly. It shows at which weight somebody else would lead, and which single value would be enough to change the outcome."},
		{Icon: "book", Title: "Records with a review date", Text: "Reasons, rejected alternatives, consequences and the table of that day, as a page, as Markdown or as a link. On the review date it asks whether it still holds."},
		{Icon: "layers", Title: "From your list of dependencies", Text: "Read go.mod, package.json, requirements.txt, Cargo.toml, composer.json or pom.xml, compare two versions, and open an investigation from any line."},
		{Icon: "search", Title: "“How did we decide this?”", Text: "One search over all decisions, their reasons and the alternatives that lost. Closed investigations stay invisible to others there too."},
		{Icon: "brain", Title: "A model that only proposes", Text: "If you connect one, it suggests criteria, candidates, facts and a draft of the record. Its quotations are checked against the source, and people decide."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need a language model?", A: "No. Criteria, facts, trials, the table, sensitivity, records, reminders and dependency lists are plain rules on your own server. A model adds proposals, which a person accepts one by one. Any OpenAI-compatible service or a local one works."},
		{Q: "Does Touchstone write or run code?", A: "No. It covers the part before the code: finding out what to use, and why. Snippets are stored as text with their origin and licence. Trials run on your machines, and you enter the numbers."},
		{Q: "How exact does a quotation have to be?", A: "Every character counts. Only the width of blank space may differ, because pages break lines in different places. If a quotation differs in a dash or a capital letter, Touchstone shows you how the source writes it."},
		{Q: "What if a page changes?", A: "Ask for it to be read again. The old text is kept, quotations that are still there move to the new reading, and the others are marked as gone. Pages are only read when somebody asks."},
		{Q: "What happens to empty cells in the table?", A: "They are not counted as zero. The total becomes a range from the worst to the best case, and a place is only given if it holds in the whole range."},
		{Q: "How honest are the trial statistics?", A: "They show the median and all readings. From six readings on, they add a range that holds the true median in at least 95 of 100 such trials, without assuming a bell curve. With fewer readings they say that it is only a hint."},
		{Q: "Which pages can the server read?", A: "Public web pages with text. It refuses private and local addresses, also behind a redirect, and does not run scripts, sign in or read PDF files. Save those as text and add them as a file."},
		{Q: "Who sees an investigation?", A: "Everybody in the workspace, unless its lead closes it and chooses the people. Even managers do not see a closed one they are not part of. If the lead leaves, the owner of the workspace can open it."},
		{Q: "Is it connected to Devika?", A: "No. Touchstone is independent software built around a related idea: research and planning before code. It is not made or endorsed by the authors of Devika."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Pebble", Blurb: "For trying it with a real question.", Limits: map[string]int64{"studies": 5, "lists": 2, "sets": 5, "requests": 50, "seats": 3}, Perks: []string{"5 open investigations", "2 lists of dependencies", "50 model requests a month", "3 seats"}},
		{Key: "team", Name: "Slab", Blurb: "For a team that chooses often.", Price: 1900, Limits: map[string]int64{"studies": 50, "lists": 30, "sets": 100, "requests": 2000, "seats": 15}, Perks: []string{"50 open investigations", "30 lists of dependencies", "2,000 model requests a month", "15 seats"}},
		{Key: "large", Name: "Quarry", Blurb: "For organisations.", Price: 6900, Limits: map[string]int64{"studies": -1, "lists": -1, "sets": -1, "requests": -1, "seats": -1}, Perks: []string{"Unlimited investigations", "Unlimited lists", "Unlimited model requests", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/studies", Label: "Investigations", Icon: "search", Min: "viewer"}, {Href: "/app/decisions", Label: "Decisions", Icon: "book", Min: "viewer"}, {Href: "/app/lists", Label: "Dependencies", Icon: "layers", Min: "viewer"}, {Href: "/app/criteria_sets", Label: "Criteria sets", Icon: "list", Min: "viewer"}, {Href: "/app/licence_rules", Label: "Licence rules", Icon: "shield", Min: "viewer"},
	},
	Metrics: map[string]string{"requests": "model requests"},
	About: []string{
		"A touchstone is a piece of dark slate. Rub gold on it and it leaves a streak, and the streak shows how pure the metal is, whatever the seller says.",
		"Teams choose libraries, queues and databases every month. The reasons live in a chat that nobody finds again, and when the facts change, nobody notices. Touchstone keeps the criteria, the exact words, the numbers and the decision in one place, and speaks up when one of them no longer holds.",
	},
	DocsIntro: "Read investigations and decisions, add facts and send readings from your own programs.",
}
