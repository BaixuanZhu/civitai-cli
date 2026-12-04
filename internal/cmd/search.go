package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"civitai-cli/internal/api"
	"civitai-cli/internal/app"
	"civitai-cli/internal/report"
)

// stringListFlag accumulates a repeatable, comma-separated string flag
// (--type lora --type ti, or --type lora,ti).
type stringListFlag struct{ values []string }

// String renders the accumulated values (flag.Value interface).
func (f *stringListFlag) String() string { return strings.Join(f.values, ",") }

// Set splits one flag occurrence on commas and appends the non-empty parts.
func (f *stringListFlag) Set(s string) error {
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			f.values = append(f.values, part)
		}
	}
	return nil
}

// jsonViewFlag is the --view value shared by search and show. It records
// whether the caller set the flag explicitly, so validation can reject a
// view combined with human output or --prompts while the implicit compact
// default stays a no-op. Package-level state is avoided on purpose: the
// value lives on each command's options struct.
type jsonViewFlag struct {
	value string
	set   bool
}

// String renders the current value (flag.Value interface).
func (f *jsonViewFlag) String() string { return f.value }

// Set records one --view occurrence and marks the flag explicit.
func (f *jsonViewFlag) Set(s string) error {
	f.value = s
	f.set = true
	return nil
}

// defaultCompact installs the implicit compact default before registration.
func (f *jsonViewFlag) defaultCompact() {
	if f.value == "" {
		f.value = "compact"
	}
}

// selected validates the flag value and returns "compact" or "full".
// Unknown values (including an explicit empty value) are usage errors that
// must be reported before any request is made.
func (f *jsonViewFlag) selected() (string, error) {
	switch f.value {
	case "compact", "full":
		return f.value, nil
	}
	return "", fmt.Errorf("unknown --view %q; valid values: compact, full", f.value)
}

// searchOptions carries the search-specific flags.
type searchOptions struct {
	types  stringListFlag
	base   string
	sort   string
	period string
	tag    string
	user   string
	limit  int
	view   jsonViewFlag
}

// register binds the search flags to fs.
func (o *searchOptions) register(fs *flag.FlagSet) {
	o.view.defaultCompact()
	fs.Var(&o.view, "view", "JSON view: compact (default) or full (legacy raw items); requires --json")
	fs.Var(&o.types, "type", "model type filter; repeatable or comma-separated (lora, checkpoint, ti, locon, ...)")
	fs.StringVar(&o.base, "base", "", "baseModel filter, comma-separated; unregistered values warn (API applies only the first)")
	fs.StringVar(&o.sort, "sort", "hot", "sort order: hot, highest-rated, most-downloaded, most-liked, most-discussed, most-collected, most-images, newest, oldest, recently-added")
	fs.StringVar(&o.period, "period", "all", "ranking period: day, week, month, year, all")
	fs.StringVar(&o.tag, "tag", "", "exact tag filter")
	fs.StringVar(&o.user, "user", "", "creator username filter")
	fs.IntVar(&o.limit, "limit", 20, "max results (1-100)")
}

// searchHelp is the curated `civ search help` / `-h` page (without the
// shared global block, which writeCommandHelp appends). Legal --sort and
// --period values mirror api/enums.go so the page cannot drift from the
// validation in runSearch.
const searchHelp = `search Civitai models

Usage:
  civ search <query> [flags]

Options:
  --type <list>    Model type filter; repeatable or comma-separated
                   (checkpoint, lora, locon, ti, hypernet, vae, ...)
  --base <list>    BaseModel filter, comma-separated; unregistered values
                   warn, and the API applies only the first
  --sort <order>   hot, highest-rated, most-downloaded, most-liked,
                   most-discussed, most-collected, most-images, newest,
                   oldest, recently-added (default hot)
  --period <p>     Ranking period: day, week, month, year, all (default all)
  --tag <name>     Exact tag filter
  --user <name>    Creator username filter
  --limit <n>      Max results, 1-100 (default 20)
  --view <v>       JSON detail level: compact or full (default compact);
                   requires --json. "full" restores the pre-0.5 raw payload

Examples:
  civ search stocking --type lora --limit 5
  civ search "masterpiece" --sort newest --base sdxl --period month
  civ search "hatsune miku" --type lora --json
`

// Search runs the search command: civ search <query> [flags].
func Search(args []string) {
	var o searchOptions
	execute("search", searchHelp, args, o.register, func(ctx context.Context, g *globals, pos []string) error {
		return runSearch(ctx, g, pos, &o)
	})
}

