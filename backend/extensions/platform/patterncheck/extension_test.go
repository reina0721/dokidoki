package patterncheck

import "testing"

func TestSyntaxAndRepetitionRemainIndependent(t *testing.T) {
	c, err := Bind(nil)
	if err != nil {
		t.Fatal(err)
	}
	if valid, safe := c.Classify("(a+)+"); !valid || safe {
		t.Fatal("syntax versus nested repetition")
	}
}
