package notes

import (
	"reflect"
	"testing"
)

func TestBacklinks(t *testing.T) {
	s := newTestStore(t)
	mk := func(title, path, body string) Document {
		t.Helper()
		doc, err := s.Create(CreateInput{Title: title, Path: path, Body: body})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	mk("Recipes", "", "# Recipes\n")
	a := mk("Shopping", "Lists", "- [ ] flour for [[recipes|the bread]]\n- see [[Recipes#Bread]] again\n")
	b := mk("Notes", "", "Plan: [[Recipes]] and [[Garden]]\n")
	mk("Code", "", "```\n[[Recipes]] in code\n```\n")
	mk("Other", "", "[[Recipes book]]\n")

	got, err := s.Backlinks("recipes")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Backlink{}
	for _, l := range got {
		byID[l.NoteID] = l
	}
	want := map[string]Backlink{
		a.Meta.ID: {NoteID: a.Meta.ID, Title: "Shopping", Path: "Lists", Context: "flour for the bread"},
		b.Meta.ID: {NoteID: b.Meta.ID, Title: "Notes", Path: "", Context: "Plan: Recipes and Garden"},
	}
	if !reflect.DeepEqual(byID, want) {
		t.Errorf("backlinks:\n got %+v\nwant %+v", byID, want)
	}
	if got, _ := s.Backlinks("Garden"); len(got) != 1 || got[0].NoteID != b.Meta.ID {
		t.Errorf("Garden: %+v", got)
	}
}