// runSearch is the pure search implementation (testable without os.Exit).
func runSearch(ctx context.Context, g *globals, pos []string, o *searchOptions) error {
	if len(pos) == 0 {
		return errors.New("search requires a query, e.g. civ search stocking")
	}
	query := strings.Join(pos, " ")
	view, err := o.view.selected()
	if err != nil {
		return err
	}
	if o.view.set && !g.JSON {
		return errors.New("--view requires --json; human output is already a curated summary")
	}
	if o.limit < 1 || o.limit > 100 {
		return fmt.Errorf("--limit must be 1-100 (got %d); the API hard-caps at 100", o.limit)
	}
	sortVal, ok := api.MapSort(o.sort)
	if !ok {
		return fmt.Errorf("unknown --sort %q; valid values: %s", o.sort, strings.Join(api.SortChoices(), ", "))
	}
	periodVal, ok := api.MapPeriod(o.period)
	if !ok {
		return fmt.Errorf("unknown --period %q; valid values: %s", o.period, strings.Join(api.PeriodChoices(), ", "))
	}
	var types []string
	for _, t := range o.types.values {
		v, ok := api.MapType(t)
		if !ok {
			return fmt.Errorf("unknown --type %q; valid values: %s", t, strings.Join(api.TypeChoices(), ", "))
		}
		types = append(types, v)
	}
	bases, err := resolveBaseFilters(o.base)
	if err != nil {
		return err
	}

	raw, err := newAPIClient(g).SearchModels(ctx, api.SearchParams{
		Query:      query,
		Types:      types,
		BaseModels: bases,
		Tag:        o.tag,
		Username:   o.user,
		Sort:       sortVal,
		Period:     periodVal,
		Limit:      o.limit,
	})
	if err != nil {
		return err
	}

	if g.JSON {
		if view == "full" {
			// Legacy escape path: the upstream items array as raw bytes, so
			// number spellings and string escapes never round-trip; compact
			// mode only strips formatting whitespace from those bytes.
			items, err := api.ModelsRawItems(raw)
			if err != nil {
				return err
			}
			return report.WriteRawJSON(g.stdout(), items, g.JSONCompact)
		}
		env, err := api.ParseCompactModels(raw)
		if err != nil {
			return err
		}
		return report.WriteJSON(g.stdout(), env, g.JSONCompact)
	}
	models, err := api.ParseModels(raw)
	if err != nil {
		return err
	}
	// Probe the output mode only on the human path, after decoding, so
	// JSON branches and failure paths never query the console.
	width, console := report.ConsoleWidthFor(g.stdout())
	return renderSearchTable(g.stdout(), models, width, console)
}

// resolveBaseFilters canonicalizes the comma-separated --base list.
// Unregistered values warn but pass through (the API returns no matches
// for them rather than erroring). Verified live 2026-11-22: the API
// applies only the FIRST baseModels value, so extras are dropped with a
// warning instead of silently misleading the user.
func resolveBaseFilters(base string) ([]string, error) {
	var bases []string
	for _, b := range strings.Split(base, ",") {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		if canon, ok := api.CanonicalBaseModel(b); ok {
			bases = append(bases, canon)
		} else {
			app.Warnf("baseModel %q is not in the verified platform list (see civ search --help); the API will likely return no matches", b)
			bases = append(bases, b)
		}
	}
	if len(bases) > 1 {
		app.Warnf("the API applies only the first baseModel filter (%q); ignoring %s", bases[0], strings.Join(bases[1:], ", "))
		bases = bases[:1]
	}
	return bases, nil
}

// searchCaps holds the flexible column budgets of the search table.
type searchCaps struct {
	name    int
	typ     int
	base    int
	creator int
}

// searchLayout budgets the nine search columns for the terminal width.
// Fixed columns: ID 7, DL 6, RATIO 6, UPDATED 10, NSFW 4; tabwriter adds
// padding 2 between the nine columns (16 total). NAME gets the remainder
// (capped at 48); on narrow terminals CREATOR/BASE/TYPE shrink to their
// floors (7/8/4) so NAME keeps at least 12 cells. Below ~68 columns the
// table cannot fit and mild overflow is accepted (nine columns is the
// plan's fixed contract).
func searchLayout(width int) searchCaps {
	const fixed = 7 + 6 + 6 + 10 + 4 + 16 // ID DL RATIO UPDATED NSFW + gaps
	c := searchCaps{name: 48, typ: 6, base: 11, creator: 12}
	rem := width - fixed - c.typ - c.base - c.creator
	if rem >= 12 {
		c.name = min(rem, 48)
		return c
	}
	c.creator, c.base, c.typ = 7, 8, 4
	c.name = max(width-fixed-c.typ-c.base-c.creator, 12)
	return c
}

