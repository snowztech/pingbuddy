package api

import "testing"

func TestIconHref(t *testing.T) {
	for page, want := range map[string]string{
		`<link rel="stylesheet" href="a.css"><link rel="icon" href="icon.png">`:    "icon.png",
		`<LINK HREF='/f.svg' REL='shortcut icon'>`:                                 "/f.svg",
		`<link rel="apple-touch-icon" href="t.png"><link rel="icon" href="i.png">`: "i.png",
		`<link rel="fluid-icon" href="big.png"><link rel="icon" href="i.png">`:     "i.png",
		`<link rel="apple-touch-icon" href="t.png">`:                               "t.png",
		`<html><head><title>x</title></head></html>`:                               "",
	} {
		if got := iconHref(page); got != want {
			t.Errorf("iconHref(%q) = %q, want %q", page, got, want)
		}
	}
}
