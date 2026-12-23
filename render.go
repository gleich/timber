package timber

import (
	"io"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

func detectProfile(writer io.Writer) colorprofile.Profile {
	return colorprofile.Detect(writer, os.Environ())
}

// lipgloss always renders in full color, so downsample to what the output supports
func render(style lipgloss.Style, profile colorprofile.Profile, text string) string {
	var out strings.Builder
	writer := colorprofile.Writer{Forward: &out, Profile: profile}
	_, _ = writer.WriteString(style.Render(text))
	return out.String()
}
