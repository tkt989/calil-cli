package calil

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var ErrISBN = errors.New("specify a valid ISBN-10 or ISBN-13")

func NormalizeISBN(input string) (string, error) {
	s := strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, strings.ToUpper(input))
	switch len(s) {
	case 10:
		sum := 0
		for i := 0; i < len(s); i++ {
			if i == 9 && s[i] == 'X' {
				sum += 10
			} else if s[i] >= '0' && s[i] <= '9' {
				sum += (10-i)*int(s[i]-'0')
			} else {
				return "", ErrISBN
			}
		}
		if sum%11 == 0 {
			return s, nil
		}
	case 13:
		if !strings.HasPrefix(s, "978") && !strings.HasPrefix(s, "979") {
			return "", ErrISBN
		}
		sum := 0
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return "", ErrISBN
			}
			sum += int(s[i]-'0')*(1+2*(i%2))
		}
		if sum%10 == 0 {
			return s, nil
		}
	}
	return "", ErrISBN
}

func ISBN13(input string) (string, error) {
	s, err := NormalizeISBN(input)
	if err != nil || len(s) == 13 {
		return s, err
	}
	prefix := "978"+s[:9]
	sum := 0
	for i := 0; i < len(prefix); i++ {
		sum += int(prefix[i]-'0')*(1+2*(i%2))
	}
	return prefix+fmt.Sprint((10-sum%10)%10), nil
}
