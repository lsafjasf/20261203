package diag

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type RawFrame struct {
	Function string
	File     string
	Line     int
	Column   int
}

type Aligner struct {
	root string
}

func NewAligner(root string) (*Aligner, error) {
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve source root: %w", err)
	}
	return &Aligner{root: absolute}, nil
}

func (a *Aligner) Root() string {
	return a.root
}

var goFramePattern = regexp.MustCompile(`^\s*(.*\.go):(\d+)(?::(\d+))?\s*(?:\+0x[0-9a-fA-F]+)?\s*$`)

func ParseStackTrace(stack string) []RawFrame {
	stack = strings.ReplaceAll(stack, "\r\n", "\n")
	stack = strings.ReplaceAll(stack, "\r", "\n")
	frames := make([]RawFrame, 0, 16)
	pendingFunction := ""
	for _, line := range strings.Split(stack, "\n") {
		match := goFramePattern.FindStringSubmatch(line)
		if match != nil {
			lineNumber, _ := strconv.Atoi(match[2])
			column, _ := strconv.Atoi(match[3])
			if lineNumber > 0 {
				frames = append(frames, RawFrame{
					Function: pendingFunction,
					File:     strings.TrimSpace(match[1]),
					Line:     lineNumber,
					Column:   column,
				})
			}
			pendingFunction = ""
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isStackHeader(trimmed) {
			continue
		}
		if !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, "    ") {
			pendingFunction = strings.TrimSuffix(trimmed, "()")
		}
	}
	return frames
}

func isStackHeader(line string) bool {
	lower := strings.ToLower(line)
	for _, prefix := range []string{
		"panic:", "fatal error:", "goroutine ", "created by ", "exit status ",
		"[signal ", "runtime error:",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func (a *Aligner) Align(frames []RawFrame) ([]AlignedFrame, Alignment) {
	now := time.Now().UTC()
	alignment := Alignment{
		Engine:     AlignmentEngine,
		SourceRoot: a.root,
		AlignedAt:  now,
	}
	maxFrames := len(frames)
	if maxFrames > 16 {
		maxFrames = 16
	}
	aligned := make([]AlignedFrame, 0, maxFrames)
	for index := 0; index < maxFrames; index++ {
		frame := frames[index]
		result := AlignedFrame{
			Function: frame.Function,
			File:     frame.File,
			Line:     frame.Line,
			Column:   frame.Column,
		}
		path, relative, err := a.resolve(frame.File)
		if err != nil {
			result.AlignmentError = err.Error()
			aligned = append(aligned, result)
			continue
		}
		result.RelativeFile = relative
		snippet, err := readSnippet(path, frame.Line, 3)
		if err != nil {
			result.AlignmentError = err.Error()
		} else {
			result.Snippet = snippet
		}
		aligned = append(aligned, result)
	}
	return aligned, alignment
}

func (a *Aligner) resolve(file string) (string, string, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		return "", "", fmt.Errorf("空文件路径")
	}
	path := file
	if !filepath.IsAbs(path) {
		relative := filepath.Clean(filepath.FromSlash(path))
		if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", "", fmt.Errorf("源文件路径越界: %s", file)
		}
		path = filepath.Join(a.root, relative)
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return "", "", fmt.Errorf("源文件不可用: %s", file)
	}
	if info.IsDir() {
		return "", "", fmt.Errorf("路径不是文件: %s", file)
	}
	relative := ""
	if rel, relErr := filepath.Rel(a.root, path); relErr == nil &&
		rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		relative = filepath.ToSlash(rel)
	}
	return path, relative, nil
}

func readSnippet(path string, focusLine, context int) (*Snippet, error) {
	if focusLine <= 0 {
		return nil, fmt.Errorf("无效行号 %d", focusLine)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	start := focusLine - context
	if start < 1 {
		start = 1
	}
	end := focusLine + context
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	lines := make([]SnippetLine, 0, end-start+1)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		if lineNumber < start {
			continue
		}
		if lineNumber > end {
			break
		}
		lines = append(lines, SnippetLine{
			Number: lineNumber,
			Text:   scanner.Text(),
			Focus:  lineNumber == focusLine,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if focusLine > lineNumber {
		return nil, fmt.Errorf("行号 %d 超出 %s 的 %d 行", focusLine, filepath.Base(path), lineNumber)
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("行号 %d 处没有可读取内容", focusLine)
	}
	actualEnd := lines[len(lines)-1].Number
	return &Snippet{
		Path:      path,
		StartLine: start,
		EndLine:   actualEnd,
		FocusLine: focusLine,
		Lines:     lines,
	}, nil
}
