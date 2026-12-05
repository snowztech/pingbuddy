package api

import (
	"fmt"
	"testing"
)

func TestLogLinesKeepsTheLatest(t *testing.T) {
	l := &logLines{}
	for i := range keepLines + 10 {
		fmt.Fprintf(l, "line %d\n", i)
	}
	got := l.all()
	if len(got) != keepLines || got[0] != "line 10" || got[len(got)-1] != fmt.Sprintf("line %d", keepLines+9) {
		t.Fatalf("kept %d lines, first %q, last %q", len(got), got[0], got[len(got)-1])
	}
}
