package provider

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const prcCheckAlphabet = "10X98765432"

// parsePRCNationalID validates a GB 11643-1999 18-digit national ID checksum and extracts birth date and adulthood status.
func parsePRCNationalID(raw string, now time.Time) (birthYearMonth string, adult bool, ok bool) {
	id := strings.ToUpper(strings.TrimSpace(raw))
	if len(id) != 18 {
		return "", false, false
	}

	weights := [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	sum := 0
	for i := 0; i < 17; i++ {
		if id[i] < '0' || id[i] > '9' {
			return "", false, false
		}
		sum += int(id[i]-'0') * weights[i]
	}
	expectedCheck := prcCheckAlphabet[sum%11]
	if id[17] != expectedCheck {
		return "", false, false
	}

	year, errY := strconv.Atoi(id[6:10])
	month, errM := strconv.Atoi(id[10:12])
	day, errD := strconv.Atoi(id[12:14])
	if errY != nil || errM != nil || errD != nil {
		return "", false, false
	}
	if year < 1900 || month < 1 || month > 12 || day < 1 || day > 31 {
		return "", false, false
	}
	birth := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if birth.Year() != year || int(birth.Month()) != month || birth.Day() != day {
		return "", false, false
	}

	nowUTC := now.UTC()
	today := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
	if birth.After(today) {
		return "", false, false
	}

	age := today.Year() - year
	if today.Month() < time.Month(month) || (today.Month() == time.Month(month) && today.Day() < day) {
		age--
	}
	return fmt.Sprintf("%04d-%02d", year, month), age >= 18, true
}

func validPassportNumber(raw string) bool {
	doc := strings.ToUpper(strings.TrimSpace(raw))
	if len(doc) < 6 || len(doc) > 15 {
		return false
	}
	hasDigit := false
	for i := 0; i < len(doc); i++ {
		c := doc[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
			continue
		}
		if c >= 'A' && c <= 'Z' {
			continue
		}
		return false
	}
	return hasDigit
}

func validBirthYearMonth(ym string) bool {
	if len(ym) != 7 || ym[4] != '-' {
		return false
	}
	year, errY := strconv.Atoi(ym[:4])
	month, errM := strconv.Atoi(ym[5:7])
	return errY == nil && errM == nil && year >= 1900 && year <= 2200 && month >= 1 && month <= 12
}
