package main

import (
	"reflect"
	"testing"
)

func TestLineWriter(t *testing.T) {
	var got []string
	w := &lineWriter{src: "hugo", add: func(src, text string) { got = append(got, src+": "+text) }}
	w.Write([]byte("one\r\ntw"))
	w.Write([]byte("o\n\nthree"))
	want := []string{"hugo: one", "hugo: two"} // "three" waits for its newline; empty lines are skipped
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
