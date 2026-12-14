package rules

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// TimeDateRule checks arguments to time.Date for likely mistakes.
type TimeDateRule struct{}

// Apply reports suspicious date and time components or a nil location.
func (r *TimeDateRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "time-date".
func (r *TimeDateRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintTimeDate{file, onFailure}

	return w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "time-date".
func (*TimeDateRule) Name() string {
	return "time-date"
}

type lintTimeDate struct {
	file      *lint.File
	onFailure func(lint.Failure)
}

type timeDateArgument string

const (
	timeDateArgYear       timeDateArgument = "year"
	timeDateArgMonth      timeDateArgument = "month"
	timeDateArgDay        timeDateArgument = "day"
	timeDateArgHour       timeDateArgument = "hour"
	timeDateArgMinute     timeDateArgument = "minute"
	timeDateArgSecond     timeDateArgument = "second"
	timeDateArgNanosecond timeDateArgument = "nanosecond"
	timeDateArgTimezone   timeDateArgument = "timezone"
)

const timeDateArity = 8

var timeDateArgumentNames = sync.OnceValue(func() [timeDateArity]timeDateArgument {
	return [timeDateArity]timeDateArgument{
		timeDateArgYear,
		timeDateArgMonth,
		timeDateArgDay,
		timeDateArgHour,
		timeDateArgMinute,
		timeDateArgSecond,
		timeDateArgNanosecond,
		timeDateArgTimezone,
	}

})

var timeDateArgumentBoundaries = sync.OnceValue(func() map[timeDateArgument][2]int64 {
	return map[timeDateArgument][2]int64{

		timeDateArgMonth:      {1, 12},
		timeDateArgDay:        {1, 31},
		timeDateArgHour:       {0, 23},
		timeDateArgMinute:     {0, 59},
		timeDateArgSecond:     {0, 60},
		timeDateArgNanosecond: {0, 1e9 - 1},
	}
})

type timeDateMonthYear struct {
	year, month int64
}

func (w *lintTimeDate) Visit(n ast.Node) ast.Visitor {
	ce, ok := n.(*ast.CallExpr)
	if !ok || len(ce.Args) != timeDateArity {
		return w
	}
	if !astutils.IsPkgDotName(ce.Fun, "time", "Date") {
		return w
	}

	tzArg := ce.Args[timeDateArity-1]
	if astutils.IsIdent(tzArg, "nil") {
		w.onFailure(lint.Failure{
			Category:   "time",
			Node:       tzArg,
			Confidence: 1,
			Failure:    "time.Date timezone argument cannot be nil, it would panic on runtime",
		})
	}

	var parsedDate timeDateMonthYear

	for pos, arg := range ce.Args[:timeDateArity-1] {
		fieldName := timeDateArgumentNames()[pos]

		bl, ok := w.checkArgSign(arg, fieldName)
		if !ok {

			continue
		}

		parsedValue, err := parseDecimalInteger(bl)
		if err == nil {
			if fieldName == timeDateArgYear {

				parsedDate.year = parsedValue

				continue
			}

			boundaries, ok := timeDateArgumentBoundaries()[fieldName]
			if !ok {

				continue
			}
			minValue, maxValue := boundaries[0], boundaries[1]

			switch fieldName {
			case timeDateArgMonth:
				parsedDate.month = parsedValue

				if parsedValue == 0 {

					w.onFailure(lint.Failure{
						Category:   "time",
						Node:       arg,
						Confidence: 1,
						Failure:    "time.Date month argument should not be zero",
					})
					continue
				}

			case timeDateArgDay:

				switch {
				case parsedValue == 0:

					w.onFailure(lint.Failure{
						Category:   "time",
						Node:       arg,
						Confidence: 1,
						Failure:    "time.Date day argument should not be zero",
					})
					continue

				case parsedDate.month >= 1 && parsedDate.month <= 12:
					month := time.Month(parsedDate.month)

					maxValue = w.daysInMonth(parsedDate.year, month)

					monthName := month.String()
					if month == time.February {

						monthName += " " + strconv.FormatInt(parsedDate.year, 10)
					}

					if parsedValue > maxValue {

						w.onFailure(lint.Failure{
							Category:   "time",
							Node:       arg,
							Confidence: 0.8,
							Failure: fmt.Sprintf(
								"time.Date day argument is %d, but %s has only %d days",
								parsedValue, monthName, maxValue,
							),
						})
						continue
					}

				case parsedDate.month > 12 && parsedDate.month <= 31 && parsedValue <= 12:

					realMonth, realDay := parsedValue, parsedDate.month

					if realDay <= w.daysInMonth(parsedDate.year, time.Month(realMonth)) {
						w.onFailure(lint.Failure{
							Category:   "time",
							Node:       arg,
							Confidence: 0.5,
							Failure: fmt.Sprintf(
								"time.Date month and day arguments appear to be swapped: %d-%02d-%02d vs %d-%02d-%02d",
								parsedDate.year, realMonth, realDay,
								parsedDate.year, parsedDate.month, parsedValue,
							),
						})
					}
				}
			}

			if parsedValue < minValue || parsedValue > maxValue {
				w.onFailure(lint.Failure{
					Category:   "time",
					Node:       arg,
					Confidence: 0.8,
					Failure: fmt.Sprintf(
						"time.Date %s argument should be between %d and %d: %s",
						fieldName, minValue, maxValue, astutils.GoFmt(arg),
					),
				})
			}

			continue
		}

		if errors.Is(err, errParsedInvalid) {

			continue
		}

		confidence := 0.8
		errMessage := err.Error()
		replacedValue := strconv.FormatInt(parsedValue, 10)
		instructions := fmt.Sprintf("use %s instead of %s", replacedValue, astutils.GoFmt(arg))
		switch {
		case errors.Is(err, errParsedOctalWithZero):

			confidence = 0.5

		case errors.Is(err, errParsedOctalWithPaddingZeroes):

			confidence = 1

			strippedValue := strings.TrimLeft(bl.Value, "0")
			if strippedValue == "" {

				strippedValue = "0"
			}

			if strippedValue != replacedValue {
				instructions = fmt.Sprintf(
					"choose between %s and %s (decimal value of %s octal value)",
					strippedValue, replacedValue, strippedValue,
				)
			}
		}

		w.onFailure(lint.Failure{
			Category:   "time",
			Node:       bl,
			Confidence: confidence,
			Failure: fmt.Sprintf(
				"use decimal digits for time.Date %s argument: %s found: %s",
				fieldName, errMessage, instructions),
		})
	}

	return w
}

func (w *lintTimeDate) checkArgSign(arg ast.Node, fieldName timeDateArgument) (*ast.BasicLit, bool) {
	if bl, ok := arg.(*ast.BasicLit); ok {

		return bl, true
	}

	node, ok := arg.(*ast.UnaryExpr)
	if !ok {

		return nil, false
	}

	bl, ok := node.X.(*ast.BasicLit)
	if !ok {

		return nil, false
	}

	if fieldName == timeDateArgYear && node.Op == token.SUB {

		return bl, true
	}

	switch node.Op {
	case token.SUB:

		w.onFailure(lint.Failure{
			Category:   "time",
			Node:       arg,
			Confidence: 0.5,
			Failure: fmt.Sprintf(
				"time.Date %s argument is negative: %s",
				fieldName, astutils.GoFmt(arg),
			),
		})
	case token.ADD:

		w.onFailure(lint.Failure{
			Category:   "time",
			Node:       arg,
			Confidence: 0.8,
			Failure: fmt.Sprintf(
				"time.Date %s argument contains a useless plus sign: %s",
				fieldName, astutils.GoFmt(arg),
			),
		})
	default:

	}

	return nil, false
}

func (*lintTimeDate) isLeapYear(year int64) bool {

	return time.Date(int(year), 2, 29, 0, 0, 0, 0, time.UTC).Format("01-02") == "02-29"
}

func (w *lintTimeDate) daysInMonth(year int64, month time.Month) int64 {
	switch month {
	case time.April, time.June, time.September, time.November:
		return 30
	case time.February:
		if w.isLeapYear(year) {
			return 29
		}
		return 28
	}

	return 31
}

var (
	errParsedOctal                  = errors.New("octal notation")
	errParsedOctalWithZero          = errors.New("octal notation with leading zero")
	errParsedOctalWithPaddingZeroes = errors.New("octal notation with padding zeroes")
	errParsedHexadecimal            = errors.New("hexadecimal notation")
	errParseBinary                  = errors.New("binary notation")
	errParsedFloat                  = errors.New("float literal")
	errParsedExponential            = errors.New("exponential notation")
	errParsedAlternative            = errors.New("alternative notation")
	errParsedInvalid                = errors.New("invalid notation")
)

func parseDecimalInteger(bl *ast.BasicLit) (int64, error) {
	currentValue := strings.ToLower(bl.Value)

	if currentValue == "0" {

		return 0, nil
	}

	switch bl.Kind {
	case token.FLOAT:

		parsedValue, err := strconv.ParseFloat(currentValue, 64)
		if err != nil {

			return 0, fmt.Errorf(
				"%w: %s: %w",
				errParsedInvalid,
				"failed to parse number as float",
				err,
			)
		}

		if strings.Contains(currentValue, "e") {
			return int64(parsedValue), errParsedExponential
		}

		return int64(parsedValue), errParsedFloat

	case token.INT:

	default:

		return 0, fmt.Errorf(
			"%w: %s",
			errParsedInvalid,
			"unexpected kind of literal",
		)
	}

	parsedValue, err := strconv.ParseInt(currentValue, 0, 64)
	if err != nil {

		return 0, fmt.Errorf(
			"%w: %s: %w",
			errParsedInvalid,
			"failed to parse number as integer",
			err,
		)
	}

	switch {
	case strings.HasPrefix(currentValue, "0b"):
		return parsedValue, errParseBinary
	case strings.HasPrefix(currentValue, "0x"):
		return parsedValue, errParsedHexadecimal
	case strings.HasPrefix(currentValue, "0"):

		switch currentValue {

		case "00", "01", "02", "03", "04", "05", "06", "07":
			return parsedValue, errParsedOctalWithZero
		}

		if strings.HasPrefix(currentValue, "00") {

			return parsedValue, errParsedOctalWithPaddingZeroes
		}

		return parsedValue, errParsedOctal
	}

	formattedValue := strconv.FormatInt(parsedValue, 10)
	if formattedValue != currentValue {

		return parsedValue, errParsedAlternative
	}

	return parsedValue, nil
}
