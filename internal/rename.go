package internal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

type DirRenamePlan struct {
	Dir         string            `json:"dir"`
	FileActions map[string]string `json:"file_actions,omitempty"`
	DirAction   [2]string         `json:"dir_action,omitempty"`
	ImageAction [2]string         `json:"image_action,omitempty"`
	RootDir     string            `json:"root_dir"`
}

type DirRenamePlans struct {
	Plans     []*DirRenamePlan `json:"plans"`
	CreatedAt time.Time        `json:"created_at"`
}

var (
	styleDirHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("69")). // bright blue
			PaddingLeft(1)

	styleSymbol = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")). // amber
			Bold(true)

	styleFilename = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252")) // near-white

	styleArrow = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")) // dim gray

	styleDest = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")). // amber, matches symbol
			Faint(true)

	styleDivider = lipgloss.NewStyle().
			Foreground(lipgloss.Color("238"))

	styleSummaryCount = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("214"))

	styleSummaryLabel = lipgloss.NewStyle().
				Foreground(lipgloss.Color("245"))

	styleTimestamp = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")).
			Faint(true)

	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("255"))
)

func (p *DirRenamePlan) hasActions() bool {
	return len(p.FileActions) > 0 || p.DirAction[0] != "" || p.ImageAction[0] != ""
}

func (p *DirRenamePlan) String() string {
	var sb strings.Builder

	niceDir := strings.TrimPrefix(strings.TrimPrefix(p.Dir, p.RootDir), "/")
	sb.WriteString(styleDirHeader.Render("  "+niceDir) + "\n")
	if p.DirAction[0] != "" {
		line := fmt.Sprintf("    %s  %-40s %s  %s",
			styleSymbol.Render("~"),
			styleFilename.Render(p.DirAction[0]),
			styleArrow.Render("→"),
			styleDest.Render(p.DirAction[1]),
		)
		sb.WriteString(line + "\n")
	}

	if p.ImageAction[0] != "" {
		line := fmt.Sprintf("    %s  %-40s %s  %s",
			styleSymbol.Render("~"),
			styleFilename.Render(p.ImageAction[0]),
			styleArrow.Render("→"),
			styleDest.Render(p.ImageAction[1]),
		)
		sb.WriteString(line + "\n")
	}

	files := make([]string, 0, len(p.FileActions))
	for f := range p.FileActions {
		files = append(files, f)
	}
	sort.Strings(files)

	for _, f := range files {
		line := fmt.Sprintf("    %s  %-40s %s  %s",
			styleSymbol.Render("~"),
			styleFilename.Render(f),
			styleArrow.Render("→"),
			styleDest.Render(p.FileActions[f]),
		)
		sb.WriteString(line + "\n")
	}

	return sb.String()
}

func (dp *DirRenamePlans) String() string {
	var sb strings.Builder

	divider := styleDivider.Render(strings.Repeat("─", 60))

	sb.WriteString(styleTitle.Render("Execution Plan") + "\n")
	sb.WriteString(divider + "\n\n")

	totalFileActions := 0
	totalDirActions := 0
	for _, plan := range dp.Plans {
		if !plan.hasActions() {
			continue
		}
		totalFileActions += len(plan.FileActions)
		if plan.DirAction[0] != "" {
			totalDirActions++
		}
		sb.WriteString(plan.String())
		sb.WriteString("\n")
	}

	sb.WriteString(divider + "\n")
	sb.WriteString(fmt.Sprintf("%s %s\n",
		styleSummaryCount.Render(fmt.Sprintf("%d", totalFileActions)),
		styleSummaryLabel.Render("files to move"),
	))
	sb.WriteString(fmt.Sprintf("%s %s\n",
		styleSummaryCount.Render(fmt.Sprintf("%d", totalDirActions)),
		styleSummaryLabel.Render("dirs to move"),
	))
	sb.WriteString(styleTimestamp.Render(dp.CreatedAt.Format(time.RFC3339)) + "\n")

	return sb.String()
}

// NewPlan creates a new Action instance
func NewPlan(root, directory string) *DirRenamePlan {
	return &DirRenamePlan{
		RootDir:     root,
		Dir:         directory,
		FileActions: make(map[string]string),
	}
}

// AddFileAction adds an action to rename a file
func (a *DirRenamePlan) AddFileAction(oldFilepath, newFilepath string) {
	a.FileActions[oldFilepath] = newFilepath
}

// SetDirAction adds an action to rename a directory
func (a *DirRenamePlan) SetDirAction(oldFilepath, newFilepath string) {
	a.DirAction = [2]string{oldFilepath, newFilepath}
}

// SetImageAction adds an action to rename an image file
func (a *DirRenamePlan) SetImageAction(oldFilepath, newFilepath string) {
	a.ImageAction = [2]string{oldFilepath, newFilepath}
}

func (a *DirRenamePlan) Applicable() bool {
	return len(a.FileActions) > 0 || a.HasDirAction() || a.HasImageAction()
}

// Apply actually performs the operations
func (a *DirRenamePlan) Apply() error {
	var data [][]string

	// Rename files
	for oldPath, newPath := range a.FileActions {
		oldPath = filepath.Join(a.RootDir, a.Dir, oldPath)
		newPath = filepath.Join(a.RootDir, a.Dir, newPath)

		data = append(data, []string{oldPath, newPath})
	}

	// Rename image
	if a.HasImageAction() {
		oldPath := filepath.Join(a.RootDir, a.Dir, a.ImageAction[0])
		newPath := filepath.Join(a.RootDir, a.Dir, a.ImageAction[1])
		data = append(data, []string{oldPath, newPath})
	}

	// Rename directory
	if a.HasDirAction() {
		dirSource := filepath.Join(a.RootDir, a.DirAction[0])
		if filepath.Clean(dirSource) == filepath.Clean(a.RootDir) {
			return fmt.Errorf("refusing to move root directory %s", a.RootDir)
		}
		dirTarget := filepath.Join(a.RootDir, a.DirAction[1])

		if err := os.MkdirAll(filepath.Dir(dirTarget), 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dirTarget, err)
		}

		data = append(data, []string{dirSource, dirTarget})
	}

	for _, tuples := range data {
		if err := safeRename(tuples[0], tuples[1]); err != nil {
			return err
		}
		fmt.Printf("%s -> %s\n", tuples[0], tuples[1])
	}

	return nil
}

// safeRename renames src to dst but refuses to overwrite an existing, different file or directory.
// Renaming to a path that only differs in case (on case-insensitive filesystems) is allowed.
func safeRename(src, dst string) error {
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return err
	}

	if dstInfo, err := os.Lstat(dst); err == nil {
		if !os.SameFile(srcInfo, dstInfo) {
			return fmt.Errorf("refusing to rename %s: target %s already exists", src, dst)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return os.Rename(src, dst)
}

func (a *DirRenamePlan) HasImageAction() bool {
	return a.ImageAction[0] != "" && a.ImageAction[1] != ""
}

func (a *DirRenamePlan) HasDirAction() bool {
	return a.DirAction[0] != "" && a.DirAction[1] != ""
}
