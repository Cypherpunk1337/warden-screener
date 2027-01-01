package mergepatch

import (
	"encoding/json"
	"testing"
)

func mustDecode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("decode %s: %v", s, err)
	}
	return v
}

func TestApplyRFC7396Examples(t *testing.T) {
	cases := []struct {
		target, patch, want string
	}{
		{`{"a":"b"}`, `{"a":"c"}`, `{"a":"c"}`},
		{`{"a":"b"}`, `{"b":"c"}`, `{"a":"b","b":"c"}`},
		{`{"a":"b"}`, `{"a":null}`, `{}`},
		{`{"a":"b","b":"c"}`, `{"a":null}`, `{"b":"c"}`},
		{`{"a":["b"]}`, `{"a":"c"}`, `{"a":"c"}`},
		{`{"a":"c"}`, `{"a":["b"]}`, `{"a":["b"]}`},
		{`{"a":{"b":"c"}}`, `{"a":{"b":"d","c":null}}`, `{"a":{"b":"d"}}`},
		{`{"a":[{"b":"c"}]}`, `{"a":[1]}`, `{"a":[1]}`},
		{`["a","b"]`, `["c","d"]`, `["c","d"]`},
		{`{"a":"b"}`, `["c"]`, `["c"]`},
		{`{"a":"foo"}`, `null`, `null`},
		{`{"a":"foo"}`, `"bar"`, `"bar"`},
		{`{"e":null}`, `{"a":1}`, `{"e":null,"a":1}`},
		{`[1,2]`, `{"a":"b","c":null}`, `{"a":"b"}`},
		{`{}`, `{"a":{"bb":{"ccc":null}}}`, `{"a":{"bb":{}}}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(Apply(mustDecode(t, c.target), mustDecode(t, c.patch)))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		gotNorm, _ := json.Marshal(mustDecode(t, string(got)))
		wantNorm, _ := json.Marshal(mustDecode(t, c.want))
		if string(gotNorm) != string(wantNorm) {
			t.Errorf("Apply(%s, %s) = %s, want %s", c.target, c.patch, gotNorm, wantNorm)
		}
	}
}

func TestDecodeObjectRejectsNonObjects(t *testing.T) {
	for _, raw := range []string{`[]`, `"x"`, `1`, `null`, `{} {}`, `{`} {
		if _, err := DecodeObject([]byte(raw)); err == nil {
			t.Errorf("DecodeObject(%s) expected error", raw)
		}
	}
	obj, err := DecodeObject([]byte(`{"n":12345678901234567890}`))
	if err != nil {
		t.Fatalf("DecodeObject: %v", err)
	}
	out, _ := json.Marshal(obj)
	if string(out) != `{"n":12345678901234567890}` {
		t.Errorf("number precision lost: %s", out)
	}
}

func TestCloneIsDeep(t *testing.T) {
	src := map[string]any{"a": map[string]any{"b": []any{map[string]any{"c": 1}}}}
	cp := Clone(src).(map[string]any)
	cp["a"].(map[string]any)["b"].([]any)[0].(map[string]any)["c"] = 2
	if src["a"].(map[string]any)["b"].([]any)[0].(map[string]any)["c"] != 1 {
		t.Fatal("clone shares nested state")
	}
}
