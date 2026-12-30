package main

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode"
)

type agentInfo struct {
	AgentPath     string `json:"agent_path"`
	AgentNickname string `json:"agent_nickname"`
	AgentRole     string `json:"agent_role"`
}

// Spawned threads may never get an entry in the title index. Codex stores
// their task name in the last component of the agent path.
func (p item) agentTitle() string {
	var source struct {
		Subagent struct {
			Spawn agentInfo `json:"thread_spawn"`
		} `json:"subagent"`
	}
	// Ordinary sessions can have a string source such as "vscode".
	if len(p.Source) > 0 && p.Source[0] == '{' {
		_ = json.Unmarshal(p.Source, &source)
	}
	spawn := source.Subagent.Spawn
	for _, s := range []string{p.AgentPath, spawn.AgentPath} {
		s = strings.Trim(cleanTitle(s), "/ ")
		if name := path.Base(s); s != "root" && name != "." && name != ".." {
			return name
		}
	}
	for _, s := range []string{p.AgentNickname, spawn.AgentNickname, p.AgentRole, spawn.AgentRole} {
		if name := cleanTitle(s); name != "" {
			return name
		}
	}
	return ""
}

// Codex keeps thread names in a separate, optional JSONL index next to the
// sessions directory. Reload it only when the file changes, including when
// Codex replaces it during compaction.
type titleIndex struct {
	info  fs.FileInfo
	names map[string]string
}

func (idx *titleIndex) refresh(path string) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		*idx = titleIndex{}
		return
	}
	if idx.info != nil && os.SameFile(info, idx.info) && info.Size() == idx.info.Size() && info.ModTime().Equal(idx.info.ModTime()) {
		return
	}
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	names := make(map[string]string)
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1024*1024)
	for lines.Scan() {
		var row struct {
			ID   string  `json:"id"`
			Name *string `json:"thread_name"`
		}
		if json.Unmarshal(lines.Bytes(), &row) != nil || row.ID == "" || row.Name == nil {
			continue
		}
		// Appended renames supersede earlier records for the same thread.
		names[row.ID] = cleanTitle(*row.Name)
	}
	if lines.Err() == nil {
		idx.info, idx.names = info, names
	}
}

func cleanTitle(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}
