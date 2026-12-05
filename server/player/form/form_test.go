package form

import (
	"testing"

	"github.com/df-mc/dragonfly/server/world"
)

func TestValues(t *testing.T) {
	elements := []Element{NewLabel("label"), NewToggle("toggle", false), NewInput("input", "", ""), NewDropdown("dropdown", []string{"a", "b"}, 0)}
	for _, test := range []struct {
		name     string
		response string
		ok       bool
	}{
		{name: "every value", response: `[null,true,"text",1]`, ok: true},
		{name: "values after the last element", response: `[null,true,"text",1,false]`, ok: true},
		{name: "missing value", response: `[null,true,"text"]`},
		{name: "null toggle", response: `[null,null,"text",1]`},
		{name: "dropdown out of range", response: `[null,true,"text",2]`},
		{name: "not an array", response: `1`},
	} {
		t.Run(test.name, func(t *testing.T) {
			values, err := Values(elements, []byte(test.response))
			if (err == nil) != test.ok {
				t.Fatalf("Values(%s) error = %v, want ok %v", test.response, err, test.ok)
			}
			if !test.ok {
				return
			}
			if values[0] != elements[0] || !values[1].(Toggle).Value() || values[2].(Input).Value() != "text" || values[3].(Dropdown).Value() != 1 {
				t.Fatalf("Values(%s) = %+v", test.response, values)
			}
		})
	}
}

type testSubmittable struct {
	Label  Label
	Toggle Toggle
	Input  Input
	got    chan testSubmittable
}

func (s testSubmittable) Submit(Submitter, *world.Tx) { s.got <- s }

func TestCustom_SubmitJSONFillsFields(t *testing.T) {
	got := make(chan testSubmittable, 1)
	f := New(testSubmittable{Label: NewLabel("label"), Toggle: NewToggle("toggle", false), Input: NewInput("input", "", ""), got: got}, "title")
	if err := f.SubmitJSON([]byte(`[null,true,"text"]`), nil, nil); err != nil {
		t.Fatal(err)
	}
	s := <-got
	if s.Label.Text != "label" || !s.Toggle.Value() || s.Input.Value() != "text" {
		t.Fatalf("submitted %+v", s)
	}
}
