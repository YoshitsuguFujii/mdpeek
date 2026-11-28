package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

const appleScript = `on run argv
  set previewURL to item 1 of argv
  if application "/Applications/Google Chrome.app" is not running then
    return "OPEN"
  end if
  tell application "/Applications/Google Chrome.app"
    if (count of windows) is 0 then return "OPEN"
    make new tab at end of tabs of front window with properties {URL:previewURL}
  end tell
end run
`

func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("mdpeek", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	title := flags.String("title", "", "HTML page title")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		return fmt.Errorf("usage: mdpeek [--title TITLE] <file.md>")
	}
	titleSpecified := false
	flags.Visit(func(option *flag.Flag) {
		if option.Name == "title" {
			titleSpecified = true
		}
	})
	path, err := filepath.Abs(flags.Arg(0))
	if err != nil {
		return err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".md" && ext != ".markdown" {
		return fmt.Errorf("Markdown file required (.md or .markdown)")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a file: %s", path)
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !utf8.Valid(source) {
		return fmt.Errorf("invalid UTF-8: %s", path)
	}

	outputDir := os.Getenv("MDPEEK_OUTPUT_DIR")
	if outputDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		outputDir = filepath.Join(home, ".cache", "mdpeek")
	}
	outputDir, err = filepath.Abs(outputDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outputDir, 0700); err != nil {
		return err
	}
	outputDir, err = filepath.EvalSymlinks(outputDir)
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(outputDir, "preview.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	pageTitle := filepath.Base(path)
	if titleSpecified {
		pageTitle = *title
	}
	page, err := render(path, source, pageTitle)
	if err != nil {
		return err
	}
	output, err := publish(outputDir, page)
	if err != nil {
		return err
	}
	if err := openBrowser(fileURL(output)); err != nil {
		return fmt.Errorf("preview saved at %s; %w", output, err)
	}
	_, err = fmt.Fprintln(stdout, output)
	return err
}

func fileURL(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func publish(dir string, content []byte) (string, error) {
	temp, err := os.CreateTemp(dir, "preview-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(content); err != nil {
		temp.Close()
		return "", err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return "", err
	}
	if err := temp.Close(); err != nil {
		return "", err
	}
	output := strings.TrimSuffix(temp.Name(), ".tmp") + ".html"
	if err := os.Link(temp.Name(), output); err != nil {
		return "", err
	}
	return output, nil
}

func openBrowser(previewURL string) error {
	script := exec.Command("osascript", "-", previewURL)
	script.Stdin = strings.NewReader(appleScript)
	var stderr bytes.Buffer
	script.Stderr = &stderr
	result, err := script.Output()
	if err != nil {
		return fmt.Errorf("Chrome: %s: %w", strings.TrimSpace(stderr.String()), err)
	}
	if strings.TrimSpace(string(result)) != "OPEN" {
		return nil
	}
	opener := exec.Command("open", "-g", "-a", "/Applications/Google Chrome.app", previewURL)
	result, err = opener.CombinedOutput()
	if err != nil {
		return fmt.Errorf("Chrome: %s: %w", strings.TrimSpace(string(result)), err)
	}
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mdpeek:", err)
		os.Exit(1)
	}
}