// renderSearchTable prints the plan's search table:
// ID NAME TYPE BASE DL RATIO UPDATED NSFW CREATOR.
// UPDATED is the newest version publishedAt (model items carry no
// updatedAt field — verified live 2026-11-22). After the table (or after
// "No models found." for an empty result) it appends the returned/base
// coverage footer computed by api.SummarizeSearchModels over the same
// models, so human and compact JSON output report identical facts.
//
// width and console come from report.ConsoleWidthFor and steer only the
// NAME cell: a successful console query keeps the width-based rune cap,
// while non-TTY output (console == false) writes each name verbatim so
// redirected or piped tables never ellipsize it — those rows may exceed
// 80 columns. Every other column keeps its width-derived cap in both
// modes, and no zero/negative cap is ever passed to report.Truncate as
// an "unlimited" sentinel (Truncate(s, 0) means "").
func renderSearchTable(w io.Writer, models []api.Model, width int, console bool) error {
	if len(models) == 0 {
		if _, err := fmt.Fprintln(w, "No models found."); err != nil {
			return err
		}
		return writeSearchSummary(w, api.SummarizeSearchModels(models))
	}
	caps := searchLayout(width)
	tw := report.NewTableWriter(w)
	fmt.Fprintln(tw, "ID\tNAME\tTYPE\tBASE\tDL\tRATIO\tUPDATED\tNSFW\tCREATOR")
	for _, m := range models {
		name := m.Name
		if console {
			name = report.Truncate(m.Name, caps.name)
		}
		base := "-"
		if len(m.BaseModels) > 0 {
			base = strings.Join(m.BaseModels, ",")
		} else if len(m.ModelVersions) > 0 {
			base = m.ModelVersions[0].BaseModel
		}
		nsfw := "-"
		if m.NSFW {
			nsfw = "Yes"
		}
		updated := report.DateText(latestPublishedAt(m))
		if updated == "" {
			updated = "-"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			m.ID,
			name,
			report.Truncate(report.DisplayType(m.Type), caps.typ),
			report.Truncate(base, caps.base),
			report.CompactNumber(m.Stats.DownloadCount),
			report.RatioText(m.Stats.ThumbsUpCount, m.Stats.ThumbsDownCount),
			updated,
			nsfw,
			report.Truncate(m.Creator.Username, caps.creator),
		)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	return writeSearchSummary(w, api.SummarizeSearchModels(models))
}

// searchSummaryHumanBaseLimit caps how many sorted base-coverage
// categories the human footer names; the remainder is reported as an
// overflow count pointing at --json, which always carries the full list.
const searchSummaryHumanBaseLimit = 8

// writeSearchSummary appends the two-line search summary footer to the
// same stdout writer as the table: an explicit reconciliation line (even
// when every counter is zero) and the sorted base coverage as name=count
// pairs, "none" when no base was observed. Only the human category list is
// windowed to searchSummaryHumanBaseLimit entries; emitted names stay
// verbatim. Writer errors propagate to the command error path.
func writeSearchSummary(w io.Writer, s api.SearchResultSummary) error {
	if _, err := fmt.Fprintf(w, "Returned: %d; multi-base models: %d; models without base: %d\n",
		s.Returned, s.ModelsWithMultipleBases, s.ModelsWithoutBase); err != nil {
		return err
	}
	if len(s.BaseCoverage) == 0 {
		_, err := fmt.Fprintln(w, "Base coverage: none")
		return err
	}
	shown := s.BaseCoverage
	more := 0
	if len(shown) > searchSummaryHumanBaseLimit {
		more = len(shown) - searchSummaryHumanBaseLimit
		shown = shown[:searchSummaryHumanBaseLimit]
	}
	parts := make([]string, len(shown))
	for i, c := range shown {
		parts[i] = fmt.Sprintf("%s=%d", c.BaseModel, c.Models)
	}
	line := "Base coverage: " + strings.Join(parts, "; ")
	if more > 0 {
		line += fmt.Sprintf("; +%d more (use --json for all)", more)
	}
	_, err := fmt.Fprintln(w, line)
	return err
}

// latestPublishedAt returns the newest version publishedAt of a model
// (ISO8601 strings compare lexicographically), or "" when none exists.
func latestPublishedAt(m api.Model) string {
	latest := ""
	for _, v := range m.ModelVersions {
		if v.PublishedAt > latest {
			latest = v.PublishedAt
		}
	}
	return latest
}
