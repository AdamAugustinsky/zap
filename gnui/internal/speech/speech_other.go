//go:build !darwin

package speech

func transcribeFile(string, float64, string) (string, error) { return "", ErrUnavailable }
