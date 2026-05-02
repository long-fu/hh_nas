package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	windowsDriveRe = regexp.MustCompile(`^[A-Za-z]:(.*)$`)
)

// NormalizeRelativePath converts a browser-provided relative filename/path into a safe, slash-separated form.
// It rejects absolute paths and path traversal.
func NormalizeRelativePath(p string) (string, error) {
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" {
		return "", errors.New("path is empty")
	}
	if strings.Contains(p, "\x00") {
		return "", errors.New("path contains invalid characters")
	}

	// Common browser artifact:
	// - C:\fakepath\root\sub\a.txt
	// - fakepath/root/sub/a.txt
	p = strings.TrimPrefix(p, "fakepath/")
	p = strings.TrimPrefix(p, "/")
	if m := windowsDriveRe.FindStringSubmatch(p); len(m) == 2 {
		// e.g. "C:/fakepath/root/a.txt" => "/fakepath/root/a.txt"
		p = m[1]
		p = strings.TrimPrefix(p, "/")
		p = strings.TrimPrefix(p, "fakepath/")
	}
	if strings.HasPrefix(p, "fakepath/") {
		p = strings.TrimPrefix(p, "fakepath/")
	}

	if strings.HasPrefix(p, "/") {
		return "", errors.New("absolute paths are not allowed")
	}
	if strings.Contains(p, "..") {
		// Note: we also reject path traversal explicitly at segment level below,
		// but keep this as a fast guard.
		parts := strings.Split(p, "/")
		for _, seg := range parts {
			if seg == ".." {
				return "", errors.New("path traversal ('..') is not allowed")
			}
		}
	}

	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, seg := range parts {
		if seg == "" {
			return "", errors.New("path contains empty segment")
		}
		switch seg {
		case ".", "..":
			return "", fmt.Errorf("invalid path segment: %s", seg)
		default:
			out = append(out, seg)
		}
	}

	return strings.Join(out, "/"), nil
}

// ParseRelativeFilePath parses a relative file path like "root/sub/a.txt".
// It returns rootName, dirSegments (["sub"]), fileName ("a.txt"), and the sanitized relative path.
func ParseRelativeFilePath(p string) (rootName string, dirSegments []string, fileName string, sanitizedRelativePath string, err error) {
	s, err := NormalizeRelativePath(p)
	if err != nil {
		return "", nil, "", "", err
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 {
		return "", nil, "", "", errors.New("file path must be at least 'root/filename'")
	}
	rootName = parts[0]
	fileName = parts[len(parts)-1]
	dirSegments = parts[1 : len(parts)-1]
	return rootName, dirSegments, fileName, s, nil
}

// ParseRelativeDirPath parses a relative directory path like "root/sub/empty".
// It returns rootName, dirSegments (["sub","empty"]).
func ParseRelativeDirPath(p string) (rootName string, dirSegments []string, sanitizedRelativePath string, err error) {
	s, err := NormalizeRelativePath(p)
	if err != nil {
		return "", nil, "", err
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 {
		return "", nil, "", errors.New("dir path must be at least 'root/dir'")
	}
	rootName = parts[0]
	dirSegments = parts[1:]
	return rootName, dirSegments, s, nil
}

func GenerateObjectName(ownerID uint64, sanitizedRelativePath string) string {
	// "存储也是文件夹": keep directory prefix as part of objectName
	return fmt.Sprintf("%d/%s", ownerID, sanitizedRelativePath)
}

// BuildFolderPathSet collects all required folder paths under the same root directory.
// Returned paths are relative to root (excluding the root itself), using "/" separators.
// Examples:
// - file: "root/a/b/c.txt" => {"a","a/b"}
// - dir:  "root/a/empty"  => {"a","a/empty"}
func BuildFolderPathSet(
	rootName string,
	directoryPaths []string,
	filePaths []string,
) (map[string]struct{}, error) {
	set := make(map[string]struct{})

	addPrefixes := func(segs []string) {
		for i := 1; i <= len(segs); i++ {
			set[strings.Join(segs[:i], "/")] = struct{}{}
		}
	}

	for _, dp := range directoryPaths {
		rn, segs, _, err := ParseRelativeDirPath(dp)
		if err != nil {
			return nil, err
		}
		if rn != rootName {
			return nil, fmt.Errorf("directory root mismatch: want=%q got=%q", rootName, rn)
		}
		addPrefixes(segs)
	}

	for _, fp := range filePaths {
		rn, segs, _, _, err := ParseRelativeFilePath(fp)
		if err != nil {
			return nil, err
		}
		if rn != rootName {
			return nil, fmt.Errorf("file root mismatch: want=%q got=%q", rootName, rn)
		}
		addPrefixes(segs)
	}

	return set, nil
}

