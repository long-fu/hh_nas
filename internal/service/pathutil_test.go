package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeRelativePath_WindowsSlashesAndFakepath(t *testing.T) {
	in := `C:\fakepath\root\sub\a.txt`
	got, err := NormalizeRelativePath(in)
	require.NoError(t, err)
	require.Equal(t, "root/sub/a.txt", got)
}

func TestNormalizeRelativePath_RejectAbsolute(t *testing.T) {
	_, err := NormalizeRelativePath("/abs/root/a.txt")
	require.Error(t, err)
}

func TestNormalizeRelativePath_RejectTraversal(t *testing.T) {
	_, err := NormalizeRelativePath("root/../a.txt")
	require.Error(t, err)
}

func TestNormalizeRelativePath_RejectEmptySegment(t *testing.T) {
	_, err := NormalizeRelativePath("root//a.txt")
	require.Error(t, err)
}

func TestParseRelativeFilePath(t *testing.T) {
	root, dirs, name, sanitized, err := ParseRelativeFilePath(`root\sub\a.txt`)
	require.NoError(t, err)
	require.Equal(t, "root", root)
	require.Equal(t, []string{"sub"}, dirs)
	require.Equal(t, "a.txt", name)
	require.Equal(t, "root/sub/a.txt", sanitized)
}

func TestParseRelativeDirPath(t *testing.T) {
	root, dirs, sanitized, err := ParseRelativeDirPath(`root/sub/empty`)
	require.NoError(t, err)
	require.Equal(t, "root", root)
	require.Equal(t, []string{"sub", "empty"}, dirs)
	require.Equal(t, "root/sub/empty", sanitized)
}

func TestGenerateObjectName(t *testing.T) {
	got := GenerateObjectName(12, "root/sub/a.txt")
	require.Equal(t, "12/root/sub/a.txt", got)
}

func TestBuildFolderPathSet(t *testing.T) {
	set, err := BuildFolderPathSet(
		"root",
		[]string{"root/a/empty", "root/b"},
		[]string{"root/a/b/c.txt", "root/file_in_root.txt"},
	)
	require.NoError(t, err)

	// files: root/a/b/c.txt => a, a/b
	// dirs: root/a/empty => a, a/empty
	// dirs: root/b => b
	// file in root => no folders
	require.Contains(t, set, "a")
	require.Contains(t, set, "a/b")
	require.Contains(t, set, "a/empty")
	require.Contains(t, set, "b")
	require.NotContains(t, set, "")
}

