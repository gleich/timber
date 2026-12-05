package timber

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

func formatLog(level Level, v ...any) *strings.Builder {
	var out strings.Builder
	if globalLogger.displayTime {
		out.WriteString(time.Now().In(globalLogger.timezone).Format(globalLogger.timeFormat))
		out.WriteRune(' ')
	}
	out.WriteString(level.renderedMsg)
	out.WriteRune(' ')

	for i, item := range v {
		if i > 0 {
			out.WriteRune(' ')
		}
		fmt.Fprint(&out, item)
	}
	return &out
}

func logNormal(level Level, v ...any) {
	globalLogger.normalOutput.logger.Print(formatLog(level, v...).String())
}

func logFormatted(level Level, format string, v ...any) {
	logNormal(level, fmt.Sprintf(format, v...))
}

func logDurationNormal(level Level, start time.Time, v ...any) {
	logNormal(
		level,
		append(slices.Clip(v), globalLogger.durationFormatter(time.Since(start)))...,
	)
}

func logError(err error, level Level, outputStack bool, skip int, v ...any) {
	var errorText string
	if err != nil {
		errorText = err.Error()
	}
	var out *strings.Builder
	if len(v) == 0 {
		out = formatLog(level, errorText)
	} else {
		out = formatLog(level, v...)
		if err != nil {
			out.WriteRune('\n')
			out.WriteString(err.Error())
		}
	}

	if outputStack {
		out.WriteRune('\n')
		stackTrace(out, 4+skip)
	}
	globalLogger.errOutput.logger.Print(out.String())
}

func logDurationError(err error, level Level, outputStack bool, start time.Time, v ...any) {
	logError(
		err,
		level,
		outputStack,
		1,
		append(slices.Clip(v), globalLogger.durationFormatter(time.Since(start)))...,
	)
}

func logErrorFormatted(err error, level Level, outputStack bool, format string, v ...any) {
	logError(err, level, outputStack, 1, fmt.Sprintf(format, v...))
}
