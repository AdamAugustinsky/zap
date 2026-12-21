package ocr

import (
	"errors"
	"testing"
)

func TestText(t *testing.T) {
	if got := Text([]Line{{Text: "NOTA"}, {Text: "Total 42"}}); got != "NOTA\nTotal 42" {
		t.Errorf("%q", got)
	}
}

func TestATestNeverAsksTheSystem(t *testing.T) {
	if _, err := Recognize("/nowhere.png"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err %v", err)
	}
}
