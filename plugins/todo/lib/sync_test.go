package lib

import (
	"testing"
)

func TestApplySpliceEditsScalarsAndClamps(t *testing.T) {
	cases := []struct {
		title  string
		index  uint32
		delete uint32
		insert string
		want   string
	}{
		{"hi", 1, 0, "X", "hXi"},
		{"hi", 1, 1, "", "h"},
		{"hi", 2, 1, "", "hi"},
		{"cat", 0, 0, "a ", "a cat"},
		{"hi", 50, 0, "!", "hi!"},
		{"hi", 1, 10, "", "h"},
		{"a👍b", 1, 1, "X", "aXb"},
	}
	for _, tc := range cases {
		got := ApplySplice(tc.title, tc.index, tc.delete, tc.insert)
		if got != tc.want {
			t.Errorf("ApplySplice(%q, %d, %d, %q) = %q, want %q", tc.title, tc.index, tc.delete, tc.insert, got, tc.want)
		}
	}
}

func TestParseIncomingSyncAndOp(t *testing.T) {
	syncMsg, err := ParseIncoming(`{"type":"sync","ops":[{"type":"create","op_id":"1","client_id":"c1","title":"a"}]}`)
	if err != nil || !syncMsg.Sync || len(syncMsg.Ops) != 1 || syncMsg.Ops[0].ClientID != "c1" {
		t.Fatalf("sync parse = %+v, %v", syncMsg, err)
	}
	op, err := ParseIncoming(`{"type":"move","op_id":"2","client_id":"c1","index":0}`)
	if err != nil || op.Sync || len(op.Ops) != 1 || op.Ops[0].Index != 0 {
		t.Fatalf("op parse = %+v, %v", op, err)
	}
	if _, err := ParseIncoming(`not-json`); err == nil {
		t.Fatal("expected invalid json error")
	}
}
