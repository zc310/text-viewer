package main

import (
	"flag"
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	// Name the app before the flag help asks for its texts: MyGo finds the
	// language saved in an earlier run under this name's user data directory.
	mygo.App.SetName("Text Viewer")
	// Work out the language before flag.Parse so -h and flag errors use the
	// saved language. MyGo reads it again under the paths Run sets up.
	_ = mygo.App.Locale()
	encodingFlag := flag.String("encoding", "", tr("encodingHelp"))
	flag.Usage = func() {
		_, _ = fmt.Fprintln(flag.CommandLine.Output(), tr("usage"))
		flag.PrintDefaults()
	}
	flag.Parse()
	var requested textEncoding
	if *encodingFlag != "" {
		var ok bool
		requested, ok = parseEncoding(*encodingFlag)
		if !ok {
			log.Fatal(tr("unsupportedEncoding", "encoding", *encodingFlag))
		}
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	var a *app
	var earlyFiles []string
	// A later launch hands its files to this instance, which MyGo passes to
	// OnOpenFile next; bring the window forward for it.
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if a == nil || a.win == nil {
			return
		}
		a.win.Restore()
		a.win.Show()
		mygo.App.Focus()
		a.openPaths(forwardedFiles(args, workingDir))
	})
	// MyGo can deliver launch-time file associations before WhenReady.
	mygo.App.OnOpenFile(func(path string) {
		if a == nil {
			earlyFiles = append(earlyFiles, path)
			return
		}
		a.openPath(path)
	})
	mygo.App.WhenReady(func() {
		a = newApp()
		a.openEncoding.Set(requested)
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "Text Viewer", Width: 1080, Height: 760,
			MinWidth: 720, MinHeight: 420, Content: ui.View(a.view),
			// Restore the last window position, size, and maximized state.
			StateKey: "main",
		})
		a.win.OnReadyToShow(func() {
			// SetIcon dispatches to the UI thread; wait for the first frame
			// so its PNG decoding does not delay the window appearing.
			go func() {
				if err := a.win.SetIcon(iconPNG); err != nil {
					log.Printf("window icon: %v", err)
				}
			}()
		})
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.allowClose {
				return
			}
			if a.busy.Peek() {
				e.PreventDefault()
				return
			}
			e.PreventDefault()
			a.confirmCloseAll(func() {
				a.allowClose = true
				a.win.Close()
			})
		})
		a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			a.openPaths(e.Paths)
		})
		a.openPaths(filePaths(flag.Args(), ""))
		a.openPaths(earlyFiles)
		earlyFiles = nil
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// forwardedFiles returns the files in the command line of another launch.
// MyGo's OnOpenFile only reports extensions registered with the file manager,
// so opening a file of another type in the running window would otherwise be
// dropped even though the first launch opens it from the command line.
func forwardedFiles(args []string, workingDir string) []string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return filePaths(args[i+1:], workingDir)
		case arg == "-encoding" || arg == "--encoding":
			i++
		case strings.HasPrefix(arg, "-encoding="), strings.HasPrefix(arg, "--encoding="):
		case strings.HasPrefix(arg, "-") && arg != "-":
			// Unknown flags belong to the launching process's parser.
		default:
			return filePaths(args[i:], workingDir)
		}
	}
	return nil
}

func filePaths(args []string, workingDir string) []string {
	var paths []string
	for _, arg := range args {
		if arg == "" {
			continue
		}
		path := arg
		if u, err := url.Parse(arg); err == nil && u.Scheme == "file" {
			path = filepath.FromSlash(u.Path)
			if runtime.GOOS == "windows" {
				path = strings.TrimPrefix(path, `\`)
			}
		}
		if !filepath.IsAbs(path) && workingDir != "" {
			path = filepath.Join(workingDir, path)
		}
		paths = append(paths, path)
	}
	return paths
}

func parseEncoding(name string) (textEncoding, bool) {
	key := strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToUpper(name))
	for _, enc := range encodings {
		candidate := strings.NewReplacer("-", "", " ", "").Replace(strings.ToUpper(string(enc)))
		if key == candidate {
			return enc, true
		}
	}
	return "", false
}
