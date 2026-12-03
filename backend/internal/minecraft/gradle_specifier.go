package minecraft

import (
	"fmt"
	"regexp"
	"strings"
)

// GradleSpecifier представляє Maven/Gradle координати у форматі: group:artifact:version[:classifier][@extension].
type GradleSpecifier struct {
	GroupID    string
	ArtifactID string
	Version    string
	Classifier string
	Extension  string
	Valid      bool
	RawValue   string
}

// Регулярний вираз для парсингу (точно як у Prism).
var gradleSpecifierRegex = regexp.MustCompile(`^([^:@]+):([^:@]+):([^:@]+)(?::([^:@]+))?(?:@([^:@]+))?$`)

// ParseGradleSpecifier парсить Maven координати з рядка.
func ParseGradleSpecifier(spec string) *GradleSpecifier {
	gs := &GradleSpecifier{
		RawValue:  spec,
		Extension: "jar",
	}

	matches := gradleSpecifierRegex.FindStringSubmatch(spec)
	if matches == nil {
		gs.Valid = false
		return gs
	}

	gs.GroupID = matches[1]
	gs.ArtifactID = matches[2]
	gs.Version = matches[3]

	if len(matches) > 4 && matches[4] != "" {
		gs.Classifier = matches[4]
	}

	if len(matches) > 5 && matches[5] != "" {
		gs.Extension = matches[5]
	}

	gs.Valid = true
	return gs
}

// Serialize повертає Maven координати у вигляді рядка.
func (gs *GradleSpecifier) Serialize() string {
	if !gs.Valid {
		return gs.RawValue
	}

	result := fmt.Sprintf("%s:%s:%s", gs.GroupID, gs.ArtifactID, gs.Version)

	if gs.Classifier != "" {
		result += ":" + gs.Classifier
	}

	if gs.Extension != "" && gs.Extension != "jar" {
		result += "@" + gs.Extension
	}

	return result
}

// GetFileName повертає ім'я файлу для цієї бібліотеки.
func (gs *GradleSpecifier) GetFileName() string {
	if !gs.Valid {
		return ""
	}

	filename := gs.ArtifactID + "-" + gs.Version

	if gs.Classifier != "" {
		filename += "-" + gs.Classifier
	}

	extension := gs.Extension
	if extension == "" {
		extension = "jar"
	}

	filename += "." + extension
	return filename
}

// ToPath повертає шлях до файлу в Maven репозиторії.
func (gs *GradleSpecifier) ToPath(filenameOverride string) string {
	if !gs.Valid {
		return ""
	}

	path := strings.ReplaceAll(gs.GroupID, ".", "/")

	path += "/" + gs.ArtifactID + "/" + gs.Version + "/"

	if filenameOverride != "" {
		path += filenameOverride
	} else {
		path += gs.GetFileName()
	}

	return path
}

// SetClassifier встановлює classifier (для нативних бібліотек).
func (gs *GradleSpecifier) SetClassifier(classifier string) {
	gs.Classifier = classifier
}

// GetArtifactBase повертає базову назву без версії та classifier.
func (gs *GradleSpecifier) GetArtifactBase() string {
	if !gs.Valid {
		return gs.RawValue
	}
	return gs.GroupID + ":" + gs.ArtifactID
}

// MatchesBase перевіряє чи інший specifier має ту саму group:artifact.
func (gs *GradleSpecifier) MatchesBase(other *GradleSpecifier) bool {
	if !gs.Valid || !other.Valid {
		return false
	}
	return gs.GroupID == other.GroupID && gs.ArtifactID == other.ArtifactID
}

// CompareVersion порівнює версії (просте порівняння рядків).
func (gs *GradleSpecifier) CompareVersion(other *GradleSpecifier) int {
	if gs.Version < other.Version {
		return -1
	}
	if gs.Version > other.Version {
		return 1
	}
	return 0
}
