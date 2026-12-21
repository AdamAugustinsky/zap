//go:build !darwin

package ocr

func recognize(string) ([]Line, error) { return nil, ErrUnavailable }
