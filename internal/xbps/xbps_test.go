package xbps

import (
	"strings"
	"testing"
)

const sample = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple Computer//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>conf_files</key>
	<array><dict><key>file</key><string>/etc/fonts/conf.d/10-x.conf</string></dict></array>
	<key>dirs</key>
	<array><dict><key>file</key><string>/usr/share/fonts/TTF</string></dict></array>
	<key>files</key>
	<array>
		<dict>
			<key>file</key>
			<string>/usr/share/fonts/TTF/A &amp; B.ttf</string>
			<key>sha256</key>
			<string>abc</string>
		</dict>
	</array>
	<key>links</key>
	<array><dict><key>file</key><string>/usr/share/fonts/TTF/link.ttf</string><key>target</key><string>A.ttf</string></dict></array>
</dict>
</plist>`

func TestParse(t *testing.T) {
	got, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := "/etc/fonts/conf.d/10-x.conf|/usr/share/fonts/TTF/A & B.ttf|/usr/share/fonts/TTF/link.ttf"
	if strings.Join(got, "|") != want {
		t.Fatalf("got %v", got)
	}
}
