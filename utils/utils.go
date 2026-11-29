package utils

import (
	"slices"
)

const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

func ToBase62(id uint64) string {
	if id == 0 {
		return string(alphabet[0])
	}

	var digits []byte

	for i := id; i > 0; i /= 62 {
		digits = append(digits, alphabet[i%62])
	}

	slices.Reverse(digits)
	return string(digits)
}
