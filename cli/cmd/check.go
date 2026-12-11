package cmd

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"archcore-cli/internal/advisory"

	"github.com/spf13/cobra"
)

func newCheckCmd() *cobra.Command {
	var projectFlag string
	cmd := &cobra.Command{
		Use:   "check [scope...]",
		Short: "Settle the claims in .archcore/ that a lookup can settle, as JSON",
		Long: "check reads every local document and reports, as one JSON object, the claims a lookup settles: " +
			"cited paths that resolve nowhere, line anchors, cited code identifiers and «quoted» interface text " +
			"that no tracked file holds, drafts that code cites as its contract, citations of missing documents, " +
			"document pairs that share text, and code blocks that copy a tracked file. A scope is a document or a " +
			"directory under .archcore/. It also reports machine-specific paths, finished draft plans, documents past " +
			"their type's write size cap (oversize), and dated revision paragraphs (journal). " +
			"Each kind holds at most " + strconv.Itoa(advisory.MaxFindingsPerKind) + " findings; omitted counts the rest.\n\n" +
			"check is a gate: it compares the working tree with the branch's merge base, marks what the branch added as new, " +
			"and exits 1 when a new finding blocks: an unresolved path in a claim document, a line anchor, a machine path, " +
			"or a finished plan. The full report is on stdout either way. IF no base is found, THEN base.error says why " +
			"and every finding counts as new. IF a blocking kind cannot run inside a git repository, THEN check exits 1 " +
			"and names the kind on stderr.",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := resolveProjectRoot(projectFlag, os.Getenv("ARCHCORE_PROJECT_ROOT"))
			if err != nil {
				return err
			}
			report, err := advisory.CheckCorpusFor(cmd.Context(), root, args)
			// A cancelled git query reads as a failed base, so the report would
			// blame findings for a stop the user asked for.
			if cmd.Context().Err() != nil {
				cmd.PrintErrln("archcore check: interrupted, the gate did not finish and no report was written.")
				return ErrAlreadyReported
			}
			if err != nil {
				return err
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetEscapeHTML(false)
			if err := enc.Encode(report); err != nil {
				return err
			}
			if len(report.Blocking) == 0 && len(report.Incomplete) == 0 {
				return nil
			}
			if len(report.Blocking) > 0 {
				cmd.PrintErrln(gateVerdict(report))
			}
			for _, kind := range slices.Sorted(maps.Keys(report.Incomplete)) {
				cmd.PrintErrln(fmt.Sprintf("archcore check: gate incomplete, %s skipped: %s. The full report is on stdout.", kind, report.Incomplete[kind]))
			}
			return ErrAlreadyReported
		},
	}
	cmd.Flags().StringVar(&projectFlag, "project", "",
		"project root to check (default: current directory; env: ARCHCORE_PROJECT_ROOT)")
	return cmd
}

func gateVerdict(report advisory.CorpusCheck) string {
	total := 0
	var kinds []string
	for _, kind := range slices.Sorted(maps.Keys(report.Blocking)) {
		total += report.Blocking[kind]
		kinds = append(kinds, fmt.Sprintf("%s %d", kind, report.Blocking[kind]))
	}
	verdict := fmt.Sprintf("archcore check: gate failed, %d new blocking finding(s): %s. The full report is on stdout.", total, strings.Join(kinds, ", "))
	if report.Base.Error != "" {
		verdict += " Every finding counts as new: " + report.Base.Error + "."
	}
	return verdict
}
