package executor

import "testing"

func TestExpectedStatus(t *testing.T) {
	for _, c := range []struct {
		spec     string
		valid    bool
		yes, not []int
	}{
		{"", true, []int{200, 299}, []int{199, 300}},
		{"200,202", true, []int{200, 202}, []int{201}},
		{"200-299", true, []int{200, 299}, []int{199, 300, 404}},
		{" 200 - 204 , 404,", true, []int{200, 204, 404}, []int{205, 403}},
		{"404-404", true, []int{404}, []int{200}},
		{"2xx", false, []int{200}, []int{404}}, // falls back to the default
		{"300-200", false, []int{200}, []int{300}},
		{"200-", false, []int{250}, nil},
		{"99,600", false, []int{200}, []int{99, 600}},
		{"abc,404", false, []int{404}, []int{200}},
	} {
		if _, err := ParseExpectedStatus(c.spec); (err == nil) != c.valid {
			t.Errorf("%q: error %v", c.spec, err)
		}
		for _, code := range c.yes {
			if !isExpectedStatus(code, c.spec) {
				t.Errorf("%q rejects %d", c.spec, code)
			}
		}
		for _, code := range c.not {
			if isExpectedStatus(code, c.spec) {
				t.Errorf("%q accepts %d", c.spec, code)
			}
		}
	}
}
