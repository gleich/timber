package timber

import (
	"fmt"
	"runtime"
	"strings"
)

const maxStackDepth = 100

type frame struct {
	function string
	path     string
}

func framesFromCall(skip int) []frame {
	pcs := make([]uintptr, maxStackDepth)
	n := runtime.Callers(skip, pcs)
	callers := runtime.CallersFrames(pcs[:n])

	frames := make([]frame, 0, n)
	for {
		f, more := callers.Next()
		if !strings.HasPrefix(f.Function, "runtime.") {
			// a frame's path is where it was called from, which is the location in the next frame
			if len(frames) > 0 {
				frames[len(frames)-1].path = fmt.Sprintf("%s:%d", f.File, f.Line)
			}
			frames = append(frames, frame{function: f.Function + "()"})
		}
		if !more {
			return frames
		}
	}
}

func stackTrace(builder *strings.Builder, skip int) {
	frames := framesFromCall(skip)
	pathStyle := globalLogger.stackPathStyle.Renderer(globalLogger.errOutput.renderer)
	for i, f := range frames {
		trace := fmt.Sprintf("%d. %s", i+1, f.function)
		if f.path != "" {
			trace = fmt.Sprintf("%s %s", trace, pathStyle.Render(
				fmt.Sprintf("[%s]", f.path),
			))
		}
		fmt.Fprintln(builder, trace)
	}
}
