// Command extract-eval measures model-based finding extraction on data rooms
// the system has not seen. It needs ANTHROPIC_API_KEY (and optionally
// ACCRETA_MODEL); every run is billed by the model provider.
//
//	go run ./cmd/extract-eval -dir eval/extraction-sample -min-precision 0.7 -min-recall 0.6
//
// Data-room format: see internal/eval/extraction.go. Exit status 1 when a
// threshold is missed, so CI can gate on it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/zensar/accreta/internal/eval"
	"github.com/zensar/accreta/internal/llm"
)

func main() {
	dir := flag.String("dir", "eval/extraction-sample", "data-room directory: one sub-directory per case with expected.json")
	minP := flag.Float64("min-precision", 0, "fail below this precision")
	minR := flag.Float64("min-recall", 0, "fail below this recall")
	flag.Parse()
	model := llm.New()
	if model == nil {
		log.Fatal("set ANTHROPIC_API_KEY: extraction needs a hosted model")
	}
	cases, err := eval.LoadCases(*dir)
	if err != nil {
		log.Fatal(err)
	}
	rep := eval.RunExtraction(cases, model)
	b, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(b))
	fmt.Fprintf(os.Stderr, "precision %.2f · recall %.2f · invented quotes %.0f%% · %d cases\n", rep.Precision, rep.Recall, rep.QuoteFailRate*100, len(rep.Cases))
	if rep.Precision < *minP || rep.Recall < *minR {
		os.Exit(1)
	}
}
