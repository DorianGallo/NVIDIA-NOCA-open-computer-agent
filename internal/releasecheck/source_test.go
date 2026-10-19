// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package releasecheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureSource(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		".gitignore": "dist/\n*.env\n", "cmd/version.go": "original source\n",
		"third_party/licenses/LICENSE":      "third-party notice\n",
		"agent_skills/nemocua-cli/SKILL.md": "skill\n",
	}
	for _, name := range legalFiles {
		files[name] = "notice\n"
	}
	for name, content := range files {
		writeSource(t, root, name, content)
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "."}} {
		if output, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s: %v", args, output, err)
		}
	}
	return root
}

func writeSource(t *testing.T, root, name, content string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func fingerprintSource(t *testing.T, root string) string {
	t.Helper()
	fingerprint, _, err := SourceFingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint
}

func TestSourceFingerprintIncludesLocalSourceChanges(t *testing.T) {
	root := fixtureSource(t)
	original := fingerprintSource(t, root)
	writeSource(t, root, "local.env", "ignored local file\n")
	if fingerprintSource(t, root) != original {
		t.Fatal("ignored local file changed the source fingerprint")
	}
	writeSource(t, root, "cmd/version.go", "changed source\n")
	if fingerprintSource(t, root) == original {
		t.Fatal("source edit did not change the fingerprint")
	}
	writeSource(t, root, "cmd/version.go", "original source\n")
	writeSource(t, root, "cmd/new.go", "new local source\n")
	if fingerprintSource(t, root) == original {
		t.Fatal("untracked source did not change the fingerprint")
	}
}

func TestPayloadTreesExcludeIgnoredAndUntrackedFiles(t *testing.T) {
	root := fixtureSource(t)
	for _, tree := range []string{"third_party", "agent_skills/nemocua-cli"} {
		writeSource(t, root, tree+"/local.env", "REVIEW_ONLY_NOT_A_CREDENTIAL=true\n")
		writeSource(t, root, tree+"/local.txt", "untracked local file\n")
	}
	for name, payload := range map[string]func(string) (map[string]string, error){"cli": cliPayload, "skill": skillPayload} {
		t.Run(name, func(t *testing.T) {
			files, err := payload(root)
			if err != nil {
				t.Fatal(err)
			}
			want := "third_party/licenses/LICENSE"
			if name == "skill" {
				want = "SKILL.md"
			}
			checkPayloadFiles(t, files, want)
		})
	}
}

func checkPayloadFiles(t *testing.T, files map[string]string, want string) {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "payload.tar.gz")
	if err := writeArchive(archive, files, "2026-10-15T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	members, err := scanArchive(archive, "")
	if err != nil {
		t.Fatal(err)
	}
	for name := range members {
		if strings.Contains(name, "local.") {
			t.Fatalf("packaged a local file: %s", name)
		}
	}
	if _, ok := members[want]; !ok {
		t.Fatalf("omitted tracked file %s", want)
	}
}

func TestPayloadRejectsTrackedSymlinks(t *testing.T) {
	for _, name := range []string{"agent_skills/nemocua-cli/SKILL.md", "agent_skills/nemocua-cli", "third_party/licenses"} {
		t.Run(name, func(t *testing.T) {
			checkPayloadSymlink(t, name)
		})
	}
}

func checkPayloadSymlink(t *testing.T, name string) {
	t.Helper()
	root := fixtureSource(t)
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.Rename(filename, filename+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filename+".original", filename); err != nil {
		t.Fatal(err)
	}
	payload := skillPayload
	if strings.HasPrefix(name, "third_party/") {
		payload = cliPayload
	}
	if _, err := payload(root); err == nil {
		t.Fatal("accepted symlink in the tracked payload")
	}
}
